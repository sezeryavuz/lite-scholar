// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

type sessionInput struct {
	value   []byte
	expires time.Time
}
type disclosure struct {
	digest, policy, request string
	until                   time.Time
}
type runningJob struct {
	id, actor string
	cancel    context.CancelFunc
	done      chan struct{}
	pages     int
}

func (p *Principal) expireInputs(now time.Time) {
	for id, v := range p.inputs {
		if now.IsZero() || !now.Before(v.expires) {
			clear(v.value)
			delete(p.inputs, id)
			p.disconnect()
		}
	}
}
func (p *Principal) disconnect() {
	p.disclosure = disclosure{}
	if p.abort != nil {
		p.abort()
	}
}

func (s *Server) capabilities(p *Principal) M {
	now := s.Store.Now()
	p.expireInputs(now)
	inputs := map[string]string{}
	for id, v := range p.inputs {
		inputs[id] = v.expires.UTC().Format(time.RFC3339)
	}
	return M{"runtime_inputs": s.RuntimeInput != nil && p.Role == "owner", "sources": s.Connections.Capabilities(now), "inputs_until": inputs, "operational_scopes": operationalScopes, "payable_usd": 0, "discovery": p.allows("discovery:run"), "network": !s.MetadataOnly && p.Role == "owner" && s.Connections.Enabled() || p.allowedPlan != "" || len(p.approved) > 0, "approved_searches": len(p.approved), "metadata_only": s.MetadataOnly}
}

// These actions issue or destroy secrets. Do not journal values or tokens.
// Fail a repeated operation closed instead of replaying or rotating a secret.
func (p *Principal) consume(id string) bool {
	if len(id) < 8 || len(id) > 100 || len(p.issued) >= 128 || p.issued[id] {
		return false
	}
	if p.issued == nil {
		p.issued = map[string]bool{}
	}
	p.issued[id] = true
	return true
}

func (s *Server) connectionInput(w http.ResponseWriter, p *Principal, b []byte) {
	var in struct {
		Operation, Provider, Value string
		Load                       bool
		Remove                     bool
	}
	if library.Decode(b, &in) != nil || !p.consume(in.Operation) {
		fail(w, 422, "fresh_operation_required")
		return
	}
	id := in.Provider
	ok := false
	for _, v := range s.Connections.Capabilities(s.Store.Now()) {
		if v.ID == id && v.Configured && v.Input != "none" {
			ok = true
		}
	}
	value := []byte(in.Value)
	if in.Load {
		if !ok || in.Remove || in.Value != "" || s.RuntimeInput == nil {
			fail(w, 403, "credential_store_unavailable")
			return
		}
		var err error
		value, err = s.RuntimeInput(p.Library, id)
		if err != nil {
			clear(value)
			fail(w, 403, "credential_store_unavailable")
			return
		}
	}
	defer clear(value)
	if in.Remove && in.Value != "" || !in.Remove && (!ok || !provider.ValidInput(id, value)) {
		fail(w, 422, "unsupported_provider_input")
		return
	}
	p.disconnect()
	clear(p.inputs[id].value)
	delete(p.inputs, id)
	if !in.Remove {
		if p.inputs == nil {
			p.inputs = map[string]sessionInput{}
		}
		p.inputs[id] = sessionInput{slices.Clone(value), s.Store.Now().Add(15 * time.Minute)}
	}
	send(w, 200, s.capabilities(p))
}

var operationalScopes = []string{"bibliography:read", "notes:write", "research:public", "records:read", "search:local", "passages:read", "import:write", "review:read", "export:create", "capacity:read", "monitor:read", "monitor:run", "discovery:run", "search:public"}

