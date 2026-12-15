package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const origin = "http://127.0.0.1:8762"

type client struct {
	app   *Server
	token string
}

func setup(t *testing.T) client {
	t.Helper()
	return setupAt(t, time.Now)
}

// Open the ledger with the same clock as the service. Switching to a fixed
// past date after initialization would correctly trigger rollback protection.
func setupAt(t *testing.T, now func() time.Time) client {
	t.Helper()
	root := t.TempDir()
	os.Chmod(root, 0700)
	st, e := library.Open(root, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(st.Close)
	st.Now = now
	if _, e = st.Example(); e != nil {
		t.Fatal(e)
	}
	l, e := policy.Open(root, st.Now)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(l.Close)
	s := New(st, l, origin)
	return client{s, s.issue(Principal{Actor: "api", Role: "reviewer", Library: st.Library, Expiry: st.Now().Add(48 * time.Hour), Scopes: []string{"search:local", "records:read", "review:write", "export:create", "passages:read"}})}
}
func (c client) do(path, key, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	req := httptest.NewRequest(method, origin+"/v1/"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, req)
	return w
}
func TestIdempotency(t *testing.T) {
	c := setup(t)
	var wg sync.WaitGroup
	out := make([]string, 20)
	for i := range out {
		wg.Go(func() {
			w := c.do("searches/q1/runs", "repeatable", `{"revision":3,"mode":"local"}`)
			if w.Code != 202 {
				t.Errorf("%d %s", w.Code, w.Body.String())
			}
			out[i] = w.Body.String()
		})
	}
	wg.Wait()
	for _, v := range out {
		if v != out[0] {
			t.Fatal("double dispatch")
		}
	}
	w := c.do("searches/q1/runs", "repeatable", `{ "mode":"local", "revision":3 }`)
	if w.Body.String() != out[0] {
		t.Fatal("canonical order")
	}
	if c.do("searches/q1/runs", "repeatable", `{"mode":"public"}`).Code != 409 {
		t.Fatal("conflicting payload")
	}
	var n int
	c.app.Store.DB.QueryRow("select count(*) from jobs").Scan(&n)
	if n != 1 {
		t.Fatal(n)
	}
}
func TestClient(t *testing.T) {
	c := setup(t)
	c.token = c.app.issue(Principal{Actor: "bounded", Library: c.app.Store.Library, Audience: "s1", Scopes: []string{"records:read", "passages:read"}, Expiry: time.Now().Add(time.Hour)})
	for _, v := range []struct {
		path, body string
		want       int
	}{
		{"runs/s1/hits", "", 200}, {"editions/e2/passages?section=Results", "", 200}, {"evidence/ev1", "", 200},
		{"runs/s0/hits", "", 404}, {"owner/providers", "", 403}, {"owner/provider-bindings", "{}", 403}, {"searches", "", 403}, {"searches/q1/runs", "{}", 403}, {"exports", "{}", 403}, {"alerts", "", 403}, {"runs/s1/reviews", "", 403}} {
		if w := c.do(v.path, "test-key", v.body); w.Code != v.want {
			t.Error(v.path, w.Code)
		}
	}
	c.app.sessions[library.Hash([]byte(c.token))].Library = "elsewhere"
	if c.do("runs/s1/hits", "", "").Code != 401 {
		t.Fatal("wrong library")
	}
}
func TestHTTPExport(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	x := library.Export{Run: "s1", Audience: "local", Revision: st.Revision()}
	body := string(library.JSON(x))
	w := c.do("exports", "example1", body)
	var v struct{ ID, Digest string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal(w.Body)
	}
	w = c.do("exports/"+v.ID+"/confirm", "example2", string(library.JSON(M{"digest": v.Digest})))
	b, e := st.Bundle(x)
	if e != nil || !bytes.Equal(w.Body.Bytes(), library.Canonical(b)) {
		t.Fatal("API export drift")
	}
	t0 := st.Now()
	st.Now = func() time.Time { return t0.Add(23 * time.Hour) }
	if w = c.do("exports", "example1", body); w.Code != 410 {
		t.Fatal(w.Code)
	}
}
func TestOriginAndBootstrap(t *testing.T) {
	c := setup(t)
	s := c.app
	login := func(code, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", origin+"/v1/session", strings.NewReader(code))
		r.Header.Set("Origin", site)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	code := s.Bootstrap
	if login(code, "https://example.org").Code != 403 {
		t.Fatal("origin")
	}
	w := login(code, origin)
	if w.Code != 200 || login(code, origin).Code != 401 {
		t.Fatal("bootstrap reuse")
	}
	r := httptest.NewRequest("POST", origin+"/v1/example", nil)
	r.AddCookie(w.Result().Cookies()[0])
	r.Header.Set("Origin", origin)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("csrf")
	}
}

func TestAmbiguousIdentifierNotice(t *testing.T) {
	c := setup(t)
	items, e := c.app.Store.Import([]library.Input{{Meta: library.Edition{Title: "Fictional item", Native: "109", Source: "local", DOI: "10.0000/ambiguous.", Rights: library.ExampleRights()}}})
	if e != nil {
		t.Fatal(e)
	}
	w := c.do("editions/"+items[0].ID, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "identifier_warning") || !strings.Contains(w.Body.String(), "10.0000/ambiguous.") {
		t.Fatalf("missing warning, status %d", w.Code)
	}
	w = c.do("editions/e2", "", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "identifier_warning") {
		t.Fatal("warning attached to another edition")
	}
}
