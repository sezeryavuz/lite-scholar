package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only synthetic values are accepted. There is no storage fallback.
type bindingReceipt struct {
	proof []byte
	reply M
	ready chan struct{}
}

type binding struct {
	Provider, Handle, Session string
	Owner, Library, Project   string
	PreviewPolicy             string
	probes                    map[string]context.CancelFunc
	PreviewUntil              time.Time
	Expires                   time.Time
	value                     []byte
}

func (p *Principal) stopProbes() {
	if b := p.binding; b != nil {
		for _, cancel := range b.probes {
			cancel()
		}
		b.PreviewPolicy = ""
		b.PreviewUntil = time.Time{}
	}
	p.preview = ""
}
func (p *Principal) erase() {
	p.expireInputs(time.Time{})
	p.disconnect()
	p.stopProbes()
	if p.binding != nil {
		clear(p.binding.value)
	}
	p.binding = nil
}
func (p *Principal) bound(now time.Time) bool {
	if p.binding != nil && (!now.Before(p.binding.Expires) || p.Actor != p.binding.Owner || p.Library != p.binding.Library) {
		p.erase()
	}
	return p.binding != nil
}
func (s *Server) binding(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	defer clear(b)
	if s.Connections.Enabled() {
		fail(w, 403, "simulated_binding_off")
		return
	}
	var in struct{ Provider, Value, Operation, Handle, Confirm string }
	if library.Decode(b, &in) != nil || len(in.Operation) < 8 || len(in.Operation) > 100 {
		fail(w, 422, "invalid_operation")
		return
	}
	if p.actions == nil {
		p.actions = map[string]bindingReceipt{}
	}
	action := r.Method + " " + r.URL.Path + " " + in.Provider
	// Bind the operation ID to the entire payload without retaining an
	// unkeyed verifier for a potentially low-entropy value.
	mac := hmac.New(sha256.New, s.signing)
	payload := library.JSON([]any{"binding/1", key, p.Actor, p.Library, action, in})
	mac.Write(payload)
	clear(payload)
	proof := mac.Sum(nil)
	scope := library.Digest([]string{key, p.Actor, p.Library, r.Method, r.URL.Path, in.Operation})
	if receipt, ok := p.actions[scope]; ok {
		if !hmac.Equal(receipt.proof, proof) {
			fail(w, 409, "operation_reused")
			return
		}
		if receipt.ready != nil {
			s.mu.Unlock()
			select {
			case <-receipt.ready:
			case <-r.Context().Done():
			}
			s.mu.Lock()
			if current, _ := s.auth(r); !s.mounted() || current != p || p.Role != "owner" || r.Context().Err() != nil {
				fail(w, 401, "authentication_required")
				return
			}
			receipt = p.actions[scope]
			if receipt.ready != nil {
				fail(w, 409, "outcome_uncertain")
				return
			}
		}
		if h, ok := receipt.reply["handle"].(string); ok && (!p.bound(s.Store.Now()) || p.binding.Handle != h) {
			fail(w, 409, "generation_changed")
			return
		}
		send(w, 200, receipt.reply)
		return
	}
	if len(p.actions) >= 512 {
		fail(w, 429, "session_limit")
		return
	}
	now := s.Store.Now()
	result := M{"action": action, "mode": "simulated"}
	if r.URL.Path == "/v1/owner/provider-bindings" && r.Method == "POST" {
		if in.Confirm != "" || in.Provider != "crossref_polite" && in.Provider != "openalex" || !strings.HasPrefix(in.Value, "fixture-") || len(in.Value) < 16 || len(in.Value) > 100 || strings.IndexFunc(in.Value, func(c rune) bool { return c < 33 || c > 126 }) != -1 {
			fail(w, 422, "synthetic_values_only")
			return
		}
		if p.bound(now) && p.binding.Handle != in.Handle {
			fail(w, 409, "generation_changed")
			return
		}
		p.erase()
		p.binding = &binding{Provider: in.Provider, Handle: library.ID("handle"), Session: key, Owner: p.Actor, Library: p.Library, Project: s.Store.Library, Expires: now.Add(15 * time.Minute), value: []byte(in.Value)}
		result["configured"] = true
		result["handle"] = p.binding.Handle
		result["expires"] = p.binding.Expires
	} else {
		if in.Value != "" || !p.bound(now) || p.binding.Project != s.Store.Library || p.binding.Handle != in.Handle || p.binding.Provider != in.Provider || p.binding.Session != key {
			fail(w, 403, "invalid_binding")
			return
		}
		switch {
		case r.Method == "DELETE" && r.URL.Path == "/v1/owner/provider-bindings":
			p.erase()
			result["configured"] = false
		case r.Method == "POST" && r.URL.Path == "/v1/owner/provider-test":
			query := provider.Query{Provider: in.Provider, Op: "resolve", ID: "W100"}
			field := "synthetic bearer"
			if in.Provider == "crossref_polite" {
				query.ID = "10.0000/plot-a"
				field = "synthetic contact"
			}
			t, e := provider.Translate(query)
			if e != nil {
				failure(w, e)
				return
			}
			session := p.binding
			g := provider.Grant{Actor: p.Actor, Library: p.Library, Project: s.Store.Library, Run: library.ID("probe"), Generation: in.Handle, Plan: library.Digest(t), Start: now, Expiry: session.Expires, Limits: policy.Default(), Probe: true, ReviewedContact: in.Provider == "crossref_polite"}
			limits, forecast, err := s.Ledger.Quote([]policy.Request{t.Admission(g)})
			if err != nil || len(forecast) != 1 {
				fail(w, 503, "ledger_unavailable")
				return
			}
			state := provider.ScopeDigest([]string{in.Provider}, now)
			if state == "" {
				fail(w, 403, "policy_unavailable")
				return
			}
			// The client only gets an opaque token. Bind the reviewed limits,
			// history and exact scope on the server, including the generation.
			digest := library.Digest([]any{session.Handle, session.Owner, session.Library, session.Project, g.Plan, state, limits, s.generation})
			if in.Confirm == "" {
				p.preview = library.ID("probe")
				session.PreviewPolicy = digest
				session.PreviewUntil = now.Add(5 * time.Minute)
				if session.Expires.Before(session.PreviewUntil) {
					session.PreviewUntil = session.Expires
				}
				result["expires"] = session.PreviewUntil
				result["automatic_attempts_left"] = limits.Automatic
				result["automatic_bytes_left"] = limits.AutomaticBytes
				result["reset"] = limits.Reset
				result["limits"] = limits.Limits
				result["forecast"] = forecast[0]
				result["external_requests"] = 0
				result["confirm"] = p.preview
				result["destination"] = t.Host
				result["operation"] = query.Op
				result["probe"] = query.ID
				result["private_field"] = field
				result["attempts"] = forecast[0].Starts
				result["bytes"] = forecast[0].Bytes
				result["payable_usd"] = 0
				result["units"] = t.Credits
			} else {
				if in.Confirm != p.preview || session.PreviewPolicy != digest || !now.Before(session.PreviewUntil) {
					fail(w, 409, "preview_expired")
					return
				}
				p.preview = ""
				session.PreviewPolicy = ""
				if forecast[0].Starts != 1 {
					fail(w, 409, "no_capacity")
					return
				}
				g.Limits = limits.Limits
				g.Expiry = session.PreviewUntil
				broker := provider.Broker{Ledger: s.Ledger, Now: s.Store.Now, Transport: provider.Fixture{}, Authorize: func(a provider.Grant, x provider.Template, req *http.Request) bool {
					if !p.bound(s.Store.Now()) || p.binding != session || session.Session != key || session.Owner != a.Actor || session.Library != a.Library || session.Project != a.Project || session.Provider != x.Query.Provider || a != g || session.Handle != a.Generation || x.Host != t.Host || x.Query != query || !s.Store.Now().Before(g.Expiry) {
						return false
					}
					if req != nil {
						if in.Provider == "openalex" {
							req.Header.Set("Authorization", strings.Join([]string{"Bearer", string(p.binding.value)}, " "))
						} else {
							req.Header.Set("Agent", string(p.binding.value))
						}
					}
					return true
				}}
				broker.Wait = s.pace(r, p)
				ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
				if session.probes == nil {
					session.probes = map[string]context.CancelFunc{}
				}
				session.probes[scope] = cancel
				defer func() { delete(session.probes, scope); cancel() }()
				ready := make(chan struct{})
				p.actions[scope] = bindingReceipt{proof: proof, ready: ready}
				defer close(ready)
				reply := broker.Call(ctx, g, t)
				result["status"] = reply.Coverage.Status
				if ctx.Err() != nil || !p.bound(s.Store.Now()) || p.binding != session || !s.Store.Now().Before(g.Expiry) {
					result["status"] = "cancelled"
				}
				result["attempts"] = reply.Coverage.Attempts
				result["authentication"] = "unverified · simulator only"
			}
		default:
			fail(w, 404, "unsupported")
			return
		}
	}
	p.actions[scope] = bindingReceipt{proof: proof, reply: result}
	if current, _ := s.auth(r); !s.mounted() || current != p || p.Role != "owner" || r.Context().Err() != nil {
		fail(w, 401, "authentication_required")
		return
	}
	send(w, 200, result)
}