// An operational client is a short-lived delegate of this researcher in a
// dedicated library. It never inherits provider credentials or owner controls.
func (s *Server) issueOperator(w http.ResponseWriter, owner *Principal, b []byte) {
	var in struct {
		Operation, Library, Confirm, Watch string
		Minutes                            int
		Scopes                             []string
		Plan                               *provider.Plan
		Research                           []provider.Research
	}
	if library.Decode(b, &in) != nil || in.Library != owner.Library || in.Minutes < 1 || in.Minutes > 60 || len(s.sessions) >= 32 || !owner.consume(in.Operation) {
		fail(w, 422, "invalid_grant_or_repeated_operation")
		return
	}
	now := s.Store.Now()
	scopes := slices.Clone(in.Scopes)
	slices.Sort(scopes)
	for i, v := range scopes {
		if !slices.Contains(operationalScopes, v) || i > 0 && scopes[i-1] == v {
			fail(w, 422, "unsupported_scope")
			return
		}
	}
	p := Principal{Actor: library.ID("client"), Role: "researcher", Library: owner.Library, Scopes: scopes, Auth: now, Expiry: now.Add(time.Duration(in.Minutes) * time.Minute)}
	if !p.satisfies("records:read and search:local") || p.allows("export:create") && !p.satisfies(exportPermission) || p.allows("search:public") != (in.Plan != nil) || in.Plan == nil && in.Confirm != "" {
		fail(w, 422, "scope_dependencies")
		return
	}
	if p.allows("monitor:run") != (in.Watch != "") {
		fail(w, 422, "watch_required")
		return
	}
	if in.Watch != "" {
		watch, err := s.watchByID(in.Watch)
		if err != nil || watch.State != "active" || !now.Before(watch.Request.Expires) || !p.satisfies("monitor:read and discovery:run") {
			fail(w, 403, "review_watch_first")
			return
		}
		p.watch = in.Watch
	}
	if in.Plan != nil {
		plan := *in.Plan
		ts, err := plan.Templates(s.Connections, now)
		approval := owner.disclosure
		if !p.allows("discovery:run") || plan.Mode != "connected" || plan.Probe || plan.FileSHA != "" || err != nil || approval.digest == "" || approval.digest != in.Confirm || !now.Before(approval.until) || approval.request != library.Digest(plan) {
			fail(w, 403, "review_exact_plan_first")
			return
		}
		for _, t := range ts {
			if provider.NeedsInput(t.Query.Provider) || len(owner.inputs[t.Query.Provider].value) > 0 {
				fail(w, 403, "owner_input_not_delegable")
				return
			}
		}
		p.allowedPlan = approval.request
		p.boundPolicy = approval.policy
		owner.disclosure = disclosure{}
	}
	if !s.approveResearch(in.Research, &p, owner) {
		fail(w, 403, "review_public_queries_and_limits")
		return
	}
	tok := s.issue(p)
	send(w, 201, M{"actor": p.Actor, "token": tok, "expires": p.Expiry, "role": p.Role, "scopes": p.Scopes, "library": p.Library})
}

func (s *Server) discover(p *Principal, b []byte) (int, M) {
	var in struct {
		Plan    provider.Plan
		Confirm string
	}
	if library.Decode(b, &in) != nil {
		return errResult(library.Invalid)
	}
	plan := in.Plan
	now := s.Store.Now()
	p.expireInputs(now)
	if plan.Mode == "connected" && p.Role != "owner" && (!p.allows("search:public") || p.allowedPlan != library.Digest(plan)) {
		return errResult(library.Denied)
	}
	ts, err := plan.Templates(s.Connections, now)
	if err != nil {
		return errResult(err)
	}
	q, err := s.Store.Question(plan.Question)
	if err != nil {
		return errResult(err)
	}
	if plan.Base != "" {
		base, err := s.Store.Run(plan.Base)
		if err != nil || base.Mode != plan.Mode || base.Question != q.ID || base.DiscoveryDigest != plan.Identity() {
			return errResult(library.Conflict)
		}
	}
	var reqs []policy.Request
	urls := []string{}
	labels := []string{}
	for _, t := range ts {
		id := t.Query.Provider
		if plan.Mode == "connected" && (provider.NeedsInput(id) || len(p.inputs[id].value) > 0) {
			if v, ok := p.inputs[id]; !ok || !provider.ValidInput(id, v.value) {
				return 403, M{"error": M{"code": "provider_input_required"}}
			}
			labels = append(labels, id)
		}
		if plan.Mode == "connected" {
			urls = append(urls, t.URL())
		}
		reqs = append(reqs, t.Admission(provider.Grant{Manual: true, Limits: policy.Default(), Probe: plan.Probe, File: t.File}))
	}
	for _, v := range p.inputs {
		if bytes.Contains(b, v.value) || bytes.Contains(library.JSON(plan), v.value) {
			return errResult(library.Denied)
		}
	}
	status, forecast, err := s.Ledger.Quote(reqs)
	if err != nil {
		return 503, M{"error": M{"code": "ledger_unavailable"}}
	}
	rules := library.Digest([]any{status.Preferences, status.Operator, status.Limits, ts, s.generation, s.Store.Profile})
	if plan.Mode == "connected" && p.Role != "owner" && p.boundPolicy != rules {
		return errResult(library.Denied)
	}
	if in.Confirm == "" {
		digest := library.Digest([]any{library.ID("approval"), p.Actor, p.Library, plan, rules})
		p.disclosure = disclosure{digest, rules, library.Digest(plan), now.Add(5 * time.Minute)}
		notice := "Practice only. Authored records and one simulated gap. No network."
		if plan.Mode == "connected" {
			notice = "Confirm only public inputs and permitted personal storage on this installation. Send these routes and scoped page continuations only. PubMed search includes one summary batch per page. Official HN may read the selected item count. Files require a matching hash and CC0. No automatic retry or fallback. Maximum 60 seconds."
			if plan.Probe {
				notice = "One external test. No results saved. Counts against the automatic and installation allowance."
			}
		}
		return 200, M{"digest": digest, "expires": p.disclosure.until, "plan": plan, "destinations": urls, "session_inputs": labels, "forecast": forecast, "remaining": status.Remaining, "deadline_seconds": 60, "payable_usd": 0, "notice": notice}
	}
	approval := p.disclosure
	if approval.digest != in.Confirm || approval.policy != rules || approval.request != library.Digest(plan) || !now.Before(approval.until) {
		return 409, M{"error": M{"code": "preview_changed_or_expired"}}
	}
	if s.running != nil || s.stopping {
		return 409, M{"error": M{"code": "discovery_busy"}}
	}
	return s.beginDiscovery(p, plan, q, labels, nil)
}

