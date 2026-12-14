// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func (a manager) request(method, route, key string, body io.Reader, media ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, origin+"/v1/"+route, body)
	req.AddCookie(a.cookie)
	if len(media) == 1 {
		req.Header.Set("Content-Type", media[0])
	}
	req.Header.Set("Origin", origin)
	req.Header.Set("X-CSRF", a.csrf)
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	a.s.ServeHTTP(w, req)
	return w
}

func TestLogoutBeforeFallback(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	input := M{"scenario": M{"sources": []string{"hn_official", "crossref"}}}
	preview := a.request("POST", "simulations", "check-preview", bytes.NewReader(library.JSON(input)))
	var v M
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &v) != nil {
		t.Fatal("preview", preview.Code)
	}
	input["confirm"] = v["digest"]
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- a.request("POST", "simulations", "check-cancel", bytes.NewReader(library.JSON(input))) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		x, e := s.Ledger.Status()
		if e != nil || time.Now().After(deadline) {
			t.Fatal("first receipt", e)
		}
		if x.Used.Attempts == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	seen := a.request("GET", "owner/discovery", "", nil)
	if seen.Code != 200 || !bytes.Contains(seen.Body.Bytes(), []byte("provisional")) || !bytes.Contains(seen.Body.Bytes(), []byte(`"source":"hn_official"`)) {
		t.Fatal("missing provisional page", seen.Code)
	}
	if r := a.request("DELETE", "session", "logout-test", nil); r.Code != 200 {
		t.Fatal("logout", r.Code)
	}
	if stale := a.request("GET", "owner/discovery", "", nil); stale.Code != 401 {
		t.Fatal("revoked preview")
	}
	w := <-done
	if w.Code != 401 || bytes.Contains(w.Body.Bytes(), []byte("run_")) {
		t.Fatal("revoked caller received a result", w.Code)
	}
	after, e := s.Ledger.Status()
	if e != nil || after.Used.Attempts != 1 || after.Providers["crossref"].Attempts != 0 {
		t.Fatal("continued dispatch after logout", e, after.Used)
	}
}

func TestSlowBodyDoesNotBlockRevocation(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	r, w := io.Pipe()
	defer w.Close()
	finished := make(chan int, 1)
	const media = "multipart/form-data; boundary=synthetic-upload"
	go func() { defer r.Close(); finished <- a.request("POST", "imports", "slow-attachment", r, media).Code }()
	if _, e := w.Write([]byte("--synthetic-upload\r\n")); e != nil {
		t.Fatal(e)
	}
	if v := a.request("POST", "imports", "second-upload", nil, media); v.Code != 429 {
		t.Fatal("missing admission limit", v.Code)
	}
	if v := a.request("DELETE", "session", "logout-test", nil); v.Code != 200 {
		t.Fatal("logout", v.Code)
	}
	w.Close()
	if code := <-finished; code != 401 {
		t.Fatal("revoked body accepted", code)
	}
}

func TestBindingPrincipalAndOperation(t *testing.T) {
	one, two := setup(t).app, setup(t).app
	a, b := manage(t, one), manage(t, two)
	// The same local alias and operation id must not transfer authority.
	op := library.ID("op")
	value := "fixture-" + library.ID("red")
	x := M{"provider": "openalex", "value": value, "operation": op}
	oneBinding := a.call("provider-bindings", x, 200)
	if replay := a.call("provider-bindings", x, 200); replay["handle"] != oneBinding["handle"] {
		t.Fatal("duplicate binding")
	}
	x["value"] = "fixture-" + library.ID("green")
	a.call("provider-bindings", x, 409)
	twoBinding := b.call("provider-bindings", x, 200)
	if twoBinding["handle"] == oneBinding["handle"] {
		t.Fatal("shared handle")
	}
	ask := M{"operation": library.ID("op"), "provider": "openalex", "handle": oneBinding["handle"]}
	b.call("provider-test", ask, 403)
	if v := a.request("POST", "owner/provider-test", "", bytes.NewReader(library.JSON(ask))); v.Code != 200 {
		t.Fatal(v.Code)
	}
	ask["operation"] = library.ID("op")
	preview := a.call("provider-test", ask, 200)
	ask["operation"] = library.ID("op")
	ask["confirm"] = preview["confirm"]
	b.call("provider-test", ask, 403)
	var wg sync.WaitGroup
	answers := make([]string, 20)
	for i := range answers {
		wg.Go(func() {
			result := a.request("POST", "owner/provider-test", "", bytes.NewReader(library.JSON(ask)))
			if result.Code != 200 || bytes.Contains(result.Body.Bytes(), []byte(value)) {
				t.Error("binding test status", result.Code)
			}
			answers[i] = result.Body.String()
		})
	}
	wg.Wait()
	for _, v := range answers {
		if v != answers[0] {
			t.Fatal("different receipt")
		}
	}
	ask["confirm"] = "changed"
	a.call("provider-test", ask, 409)
	for i, app := range []*Server{one, two} {
		usage, e := app.Ledger.Status()
		if e != nil || usage.Used.Attempts != 1-i || usage.Used.Auto != 1-i {
			t.Fatal("unexpected test dispatch", usage.Used, e)
		}
	}
	// Expiry destroys the value even if the caller retains its handle.
	current := one.sessions[library.Hash([]byte(a.cookie.Value))]
	old := current.binding.value
	current.binding.Expires = one.Store.Now()
	ask["operation"] = library.ID("op")
	a.call("provider-test", ask, 403)
	if current.binding != nil || !bytes.Equal(old, make([]byte, len(old))) {
		t.Fatal("memory not cleared")
	}
}

