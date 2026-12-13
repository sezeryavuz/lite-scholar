package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"math"
	"net/http"
	"time"
)

func (s *Server) providers() any { return Catalog(s.Store.Now()) }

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
	usage, spaceErr := s.Store.Space()
	health, err := s.Store.Operations()
	return M{"operations": health, "operations_available": err == nil && spaceErr == nil, "pending_requests": len(s.pending), "storage": usage, "lab": s.Lab, "binding": binding, "profiles": s.providers(), "profile": s.Store.Profile, "ledger": v, "history_available": e == nil, "persistence": "disabled", "backup": "no independent destination configured"}
}
func (s *Server) owner(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	if s.Store.Now().Sub(p.Auth) > 15*time.Minute {
		fail(w, 403, "recent_authentication_required")
		return
	}
	switch r.URL.Path {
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
		if !ok || x.Provider == "notice_csv" && x.Rate != 0 {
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
		effective := max(ms, rule.SpacingMS, provider.IntervalMS(profile.ID))
		digest := library.Digest([]any{p.Library, x.Provider, x.Rate, x.Disabled, rule, v.Preferences[profile.ID]})
		if x.Confirm == "" {
			if x.Provider == "notice_csv" {
				send(w, 200, M{"digest": digest, "disabled": rule.Disabled || x.Disabled, "live": false, "local": true, "reason": "Local CSV input only. No request rate applies."})
				return
			}
			send(w, 200, M{"digest": digest, "requested_per_second": x.Rate, "effective_per_second": 1000.0 / float64(effective), "minimum_spacing_ms": effective, "disabled": rule.Disabled || x.Disabled, "live": false, "reason": "strictest of product, source, operator and user limits. Cooldowns can add further delay."})
			return
		}
		if x.Confirm != digest || s.Ledger.SetRoute(profile.ID, x.Disabled, ms) != nil {
			failure(w, library.Conflict)
			return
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
			send(w, 200, M{"digest": preview, "requested": x.Limits, "effective": effective, "reset_preferences": x.Reset, "revoke_schedules": count, "current": v.Limits, "existing_preferences": v.Preferences, "network": "off", "reason": "Product, operator and provider ceilings remain. Current usage, credentials, storage policy and research are preserved."})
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
				for _, session := range s.sessions {
					session.plan = ""
					session.preview = ""
					session.thread = provider.ThreadPreview{}
				}
				if e = s.Ledger.ResetPreferences(); e != nil {
					fail(w, 503, "grants_revoked_preferences_unchanged")
					return
				}
			} else {
				e = s.Ledger.Set(x.Limits)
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
