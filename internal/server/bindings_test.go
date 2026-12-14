package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionBinding(t *testing.T) {
	c := setup(t)
	s := c.app
	login := httptest.NewRequest("POST", origin+"/v1/session", bytes.NewBufferString(s.Bootstrap))
	login.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, login)
	cookie := rec.Result().Cookies()[0]
	var x M
	json.Unmarshal(rec.Body.Bytes(), &x)
	canary := "fixture-" + library.ID("canary")
	call := func(op, method string, body M, status int) M {
		req := httptest.NewRequest(method, origin+"/v1/owner/"+op, bytes.NewReader(library.JSON(body)))
		req.AddCookie(cookie)
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF", x["csrf"].(string))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if bytes.Contains(w.Body.Bytes(), []byte(canary)) {
			t.Fatal("echo")
		}
		if w.Code != status {
			t.Fatal(op, w.Code)
		}
		var v M
		json.Unmarshal(w.Body.Bytes(), &v)
		return v
	}
	bind := func(prov string, handle any, status int) M {
		return call("provider-bindings", "POST", M{"provider": prov, "value": canary, "operation": library.ID("op"), "handle": handle}, status)
	}
	bind("hn_search", "", 422)
	first := bind("openalex", "", 200)
	call("providers", "GET", nil, 200)
	probe := func(handle, confirm any, status int) M {
		return call("provider-test", "POST", M{"provider": "openalex", "operation": library.ID("op"), "handle": handle, "confirm": confirm}, status)
	}
	view := probe(first["handle"], "", 200)
	next := bind("openalex", first["handle"], 200)
	probe(first["handle"], view["confirm"], 403)
	probe(next["handle"], view["confirm"], 409)
	view = probe(next["handle"], "", 200)
	before, _ := s.Ledger.Status()
	if before.Used.Attempts != 0 {
		t.Fatal("automatic request")
	}
	result := probe(next["handle"], view["confirm"], 200)
	if result["status"] != "ok" {
		t.Fatal("probe")
	}
	after, _ := s.Ledger.Status()
	if after.Used.Attempts != 1 || after.Used.Auto != 1 {
		t.Fatal(after)
	}
	call("provider-bindings", "DELETE", M{"operation": library.ID("op"), "provider": "openalex", "handle": next["handle"]}, 200)
	probe(next["handle"], "", 403)
	b, e := s.Store.Bundle(library.Export{Audience: "local", Revision: s.Store.Revision(), Run: "s1"})
	if e != nil || bytes.Contains(library.Canonical(b), []byte(canary)) {
		t.Fatal("export disclosure")
	}
	if e := filepath.WalkDir(s.Store.Root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		buf, e := os.ReadFile(path)
		if bytes.Contains(buf, []byte(canary)) {
			t.Fatal("persisted canary")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