func TestResetRetiresGrantsPreservesHistory(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	before := s.Store.Profile
	revision := s.Store.Revision()
	add := func(name string) library.Subscription {
		now := s.Store.Now()
		sub, e := s.Store.Register(library.Subscription{Owner: "owner", Library: s.Store.Library, Lineage: name, Period: "daily", Zone: "UTC", Attempts: 1, Allowed: []string{"crossref"}, Next: now.Add(time.Hour), Expires: now.Add(10 * 24 * time.Hour), ValidUntil: now.Add(time.Hour)})
		if e != nil {
			t.Fatal(e)
		}
		return sub
	}
	inactive := add("saved")
	if _, e := s.Store.ControlSubscription(inactive.ID, "owner", "pause"); e != nil {
		t.Fatal(e)
	}
	if e := s.Ledger.SetRoute("crossref", true, 0); e != nil {
		t.Fatal(e)
	}
	v := a.call("provider-bindings", M{"provider": "openalex", "operation": library.ID("op"), "value": "fixture-" + library.ID("canary")}, 200)
	preview := a.call("provider-test", M{"provider": "openalex", "handle": v["handle"], "operation": library.ID("op")}, 200)
	a.call("provider-test", M{"provider": "openalex", "handle": v["handle"], "operation": library.ID("op"), "confirm": preview["confirm"]}, 200)
	pending := a.call("provider-test", M{"provider": "openalex", "handle": v["handle"], "operation": library.ID("op")}, 200)
	edit := a.call("limits", M{"reset": true}, 200)
	active := add("pending")
	a.call("limits", M{"reset": true, "confirm": edit["digest"]}, 409)
	edit = a.call("limits", M{"reset": true}, 200)
	if edit["revoke_schedules"] != float64(2) {
		t.Fatal("withdrawal count")
	}
	result := a.call("limits", M{"reset": true, "confirm": edit["digest"]}, 200)
	if result["binding"].(map[string]any)["handle"] != v["handle"] {
		t.Fatal("reset deleted session value")
	}
	a.call("limits", M{"reset": true, "confirm": edit["digest"]}, 409)
	a.call("provider-test", M{"provider": "openalex", "handle": v["handle"], "operation": library.ID("op"), "confirm": pending["confirm"]}, 409)
	for _, id := range []string{active.ID, inactive.ID} {
		row, e := s.Store.Subscription(id, "owner")
		if e != nil || row.State != "revoked" || row.Grant != "" {
			t.Fatal("grant survived")
		}
		if _, e := s.Store.ControlSubscription(id, "owner", "resume"); e != library.Denied {
			t.Fatal("resumed after reset")
		}
	}
	state, e := s.Ledger.Status()
	if e != nil || state.Used.Attempts != 1 || state.Used.Auto != 1 || len(state.Preferences) != 0 || s.Store.Revision() != revision || s.Store.Profile != before {
		t.Fatal("history changed", e)
	}
}

func TestNoticeSourceStop(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	input := M{"csv": "edition,action,date,reporter,link\ne2,corrected,2025-12-01,Fictional,\n"}
	post := func(key string, code int) M {
		w := a.request("POST", "notice-imports", key, bytes.NewReader(library.JSON(input)))
		var result M
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(key, w.Code, w.Body.String())
		}
		return result
	}
	v := post("check-notice", 200)
	input["confirm"] = v["preview"].(map[string]any)["digest"]
	before := s.Store.Revision()
	a.call("source-limits", M{"provider": "notice_csv", "rate": 1}, 422)
	pref := M{"provider": "notice_csv", "disabled": true}
	preview := a.call("source-limits", pref, 200)
	if preview["local"] != true || preview["disabled"] != true {
		t.Fatal("preview")
	}
	pref["confirm"] = preview["digest"]
	a.call("source-limits", pref, 200)
	post("apply-disabled", 403)
	delete(input, "confirm")
	post("preview-disabled", 403)
	if s.Ledger.SetRoute("notice_csv", false, 0) != nil || s.Ledger.SetOperator(policy.Bound{Routes: map[string]policy.Rule{"notice_csv": {Disabled: true}}}) != nil {
		t.Fatal("operator")
	}
	post("operator-disabled", 403)
	u, err := s.Ledger.Status()
	if err != nil || u.Used.Attempts != 0 || before != s.Store.Revision() {
		t.Fatal("notice mutated state")
	}
}
