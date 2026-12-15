// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"testing"
	"time"
)

func TestResearchScope(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	s := setupAt(t, func() time.Time { return now }).app
	t.Cleanup(s.StopJobs)
	a := manage(t, s)
	for _, id := range []string{"crossref", "arxiv"} {
		if err := s.Ledger.SetRoute(id, true, 0); err != nil {
			t.Fatal(err)
		}
	}
	request := func(in M, want int) M {
		return operatorReply(t, a.request("POST", "research", library.ID("key"), bytes.NewReader(library.JSON(in))), want)
	}
	local := request(M{"query": "shade"}, 200)
	if local["total"] != float64(0) {
		t.Fatal("training result in production")
	}
	denied := request(M{"query": "shade", "sources": []string{"crossref"}}, 200)
	if denied["coverage_complete"] != false {
		t.Fatal("incomplete scope")
	}
	var err error
	s.Connections, err = provider.Connect("arxiv,crossref", now)
	if err != nil {
		t.Fatal(err)
	}
	// Only previews are allowed here. A one-byte bound makes a real
	// reservation impossible, even on an accidental submission.
	input := M{"query": "cloud temperature", "sources": []string{"arxiv", "crossref"}, "requests": 1, "bytes": 1, "seconds": 10}
	view := request(input, 200)
	if view["state"] != "review" || len(view["providers"].([]any)) != 2 {
		t.Fatal("preview")
	}
	request(M{"query": "altered", "confirm": view["confirm"]}, 409)
	grant := a.call("operational-clients", M{"library": s.Store.Library, "operation": "bounded-research", "minutes": 2, "scopes": []string{"records:read", "search:local", "discovery:run", "research:public"}, "research": []M{input}}, 201)
	c := client{s, grant["token"].(string)}
	operatorReply(t, c.do("research", "disallowed-1", `{"query":"unapproved"}`), 403)
	operatorReply(t, c.do("research", "disallowed-2", `{"query":"cloud temperature","requests":2}`), 403)
	body := `{"query":"cloud temperature"}`
	accepted := operatorReply(t, c.do("research", "accepted-1", body), 202)
	if operatorReply(t, c.do("research", "accepted-1", body), 202)["job"] != accepted["job"] {
		t.Fatal("second job")
	}
	operatorReply(t, c.do("research", "accepted-2", body), 403)
	operatorReply(t, c.do("research", "accepted-3", string(library.JSON(input))), 403)
	s.StopJobs()
	status, err := s.Ledger.Status()
	if err != nil || status.Used.Attempts != 0 {
		t.Fatal("unexpected traffic", err)
	}
	a.call("revoke-client", M{"actor": grant["actor"]}, 200)
	operatorReply(t, c.do("research", "new-request", body), 401)
}
