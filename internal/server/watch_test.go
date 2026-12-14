// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func TestReviewedWatchLifetime(t *testing.T) {
	s := setup(t).app
	t.Cleanup(s.StopJobs)
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	s.Store.Now = func() time.Time { return now }
	s.Ledger.Now = s.Store.Now
	a := manage(t, s)
	post := func(path string, v M, want int) M {
		return operatorReply(t, a.request("POST", path, library.ID("id"), bytes.NewReader(library.JSON(v))), want)
	}
	req := WatchRequest{Plan: provider.Plan{Mode: "practice", Question: "q1", Pages: 1}, First: now.Add(time.Minute), Expires: now.Add(48 * time.Hour), Hours: 6, Attempts: 3, Bytes: 2 << 20, Automatic: true}
	args := M{"request": req}
	preview := post("watches", args, 200)
	if len(preview["destinations"].([]any)) != 0 {
		t.Fatal("practice disclosed")
	}
	args["confirm"] = preview["digest"]
	changed := req
	changed.Bytes = 3 << 20
	post("watches", M{"request": changed, "confirm": args["confirm"]}, 409)
	id := post("watches", args, 201)["id"].(string)
	post("watches", args, 409)
	control := "watches/" + id + "/control"
	post(control, M{"action": "pause"}, 200)
	s.Maintain()
	post(control, M{"action": "resume"}, 200)
	grant := post("owner/operational-clients", M{"library": s.Store.Library, "minutes": 10, "operation": "issue-once", "scopes": []string{"records:read", "search:local", "discovery:run", "monitor:read", "monitor:run"}, "watch": id}, 201)
	c := client{s, grant["token"].(string)}
	operatorReply(t, c.do(control, "no-revoke", "{}"), 403)
	now = now.Add(time.Minute)
	s.Maintain()
	w, err := s.watchByID(id)
	if err != nil || len(w.History) != 0 {
		t.Fatal("timer enabled by default")
	}
	s.Watches = true
	operatorReply(t, c.do("watches/wrong/run", "no-other", "{}"), 403)
	path := "watches/" + id + "/run"
	first := operatorReply(t, c.do(path, "same-watch", "{}"), 202)
	if operatorReply(t, c.do(path, "same-watch", "{}"), 202)["job"] != first["job"] {
		t.Fatal("repeated slot")
	}
	wait := func(s *Server) {
		s.mu.Lock()
		active := s.running
		s.mu.Unlock()
		if active != nil {
			<-active.done
		}
	}
	wait(s)
	operatorReply(t, c.do(path, "too-soon", "{}"), 403)
	w, err = s.watchByID(id)
	if err != nil || len(w.History) != 1 || w.History[0].Attempts != 1 || w.History[0].Run == "" {
		t.Fatal(err, w.History)
	}
	s.StopJobs()
	// A new coordinator sees the same durable grant but cannot catch up a burst.
	s = New(s.Store, s.Ledger, origin)
	s.Watches = true
	defer s.StopJobs()
	now = now.Add(18 * time.Hour)
	s.Maintain()
	wait(s)
	s.Maintain()
	status, err := s.Ledger.Status()
	if err != nil || status.Used.Auto != 2 {
		t.Fatal("automatic accounting", err, status.Used.Auto)
	}
	w, err = s.watchByID(id)
	if err != nil || len(w.History) != 2 || w.State != "exhausted" {
		t.Fatal(err, w.State, w.History)
	}
	a = manage(t, s)
	post(control, M{"action": "revoke"}, 200)
	post(control, M{"action": "resume"}, 403)
	if w, e := s.watchByID(id); e != nil || w.State != "revoked" {
		t.Fatal("not revoked")
	}
}
