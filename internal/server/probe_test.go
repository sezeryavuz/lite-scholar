// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func contactRequest(t *testing.T, a manager) func(any, int) M {
	t.Helper()
	const id = "crossref_polite"
	result := a.call("provider-bindings", M{"provider": id, "operation": library.ID("op"), "value": "fixture-" + library.ID("contact")}, 200)
	return func(token any, want int) M {
		t.Helper()
		return a.call("provider-test", M{"provider": id, "operation": library.ID("op"), "handle": result["handle"], "confirm": token}, want)
	}
}
func TestReviewedSpacingAndProbe(t *testing.T) {
	s := setup(t).app
	now := s.Store.Now()
	s.Store.Now = func() time.Time { return now }
	s.Ledger.Now = s.Store.Now
	a := manage(t, s)
	const id = "crossref_polite"
	rate := func(provider string, rate, expected float64) M {
		t.Helper()
		x := M{"provider": provider, "rate": rate}
		v := a.call("source-limits", x, 200)
		if v["effective_per_second"] != expected {
			t.Fatal("spacing preview", v["effective_per_second"])
		}
		x["confirm"] = v["digest"]
		return x
	}
	rate("crossref", 3, 1)
	early := rate(id, 2, 1)
	probe := contactRequest(t, a)
	a.call("source-limits", early, 409)
	rate(id, 0, 1)
	preferred := rate(id, 2, 2)
	result := a.call("source-limits", preferred, 200)
	if result["effective_spacing_ms"].(M)[id] != float64(500) {
		t.Fatal("settings disagree")
	}
	v := probe(nil, 200)
	if v["attempts"] != float64(1) || v["bytes"] != float64(65536) || v["forecast"].(M)["spacing_ms"] != float64(500) {
		t.Fatal("incorrect allowance")
	}
	if s.Ledger.SetOperator(policy.Bound{Routes: map[string]policy.Rule{id: {Bytes: 4096, SpacingMS: 2000}}}) != nil {
		t.Fatal("policy")
	}
	probe(v["confirm"], 409)
	v = probe(nil, 200)
	if v["bytes"] != float64(4096) || v["forecast"].(M)["spacing_ms"] != float64(2000) {
		t.Fatal("operator ignored")
	}
	now = now.Add(5 * time.Minute)
	probe(v["confirm"], 409)
	if budget, err := s.Ledger.Status(); err != nil || budget.Used.Attempts != 0 {
		t.Fatal("premature probe")
	}
	v = probe(nil, 200)
	result = probe(v["confirm"], 200)
	if result["status"] != "ok" || result["attempts"] != float64(1) {
		t.Fatal("confirmed probe", result["status"])
	}
	if err := s.Ledger.SetRoute(id, true, 0); err != nil {
		t.Fatal(err)
	}
	denied := probe(nil, 200)
	if denied["attempts"] != float64(0) || denied["forecast"].(M)["stop"] != "source disabled" {
		t.Fatal("disabled probe forecast")
	}
	probe(denied["confirm"], 409)
	if state, err := s.Ledger.Status(); err != nil || state.Used.Attempts != 1 || state.Used.Auto != 1 || state.Used.Bytes > 4096 {
		t.Fatal("wrong debit")
	}
}
func TestProbeGrantIdentity(t *testing.T) {
	for _, field := range []string{"project", "library", "owner", "session", "generation"} {
		t.Run(field, func(t *testing.T) {
			s := setup(t).app
			a := manage(t, s)
			probe := contactRequest(t, a)
			v := probe(nil, 200)
			p := s.sessions[library.Hash([]byte(a.cookie.Value))]
			b := p.binding
			wrong := library.ID("other")
			switch field {
			case "project":
				b.Project = wrong
			case "library":
				b.Library = wrong
			case "owner":
				b.Owner = wrong
			case "session":
				b.Session = wrong
			case "generation":
				b.Handle = wrong
			}
			probe(v["confirm"], 403)
			if state, err := s.Ledger.Status(); err != nil || state.Used.Attempts != 0 {
				t.Fatal("cross-scope debit")
			}
		})
	}
}
func TestRevocationDuringProbeSpacing(t *testing.T) {
	for _, action := range []string{"disconnect", "rotate", "logout", "reset"} {
		t.Run(action, func(t *testing.T) { checkWaitingProbe(t, action) })
	}
}
func checkWaitingProbe(t *testing.T, action string) {
	s := setup(t).app
	a := manage(t, s)
	if err := s.Ledger.SetRoute("crossref_polite", false, 4000); err != nil {
		t.Fatal(err)
	}
	probe := contactRequest(t, a)
	first := probe(nil, 200)
	probe(first["confirm"], 200)
	next := probe(nil, 200)
	p := s.sessions[library.Hash([]byte(a.cookie.Value))]
	handle := p.binding.Handle
	value := p.binding.value
	done := make(chan int, 1)
	go func() {
		w := a.request("POST", "owner/provider-test", "", bytes.NewReader(library.JSON(M{"provider": "crossref_polite", "operation": library.ID("op"), "handle": handle, "confirm": next["confirm"]})))
		done <- w.Code
	}()
	for end := time.Now().Add(2 * time.Second); ; {
		s.mu.Lock()
		active := false
		for _, action := range p.actions {
			if action.ready != nil {
				active = true
			}
		}
		s.mu.Unlock()
		if active {
			break
		}
		if time.Now().After(end) {
			t.Fatal("did not wait for rate slot")
		}
		time.Sleep(time.Millisecond)
	}
	switch action {
	case "disconnect":
		w := a.request("DELETE", "owner/provider-bindings", "", bytes.NewReader(library.JSON(M{"provider": "crossref_polite", "operation": library.ID("op"), "handle": handle})))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	case "rotate":
		a.call("provider-bindings", M{"provider": "crossref_polite", "operation": library.ID("op"), "handle": handle, "value": "fixture-" + library.ID("new")}, 200)
	case "logout":
		if w := a.request("DELETE", "session", "", nil); w.Code != 200 {
			t.Fatal(w.Code)
		}
	case "reset":
		plan := a.call("limits", M{"reset": true}, 200)
		a.call("limits", M{"reset": true, "confirm": plan["digest"]}, 200)
	}
	if erased := bytes.Equal(value, make([]byte, len(value))); erased == (action == "reset") {
		t.Fatal("wrong credential lifetime")
	}
	select {
	case status := <-done:
		if status != 200 && status != 401 && status != 409 {
			t.Fatal("cancelled probe", status)
		}
	case <-time.After(time.Second):
		t.Fatal("disconnect did not cancel waiting probe")
	}
	if state, err := s.Ledger.Status(); err != nil || state.Used.Attempts != 1 || len(state.Hosts) != 1 {
		t.Fatal("probe dispatched after revocation")
	}
}
