// SPDX-License-Identifier: Apache-2.0
package server

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestScopeReductionOnExport(t *testing.T) {
	c := setup(t)
	store := c.app.Store
	p := c.app.sessions[library.Hash([]byte(c.token))]
	issue := func(scopes []string) client {
		return client{c.app, c.app.issue(Principal{Actor: p.Actor, Library: p.Library, Role: p.Role, Expiry: store.Now().Add(time.Hour), Scopes: scopes})}
	}
	for _, aud := range []string{"local", "share"} {
		start := "preview-" + aud
		body := string(library.JSON(library.Export{Run: "s1", Audience: aud, Revision: store.Revision()}))
		w := c.do("exports", start, body)
		var reply struct{ ID, Digest string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Digest == "" || reply.ID == "" {
			t.Fatal(w.Code)
		}
		path := "exports/" + reply.ID
		confirmation := string(library.JSON(M{"digest": reply.Digest}))
		if v := c.do(path+"/confirm", "confirm-"+aud, confirmation); v.Code != 200 {
			t.Fatal(v.Code)
		}
		q := "?audience=" + aud + "&revision=" + strconv.Itoa(store.Revision())
		for i, scope := range p.Scopes {
			test := issue(slices.Delete(slices.Clone(p.Scopes), i, i+1))
			for _, req := range [][3]string{
				{"exports", start, body},
				{"exports", "another-" + aud, body},
				{path + "/confirm", "confirm-" + aud, confirmation},
				{path, "", ""},
				{"runs/s1/stream-preview" + q, "", ""},
				{"runs/s1/stream" + q, "", ""},
			} {
				w := test.do(req[0], req[1], req[2])
				if w.Code != 403 || strings.Contains(w.Body.String(), reply.ID) || strings.Contains(w.Body.String(), "temperature") {
					t.Error(aud, "without", scope, req[0], w.Code)
				}
			}
		}
		read := issue([]string{"records:read", "review:read", "passages:read", "export:create", "search:local"})
		if v := read.do(path, "", ""); v.Code != 200 || !strings.Contains(v.Body.String(), "temperature") {
			t.Error("explicit read scope", v.Code)
		}
	}
	var receipts int
	if store.DB.QueryRow("select count(*) from receipt").Scan(&receipts) != nil || receipts != 4 {
		t.Error("unexpected write", receipts)
	}
}

func TestScopeReductionOnReview(t *testing.T) {
	c := setup(t)
	narrow := func(scopes ...string) client {
		return client{c.app, c.app.issue(Principal{Actor: "api", Role: "reader", Library: c.app.Store.Library, Expiry: c.app.Store.Now().Add(time.Hour), Scopes: scopes})}
	}
	minimal := narrow("records:read", "passages:read")
	reviews := narrow("records:read", "passages:read", "review:read")
	for _, path := range []string{"runs/s1/reviews", "runs/s1/review-state", "runs/s1/findings"} {
		if w := minimal.do(path, "", ""); w.Code != 403 {
			t.Error("private review exposed", path, w.Code)
		}
		if w := reviews.do(path, "", ""); w.Code != 200 {
			t.Error("missing review", path, w.Code)
		}
	}
	if w := minimal.do("evidence/ev1", "", ""); w.Code != 200 || strings.Contains(w.Body.String(), "reviewer") || strings.Contains(w.Body.String(), "scope") || !strings.Contains(w.Body.String(), "canopy") {
		t.Error("public quote projection", w.Code)
	}
}

func TestSearchWithoutPassageScope(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	r, e := st.Run("s1")
	if e != nil {
		t.Fatal(e)
	}
	r.Observations = []library.Observation{{ID: "obs", Edition: "e2", Fields: map[string]string{"abstract": "fixture-abstract-marker"}}}
	if _, e = st.DB.Exec("update run set content=? where id=?", library.JSON(r), r.ID); e != nil {
		t.Fatal(e)
	}
	for _, access := range []bool{true, false} {
		scopes := []string{"records:read", "search:local"}
		if access {
			scopes = append(scopes, "passages:read")
		}
		reader := client{c.app, c.app.issue(Principal{Actor: "api", Role: "reader", Library: st.Library, Expiry: st.Now().Add(time.Hour), Scopes: scopes})}
		for _, path := range []string{"runs/s1", "runs/s1/hits?limit=25"} {
			w := reader.do(path, "", "")
			if w.Code != 200 || access != strings.Contains(w.Body.String(), "fixture-abstract-marker") {
				t.Error("observation scope", path, w.Code)
			}
		}
	}
}