func (s *Server) beginDiscovery(p *Principal, plan provider.Plan, q library.Question, labels []string, sel *provider.Selection) (int, M) {
	id := library.ID("job")
	if _, err := s.Store.DB.Exec("insert into jobs values(?,'running','')", id); err != nil {
		return errResult(err)
	}
	p.disclosure = disclosure{}
	if plan.Mode == "connected" {
		p.allowedPlan = ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	active := &runningJob{id: id, actor: p.Actor, cancel: cancel, done: make(chan struct{})}
	p.abort = cancel
	s.running = active
	generation := s.generation
	inputs := map[string][]byte{}
	for _, id := range labels {
		inputs[id] = slices.Clone(p.inputs[id].value)
	}
	if plan.Mode == "connected" && p.Role == "owner" {
		s.constrainCache()
		ctx = s.cache.Attach(ctx, p.Actor, p.Library, "connected/1", plan.Base != "")
	}
	exec := provider.Execution{Research: sel, Automatic: sel != nil && p.Role != "owner", Store: s.Store, Ledger: s.Ledger, Actor: p.Actor, Connections: s.Connections, Inputs: inputs}
	exec.Progress = func() { s.mu.Lock(); active.pages++; s.mu.Unlock() }
	exec.Guard = func(save func() error) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		now := s.Store.Now()
		if s.stopping || generation != s.generation || !s.mounted() || ctx.Err() != nil || !now.Before(p.Expiry) {
			return library.Denied
		}
		for id := range inputs {
			if !now.Before(p.inputs[id].expires) {
				return library.Denied
			}
		}
		for _, v := range s.sessions {
			if v == p {
				if save != nil {
					return save()
				}
				return nil
			}
		}
		return library.Denied
	}
	go func() {
		defer close(active.done)
		defer cancel()
		defer func() {
			for _, value := range inputs {
				clear(value)
			}
		}()
		run, err := exec.Discover(ctx, plan, q)
		s.mu.Lock()
		defer s.mu.Unlock()
		state, snapshot := "complete", run.ID
		if err != nil {
			state, snapshot = "failed", ""
			if ctx.Err() != nil || err == library.Denied {
				state = "cancelled"
			}
		} else if plan.Probe {
			state, snapshot = "probe_"+run.Sources[0].Status, ""
		}
		if s.mounted() {
			if _, err := s.Store.DB.Exec("update jobs set state=?,run=? where id=?", state, snapshot, id); err != nil {
				s.jobError = id
			}
		}
		p.abort = nil
		s.running = nil
	}()
	return 202, M{"job": id, "state": "running", "status_url": "/v1/jobs/" + id}
}

func (s *Server) cancelJob(p *Principal, id string, b []byte) (int, M) {
	if library.Decode(b, &struct{}{}) != nil {
		return errResult(library.Invalid)
	}
	active := s.running
	if active == nil || active.id != id || p.Role != "owner" && p.Actor != active.actor {
		return errResult(library.Missing)
	}
	active.cancel()
	return 200, M{"job": id, "state": "cancellation_requested"}
}

func (s *Server) StopJobs() {
	s.mu.Lock()
	s.stopping = true
	active := s.running
	if active != nil {
		active.cancel()
	}
	for _, p := range s.sessions {
		p.expireInputs(time.Time{})
	}
	s.mu.Unlock()
	if active != nil {
		<-active.done
	}
}