type simulation struct {
	Scenario provider.Scenario `json:"scenario,omitempty"`
	Confirm  string            `json:"confirm,omitempty"`
}

// First-response fields have no slot in the session, cache or job history.
type firstReply struct {
	locations *provider.LocationReview
}

func (s *Server) simulate(r *http.Request, p *Principal, b []byte, first *firstReply) (int, M) {
	if p.Role != "owner" || p.CSRF == "" {
		return errResult(library.Denied)
	}
	var in simulation
	if library.Decode(b, &in) != nil {
		return errResult(library.Invalid)
	}
	bound, e := in.Scenario.ForRecovery(s.Store)
	if e != nil {
		return errResult(e)
	}
	in.Scenario = bound
	plan, preserved, e := in.Scenario.Pending()
	if e != nil {
		return errResult(e)
	}
	scope := provider.ScopeDigest(in.Scenario.Sources, s.Store.Now())
	if scope == "" {
		return errResult(library.Denied)
	}
	if p.discovery != nil && p.discovery.active {
		return errResult(library.Conflict)
	}
	var q library.Question
	sc := in.Scenario
	sim := library.Question{Original: "Which field reports describe shade and noon canopy temperature?", Turkish: "Gölgeleme öğle sıcaklığını düşürüyor mu?", Query: "shade canopy temperature", Language: "en", Mode: "ranked", Sources: sc.Sources, Protocol: map[string]string{"source_policy": scope, "basis": "synthetic provider simulation", "include": "outdoor observations", "exclude": "simulation-only sources", "two_pages": strconv.FormatBool(sc.TwoPages), "bilingual": strconv.FormatBool(sc.Bilingual), "cloud_copy": strconv.FormatBool(sc.CloudCopy)}}
	if sc.ArchiveID != "" {
		sim.Protocol["archive_id"] = sc.ArchiveID
	}
	if sc.Academic != "" {
		sim.Protocol["academic"] = sc.Academic
	}
	if sc.Collection != "" {
		sim.Protocol["collection"] = sc.Collection
	}
	if sc.Forum != "" {
		sim.Protocol["forum"] = sc.Forum
	}
	if sc.Stack != "" {
		sim.Protocol["stack"] = sc.Stack
	}
	if sc.Project != "" {
		sim.Protocol["project"] = sc.Project
	}
	if sc.Extended {
		sim.Protocol["extended"] = "true"
	}
	sim.Variants = []library.Variant{{Language: "en", Query: sim.Query}}
	if sc.Bilingual {
		sim.Variants = append(sim.Variants, library.Variant{Language: "tr", Query: "gölgeleme yaprak sıcaklığı"})
	}
	if sc.LinkedCopy() {
		prev, err := s.Store.Run(sc.Base)
		if err != nil {
			return errResult(err)
		}
		sim, err = s.Store.Question(prev.Question)
		if err != nil {
			return errResult(err)
		}
	}
	if in.Confirm == "" {
		return s.reviewDiscovery(p, sc, plan, scope, sim, preserved)
	}
	status, e := s.Ledger.Status()
	if e != nil {
		return errResult(e)
	}
	digest := disclosureDigest(p, sc, plan, scope, status)
	if in.Confirm != digest || p.plan != digest || p.discovery == nil || p.discovery.digest != digest || !s.Store.Now().Before(p.planTTL) {
		return errResult(library.Conflict)
	}
	p.plan = ""
	view := p.discovery
	view.active = true
	defer func() { p.discovery = nil }()
	if in.Scenario.Base != "" {
		prev, e := s.Store.Run(in.Scenario.Base)
		if e != nil || prev.Mode != "simulation" && !(sc.CloudGap && prev.Mode == "copy") {
			return errResult(library.Invalid)
		}
		q, e = s.Store.Question(prev.Question)
		if e != nil {
			return errResult(e)
		}
		if !sc.LinkedCopy() && (q.Protocol["archive_id"] != sim.Protocol["archive_id"] || !slices.Equal(q.Sources, sc.Sources) || q.Protocol["source_policy"] != scope || q.Protocol["extended"] != sim.Protocol["extended"] || q.Protocol["two_pages"] != sim.Protocol["two_pages"] || q.Protocol["bilingual"] != sim.Protocol["bilingual"] || q.Protocol["cloud_copy"] != sim.Protocol["cloud_copy"] || q.Protocol["project"] != sim.Protocol["project"] || q.Protocol["stack"] != sim.Protocol["stack"] || q.Protocol["forum"] != sim.Protocol["forum"] || q.Protocol["collection"] != sim.Protocol["collection"] || q.Protocol["academic"] != sim.Protocol["academic"]) {
			if sc.Resume {
				return errResult(library.Conflict)
			}
			sim.Previous = q.ID
			q, e = s.Store.Save(sim)
			if e != nil {
				return errResult(e)
			}
		}
	} else {
		q, e = s.Store.Save(sim)
		if e != nil {
			return errResult(e)
		}
	}
	ctx := r.Context()
	if sc.Cache {
		s.constrainCache()
		partition := library.Digest([]any{scope, sc.TwoPages, sc.Bilingual, sc.Extended})
		ctx = s.cache.Attach(ctx, p.Actor, s.Store.Library, partition, sc.Base != "" || len(sc.Offline) > 0 || sc.PageGap != "")
	}
	var transient *provider.LocationReview
	sc = sc.OnLocations(func(x provider.LocationReview) { transient = &x })
	out, e := sc.OnPage(view.record).WithLimits(status.Limits).Discover(ctx, s.Store, s.Ledger, q, s.Store.Now, s.pace(r, p))
	if e != nil {
		return errResult(e)
	}
	result := M{"run": out.ID, "question": q.ID, "status": out.Status}
	if transient != nil {
		result["transient"] = "discarded"
		current, err := s.Ledger.Status()
		if err == nil && ctx.Err() == nil && provider.ScopeDigest(sc.Sources, s.Store.Now()) == scope &&
			!current.Preferences["unpaywall"].Disabled && !current.Operator.Routes["unpaywall"].Disabled {
			first.locations = transient
		}
	}
	return 201, result
}
