// SPDX-License-Identifier: Apache-2.0
package server

import (
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Keep the same actor, library and key. A new authorization must never
// inherit the access under which the original receipt was written.
func TestReceiptRequiresCurrentAccess(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	p := c.app.sessions[library.Hash([]byte(c.token))]
	p.Scopes = append(p.Scopes, "import:write")
	const locate = "editions/e2/locate"
	const locations = "editions/e2/locations"
	const phrase = `{"literal":"Shade reduced"}`
	const question = `{"original":"Scope test"}`
	for _, req := range []struct {
		path, key, body string
		code            int
	}{
		{locate, "lookup-key", phrase, 200},
		{locations, "local-location", "{}", 200},
		{"searches", "question-key", question, 201},
	} {
		if w := c.do(req.path, req.key, req.body); w.Code != req.code {
			t.Fatal(req.path, w.Code)
		}
	}
	before := st.Revision()
	token := func(scopes ...string) client {
		return client{c.app, c.app.issue(Principal{Actor: p.Actor, Library: p.Library, Role: p.Role, Expiry: st.Now().Add(time.Hour), Scopes: scopes})}
	}
	for _, other := range []client{token(), token("passages:read"), token("import:write")} {
		v := other.do(locate, "lookup-key", phrase)
		if v.Code != 403 || strings.Contains(v.Body.String(), "start") {
			t.Error("narrower read", v.Code)
		}
		v = other.do("searches", "question-key", question)
		if v.Code != 403 || strings.Contains(v.Body.String(), "question") {
			t.Error("narrower write", v.Code)
		}
	}
	if w := c.do(locate, "lookup-key", `{"literal":"canopy"}`); w.Code != 409 {
		t.Fatal("payload mismatch", w.Code)
	}
	if e := st.Revoke("e2"); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{locate, locations} {
		key, body := "lookup-key", phrase
		if path == locations {
			key, body = "local-location", "{}"
		}
		w := c.do(path, key, body)
		if w.Code != 403 || strings.Contains(w.Body.String(), "start") || strings.Contains(w.Body.String(), "available") {
			t.Fatal("withdrawal", path, w.Code)
		}
	}
	var n int
	if e := st.DB.QueryRow("select count(*) from receipt").Scan(&n); e != nil || n != 3 || st.Revision() != before {
		t.Fatal("unexpected dispatch", n, e)
	}
}

func TestReceiptChecksExpiration(t *testing.T) {
	c := setup(t)
	c.app.sessions[library.Hash([]byte(c.token))].Scopes = append(c.app.sessions[library.Hash([]byte(c.token))].Scopes, "import:write")
	st := c.app.Store
	m, e := st.Edition("e2")
	if e != nil {
		t.Fatal(e)
	}
	now := st.Now()
	st.Now = func() time.Time { return now }
	m.Rights.Until = now.Add(time.Minute).UTC().Format(time.RFC3339)
	if _, e = st.DB.Exec("update edition set meta=? where id=?", library.JSON(m), m.ID); e != nil {
		t.Fatal(e)
	}
	get := func() int { return c.do("editions/e2/locate", "expiry-test", `{"literal":"Shade reduced"}`).Code }
	if n := get(); n != 200 {
		t.Fatal(n)
	}
	now = now.Add(time.Minute)
	if n := get(); n != 403 {
		t.Fatal("expired before purge", n)
	}
}
