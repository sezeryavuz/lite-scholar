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
	Expires                   time.Time
	value                     []byte
}

func (p *Principal) erase() {
	if p.binding != nil {
		clear(p.binding.value)
	}
	p.binding = nil
	p.preview = ""
}
func (p *Principal) bound(now time.Time) bool {
	if p.binding != nil && !now.Before(p.binding.Expires) {
		p.erase()
	}
	return p.binding != nil
}
func (s *Server) binding(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	defer clear(b)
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
			if current, _ := s.auth(r); current != p || p.Role != "owner" || r.Context().Err() != nil {
				fail(w, 401, "authentication_required")
				return
			}
			receipt = p.actions[scope]
			if receipt.ready != nil {
				fail(w, 409, "outcome_uncertain")
				return
			}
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
		if in.Provider != "crossref_polite" && in.Provider != "openalex" || !strings.HasPrefix(in.Value, "fixture-") || len(in.Value) < 16 || len(in.Value) > 100 || strings.ContainsAny(in.Value, "\r\n") {
			fail(w, 422, "synthetic_values_only")
			return
		}
		if p.bound(now) && p.binding.Handle != in.Handle {
			fail(w, 409, "generation_changed")
			return
		}
		p.erase()
		p.binding = &binding{in.Provider, library.ID("handle"), key, now.Add(15 * time.Minute), []byte(in.Value)}
		result["configured"] = true
		result["handle"] = p.binding.Handle
		result["expires"] = p.binding.Expires
	} else {
		if !p.bound(now) || p.binding.Handle != in.Handle || p.binding.Provider != in.Provider || p.binding.Session != key {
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
			if in.Confirm == "" {
				limits, err := s.Ledger.Status()
				if err != nil {
					fail(w, 503, "ledger_unavailable")
					return
				}
				p.preview = library.ID("probe")
				result["automatic_attempts_left"] = limits.Automatic
				result["automatic_bytes_left"] = limits.AutomaticBytes
				result["reset"] = limits.Reset
				result["limits"] = limits.Limits
				result["external_requests"] = 0
				result["confirm"] = p.preview
				result["destination"] = t.Host
				result["operation"] = "resolve"
				result["probe"] = query.ID
				result["private_field"] = field
				result["attempts"] = 1
				result["bytes"] = 65536
				result["payable_usd"] = 0
				result["units"] = 0
			} else {
				if in.Confirm != p.preview {
					fail(w, 409, "preview_expired")
					return
				}
				p.preview = ""
				g := provider.Grant{Actor: p.Actor, Library: p.Library, Project: s.Store.Library, Run: library.ID("probe"), Generation: in.Handle, Plan: library.Digest(t), Start: now, Expiry: p.binding.Expires, Limits: policy.Default(), Probe: true}
				broker := provider.Broker{Ledger: s.Ledger, Now: s.Store.Now, Transport: provider.Fixture{}, Authorize: func(a provider.Grant, x provider.Template, req *http.Request) bool {
					if !p.bound(s.Store.Now()) || p.binding.Session != key || a != g || p.binding.Handle != a.Generation || x.Host != t.Host || x.Query != query {
						return false
					}
					if req != nil {
						if in.Provider == "openalex" {
							req.Header.Set("Authorization", "Bearer "+string(p.binding.value))
						} else {
							req.Header.Set("Agent", string(p.binding.value))
						}
					}
					return true
				}}
				broker.Wait = s.pace(r, p)
				ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
				defer cancel()
				ready := make(chan struct{})
				p.actions[scope] = bindingReceipt{proof: proof, ready: ready}
				defer close(ready)
				reply := broker.Call(ctx, g, t)
				result["status"] = reply.Coverage.Status
				result["attempts"] = reply.Coverage.Attempts
				result["authentication"] = "unverified · simulator only"
			}
		default:
			fail(w, 404, "unsupported")
			return
		}
	}
	p.actions[scope] = bindingReceipt{proof: proof, reply: result}
	if current, _ := s.auth(r); current != p || p.Role != "owner" {
		fail(w, 401, "authentication_required")
		return
	}
	send(w, 200, result)
}

type simulation struct {
	Scenario provider.Scenario `json:"scenario,omitempty"`
	Confirm  string            `json:"confirm,omitempty"`
}

func (s *Server) simulate(r *http.Request, p *Principal, b []byte) (int, M) {
	if p.Role != "owner" || p.CSRF == "" {
		return errResult(library.Denied)
	}
	var in simulation
	if library.Decode(b, &in) != nil {
		return errResult(library.Invalid)
	}
	plan, e := in.Scenario.Preview()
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
	sim.Variants = []library.Variant{{Language: "en", Query: sim.Query}}
	if sc.Bilingual {
		sim.Variants = append(sim.Variants, library.Variant{Language: "tr", Query: "gölgeleme yaprak sıcaklığı"})
	}
	if in.Confirm == "" {
		return s.reviewDiscovery(p, sc, plan, scope, sim)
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
		if e != nil || prev.Mode != "simulation" {
			return errResult(library.Invalid)
		}
		q, e = s.Store.Question(prev.Question)
		if e != nil {
			return errResult(e)
		}
		if !slices.Equal(q.Sources, sc.Sources) || q.Protocol["source_policy"] != scope || q.Protocol["two_pages"] != sim.Protocol["two_pages"] || q.Protocol["bilingual"] != sim.Protocol["bilingual"] || q.Protocol["cloud_copy"] != sim.Protocol["cloud_copy"] {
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
	out, e := sc.OnPage(view.record).WithLimits(status.Limits).Discover(r.Context(), s.Store, s.Ledger, q, s.Store.Now, s.pace(r, p))
	if e != nil {
		return errResult(e)
	}
	return 201, M{"run": out.ID, "question": q.ID, "status": out.Status}
}
