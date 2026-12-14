// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func operatorReply(t *testing.T, w *httptest.ResponseRecorder, code int) M {
	t.Helper()
	var v M
	if w.Code != code || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("response %d, expected %d", w.Code, code)
	}
	return v
}

func TestOperationalWorkflow(t *testing.T) {
	s := setup(t).app
	t.Cleanup(s.StopJobs)
	a := manage(t, s)
	post := func(path string, v M, want int) M {
		return operatorReply(t, a.request("POST", path, library.ID("id"), bytes.NewReader(library.JSON(v))), want)
	}
	const path = "owner/operational-clients"
	args := M{"library": s.Store.Library, "minutes": 10, "operation": "issue-once", "scopes": []string{"records:read", "search:local", "discovery:run"}}
	grant := post(path, args, 201)
	post(path, args, 422)
	c := client{s, grant["token"].(string)}
	for _, path := range []string{"owner/providers", "usage", "subscriptions", "editions/e2/passages?section=Results"} {
		operatorReply(t, c.do(path, "", ""), 403)
	}
	for _, path := range []string{"example", "simulations", "owner/operational-clients", "imports", "exports", "subscriptions", "relations"} {
		operatorReply(t, c.do(path, "test-request", "{}"), 403)
	}
	cap := operatorReply(t, c.do("capabilities", "", ""), 200)
	if cap["network"] != false || len(cap["sources"].([]any)) != 43 {
		t.Fatal("unexpected access")
	}
	operatorReply(t, c.do("discoveries", "no-public", `{"plan":{"mode":"connected","question":"q1","pages":1,"routes":[{"provider":"crossref","operation":"search","terms":"shade"}]}}`), 403)
	plan := M{"mode": "practice", "question": "q1", "pages": 1}
	v := M{"plan": plan}
	view := operatorReply(t, c.do("discoveries", "see-first", string(library.JSON(v))), 200)
	if len(view["destinations"].([]any)) != 0 {
		t.Fatal("practice disclosed")
	}
	v["confirm"] = view["digest"]
	body := string(library.JSON(v))
	var wg sync.WaitGroup
	replies := make([]*httptest.ResponseRecorder, 8)
	for i := range replies {
		wg.Go(func() { replies[i] = c.do("discoveries", "same-operation", body) })
	}
	wg.Wait()
	job := operatorReply(t, replies[0], 202)["job"].(string)
	for _, r := range replies {
		if operatorReply(t, r, 202)["job"] != job {
			t.Fatal("double dispatch")
		}
	}
	operatorReply(t, c.do("discoveries", "same-operation", "{}"), 409)
	operatorReply(t, c.do("discoveries", "second-attempt", body), 409)
	s.mu.Lock()
	active := s.running
	s.mu.Unlock()
	if active != nil {
		<-active.done
	}
	result := operatorReply(t, c.do("jobs/"+job, "", ""), 200)
	if result["state"] != "complete" {
		t.Fatal(result)
	}
	snapshot := operatorReply(t, c.do("runs/"+result["run"].(string), "", ""), 200)
	if snapshot["mode"] != "practice" || snapshot["coverage_complete"] != false || len(snapshot["hits"].([]any)) != 2 || snapshot["observations"] != nil {
		t.Fatal("missing gap or excess access")
	}
	status, err := s.Ledger.Status()
	if err != nil || status.Used.Attempts != 1 {
		t.Fatal("usage", err, status.Used)
	}
	post("owner/revoke-client", M{"actor": grant["actor"]}, 200)
	operatorReply(t, c.do("session", "", ""), 401)
}

func TestDelegationAndConnectionInputs(t *testing.T) {
	s := setup(t).app
	t.Cleanup(s.StopJobs)
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	s.Store.Now = func() time.Time { return now }
	s.Ledger.Now = s.Store.Now
	var err error
	s.Connections, err = provider.Connect("crossref,opencitations", now)
	if err != nil {
		t.Fatal(err)
	}
	a := manage(t, s)
	post := func(path string, v M, want int) M {
		return operatorReply(t, a.request("POST", path, library.ID("id"), bytes.NewReader(library.JSON(v))), want)
	}
	input := "owner/connection-input"
	load := func(want int) {
		post(input, M{"provider": "opencitations", "load": true, "operation": library.ID("id")}, want)
	}
	load(403)
	var secret []byte
	s.RuntimeInput = func(lib, id string) ([]byte, error) {
		if lib != s.Store.Library || id != "opencitations" {
			return nil, library.Denied
		}
		secret = []byte("protected-synthetic")
		return secret, nil
	}
	load(200)
	if len(secret) == 0 || strings.Trim(string(secret), "\x00") != "" {
		t.Fatal("uncleared credential")
	}
	post(input, M{"provider": "opencitations", "remove": true, "operation": library.ID("id")}, 200)
	for i, canary := range []string{"sample-test-only", "rotated-test-only"} {
		previous := s.sessions[library.Hash([]byte(a.cookie.Value))].inputs["opencitations"].value
		v := post(input, M{"operation": library.ID("id"), "provider": "opencitations", "value": canary}, 200)
		if strings.Contains(string(library.JSON(v)), canary) || i > 0 && strings.Trim(string(previous), "\x00") != "" {
			t.Fatal("input visible")
		}
	}
	post(input, M{"operation": library.ID("id"), "provider": "crossref", "value": "not-accepted"}, 422)
	post(input, M{"operation": library.ID("id"), "provider": "opencitations", "remove": true}, 200)
	query := M{"provider": "crossref", "operation": "search", "terms": "shade"}
	plan := M{"question": "q1", "mode": "connected", "pages": 1, "routes": []M{query}}
	view := post("discoveries", M{"plan": plan}, 200)
	args := M{"operation": library.ID("id"), "library": s.Store.Library, "minutes": 1, "scopes": []string{"records:read", "search:local", "discovery:run", "search:public"}, "plan": plan, "confirm": view["digest"]}
	grant := post("owner/operational-clients", args, 201)
	c := client{s, grant["token"].(string)}
	operatorReply(t, c.do("discoveries", "review-same", string(library.JSON(M{"plan": plan}))), 200)
	query["terms"] = "another"
	operatorReply(t, c.do("discoveries", "not-approved", string(library.JSON(M{"plan": plan}))), 403)
	now = now.Add(time.Minute)
	operatorReply(t, c.do("session", "", ""), 401)
	state, err := s.Ledger.Status()
	if err != nil || state.Used.Attempts != 0 {
		t.Fatal("preview made requests")
	}
}

func TestCancelBeforeDispatch(t *testing.T) {
	s := setup(t).app
	t.Cleanup(s.StopJobs)
	a := manage(t, s)
	s.mu.Lock()
	p := s.sessions[library.Hash([]byte(a.cookie.Value))]
	v := M{"plan": M{"mode": "practice", "question": "q1", "pages": 1}}
	_, view := s.discover(p, library.JSON(v))
	v["confirm"] = view["digest"]
	status, _ := s.discover(p, library.JSON(v))
	job := s.running
	if status != 202 || job == nil {
		s.mu.Unlock()
		t.Fatal("no job")
	}
	denied, _ := s.cancelJob(&Principal{Actor: "other"}, job.id, []byte("{}"))
	cancelled, _ := s.cancelJob(p, job.id, []byte("{}"))
	s.mu.Unlock()
	<-job.done
	result := operatorReply(t, a.request("GET", "jobs/"+job.id, "", nil), 200)
	state, err := s.Ledger.Status()
	if err != nil || denied != 404 || cancelled != 200 || result["state"] != "cancelled" || state.Used.Attempts != 0 {
		t.Fatal(err, result)
	}
}
