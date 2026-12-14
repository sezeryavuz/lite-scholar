package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"math"
	"net/http"
	"time"
)

func (s *Server) invalidateConnections() {
	s.generation++
	for _, session := range s.sessions {
		session.disconnect()
	}
}
func (s *Server) network() string {
	if s.Connections.Enabled() {
		return "opt-in"
	}
	return "off"
}
func (s *Server) providers() any {
	v := Catalog(s.Store.Now()).(M)
	v["network"] = s.network()
	return v
}

// Catalog is identical in the CLI and HTTP views. Reading it needs no provider access.
func Catalog(at time.Time) any {
	details := map[string]provider.Description{}
	for _, p := range provider.Profiles() {
		details[p.ID], _ = provider.Describe(p.ID, at)
	}
	return M{"network": "off", "operations": details, "sources": provider.Profiles(), "payable_usd": 0}
}
func (s *Server) settings(p *Principal) M {
	v, e := s.Ledger.Status()
	binding := M{"configured": false}
	if p.bound(s.Store.Now()) {
		binding = M{"configured": true, "handle": p.binding.Handle, "expires": p.binding.Expires, "provider": p.binding.Provider}
	}
	spacing := map[string]int64{}
	for _, src := range provider.Profiles() {
		contact := src.ID == "crossref_polite" && p.binding != nil && p.binding.Provider == src.ID
		a := policy.Request{Host: src.Host, Route: src.ID, Interval: time.Duration(provider.IntervalMS(src.ID)) * time.Millisecond, ReviewedContact: contact}
		spacing[src.ID] = policy.Spacing(a, v.Operator.Routes[src.ID], v.Preferences[src.ID]).Milliseconds()
	}
	usage, spaceErr := s.Store.Space()
	health, err := s.Store.Operations()
	s.cache.Constrain(s.Store.Profile, usage, s.Store.Now())
	return M{"metadata_cache": s.cache.Report(p.Actor, s.Store.Now()), "effective_spacing_ms": spacing, "operations": health, "operations_available": err == nil && spaceErr == nil, "pending_requests": len(s.pending), "storage": usage, "lab": s.Lab, "binding": binding, "profiles": s.providers(), "profile": s.Store.Profile, "ledger": v, "history_available": e == nil, "persistence": "disabled", "backup": "no independent destination configured"}
}
func (s *Server) owner(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	if age := s.Store.Now().Sub(p.Auth); (age < 0 || age > 15*time.Minute) && !(r.Method == "DELETE" && r.URL.Path == "/v1/owner/provider-bindings") {
		fail(w, 403, "recent_authentication_required")
		return
	}
	switch r.URL.Path {
	case "/v1/owner/connection-input":
		s.connectionInput(w, p, b)
	case "/v1/owner/operational-clients":
		s.issueOperator(w, p, b)
	case "/v1/owner/withdraw":
		var x struct{ Edition, Confirm string }
		if library.Decode(b, &x) != nil {
			failure(w, library.Invalid)
			return
		}
		m, e := s.Store.Edition(x.Edition)
		if e != nil {
			failure(w, e)
			return
		}
		digest := library.Digest([]any{s.Store.Library, m, s.Store.Revision()})
		if x.Confirm == "" {
			send(w, 200, M{"digest": digest, "edition": m.ID})
			return
		}
		if digest != x.Confirm {
			failure(w, library.Conflict)
			return
		}
		if e = s.Store.Revoke(m.ID); e != nil {
			failure(w, e)
			return
		}
		send(w, 200, M{"withdrawn": true})
	case "/v1/owner/cache":
		var in struct{ Confirm string }
		if library.Decode(b, &in) != nil {
			failure(w, library.Invalid)
			return
		}
		s.constrainCache()
		count, total, digest, err := s.cache.Discard(p.Actor, p.Library, in.Confirm, s.Store.Now())
		if err != nil {
			failure(w, err)
			return
		}
		if in.Confirm == "" {
			send(w, 200, M{"digest": digest, "bytes": total, "entries": count})
			return
		}
		send(w, 200, M{"cleared": count})
	case "/v1/owner/cleanup":
		var in struct{ Confirm string }
		if library.Decode(b, &in) != nil {
			failure(w, library.Invalid)
			return
		}
		plan, e := s.Store.Clean(in.Confirm)
		if e != nil {
			failure(w, e)
			return
		}
		send(w, 200, plan)
	case "/v1/owner/provider-bindings", "/v1/owner/provider-test":
		s.binding(w, r, p, key, b)
	case "/v1/owner/revoke-client":
		var x struct{ Actor string }
		if library.Decode(b, &x) != nil {
			fail(w, 422, "actor")
			return
		}
		for k, v := range s.sessions {
			if v.Role != "owner" && v.Actor == x.Actor {
				v.erase()
				delete(s.sessions, k)
			}
		}
		send(w, 200, M{"revoked": true})
	case "/v1/owner/source-limits":
		var x struct {
			Provider, Confirm string
			Disabled          bool
			Rate              float64
		}
		if library.Decode(b, &x) != nil || x.Rate < 0 || x.Rate > 1000 || x.Rate > 0 && x.Rate < 1.0/86400 {
			failure(w, library.Invalid)
			return
		}
		profile, ok := provider.Lookup(x.Provider)
		if provider.ManualAnnouncement(x.Provider) {
			desc, err := provider.Describe(x.Provider, s.Store.Now())
			if err != nil || len(desc.Operations) != 1 || desc.Operations[0].State != "manual" || !s.canAnnotate(p) {
				failure(w, library.Denied)
				return
			}
		}
		if !ok || (x.Provider == "notice_csv" || provider.ManualAnnouncement(x.Provider)) && x.Rate != 0 {
			failure(w, library.Invalid)
			return
		}
		v, e := s.Ledger.Status()
		if e != nil {
			fail(w, 503, "ledger_unavailable")
			return
		}
		ms := 0
		if x.Rate > 0 {
			ms = int(math.Ceil(1000 / x.Rate))
		}
		rule := v.Operator.Routes[profile.ID]
		contact := p.bound(s.Store.Now()) && p.binding.Provider == profile.ID && profile.ID == "crossref_polite" && p.binding.Session == key
		generation := ""
		if contact {
			generation = p.binding.Handle
		}
		a := policy.Request{Host: profile.Host, Route: profile.ID, Interval: time.Duration(provider.IntervalMS(profile.ID)) * time.Millisecond, ReviewedContact: contact}
		effective := policy.Spacing(a, rule, policy.Rule{SpacingMS: ms}).Milliseconds()
		reason := "Product, source, operator and user limits all apply. Cooldowns can add further delay."
		if profile.ID == "crossref" {
			reason = "Public Crossref queries allow one start per second. The simulator shares one host slot across both access modes."
		}
		if profile.ID == "crossref_polite" {
			if contact {
				reason = "A session contact and explicit preference allow up to three simulated starts per second. The simulator still uses one host slot."
			} else {
				reason = "No bound synthetic contact. One start per second is the default. A faster rate requires a contact and a reviewed preference."
			}
		}
		digest := library.Digest([]any{p.Library, p.Actor, x.Provider, x.Rate, x.Disabled, rule, v.Preferences[profile.ID], generation})
		if x.Confirm == "" {
			if provider.ManualAnnouncement(x.Provider) {
				send(w, 200, M{"digest": digest, "disabled": rule.Disabled || x.Disabled, "live": false, "local": true, "reason": "Owner-entered link and annotations only. No external requests or source text."})
				return
			}
			if x.Provider == "notice_csv" {
				send(w, 200, M{"digest": digest, "disabled": rule.Disabled || x.Disabled, "live": false, "local": true, "reason": "Local CSV input only. No request rate applies."})
				return
			}
			send(w, 200, M{"digest": digest, "requested_per_second": x.Rate, "effective_per_second": 1000.0 / float64(effective), "minimum_spacing_ms": effective, "disabled": rule.Disabled || x.Disabled, "live": false, "reason": reason})
			return
		}
		if profile.ID == "crossref_polite" && !contact && ms > 0 {
			ms = max(1000, ms)
		}
		if x.Confirm != digest || s.Ledger.SetRoute(profile.ID, x.Disabled, ms) != nil {
			failure(w, library.Conflict)
			return
		}
		s.invalidateConnections()
		if x.Disabled {
			s.cache.RemoveOwner(p.Actor)
		}
		p.plan = ""
		p.preview = ""
		send(w, 200, s.settings(p))
	case "/v1/owner/limits":
		var x struct {
			Limits  policy.Limits
			Reset   bool
			Confirm string
		}
		if library.Decode(b, &x) != nil || !x.Limits.Valid() {
			fail(w, 422, "invalid_limits")
			return
		}
		if x.Reset {
			x.Limits = policy.Default()
		}
		v, e := s.Ledger.Status()
		if e != nil {
			fail(w, 503, "ledger_unavailable")
			return
		}
		var grants string
		var count int
		if x.Reset {
			subs, err := s.Store.Subscriptions(p.Actor)
			if err != nil {
				failure(w, err)
				return
			}
			grants = library.Digest(subs)
			for _, sub := range subs {
				if sub.Grant != "" && sub.State != "revoked" {
					count++
				}
			}
		}
		preview := library.Digest([]any{p.Library, p.Actor, x.Limits, x.Reset, v.Limits, v.Operator, v.Preferences, grants, s.generation})
		effective := x.Limits.Clamp(policy.Default())
		if v.Operator.Limits != nil {
			effective = effective.Clamp(*v.Operator.Limits)
		}
		if x.Confirm == "" {
			send(w, 200, M{"digest": preview, "requested": x.Limits, "effective": effective, "reset_preferences": x.Reset, "revoke_schedules": count, "current": v.Limits, "existing_preferences": v.Preferences, "network": s.network(), "reason": "Product, operator and provider ceilings remain. Current usage, credentials, storage policy and research are preserved."})
			return
		}
		if preview == x.Confirm {
			if x.Reset {
				// Fail closed across the two stores. Stop pending grants before
				// relaxing any preference. Never revive a grant after a failure.
				if e = s.Store.RetireSubscriptions(p.Actor, grants); e != nil {
					failure(w, e)
					return
				}
				s.generation++
				s.cache.Clear()
				for _, session := range s.sessions {
					session.disconnect()
					session.plan = ""
					session.stopProbes()
					session.thread = provider.ThreadPreview{}
				}
				if e = s.Ledger.ResetPreferences(); e != nil {
					fail(w, 503, "grants_revoked_preferences_unchanged")
					return
				}
			} else {
				e = s.Ledger.Set(x.Limits)
				if e == nil {
					s.invalidateConnections()
				}
			}
		}
		p.plan = ""
		p.preview = ""
		if preview != x.Confirm || e != nil {
			fail(w, 409, "limits_changed")
			return
		}
		send(w, 200, s.settings(p))
	case "/v1/owner/clients":
		s.issueClient(w, p, b)
	default:
		fail(w, 403, "disabled")
	}
}

func (s *Server) constrainCache() {
	usage, e := s.Store.Space()
	if e != nil {
		s.cache.Clear()
		usage = library.Footprint{}
	}
	s.cache.Constrain(s.Store.Profile, usage, s.Store.Now())
}
