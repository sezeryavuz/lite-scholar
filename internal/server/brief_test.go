// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestLocalBriefScope(t *testing.T) {
	c := setup(t)
	app := c.app
	owner := manage(t, app)
	const route = "owner/brief/s1"
	const full = route + "?revision=15"
	call := func(path, tag string, code int) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", origin+"/v1/"+path, nil)
		req.Header.Set("Origin", origin)
		req.AddCookie(owner.cookie)
		if tag != "" {
			req.Header.Set("If-Match", tag)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected %d received %d", code, w.Code)
		}
		if code != 200 && bytes.Contains(w.Body.Bytes(), []byte("plot A")) {
			t.Fatal("content on failed read")
		}
		return w
	}
	call(full, "", 403)
	app.Briefs = true
	if c.do(full, "", "").Code != 403 {
		t.Fatal("bearer access")
	}
	call(route, "", 422)
	call(route+"?revision=15&revision=15", "", 422)
	call(full+"&query=read", "", 422)
	call(route+"?revision=14", "", 409)
	call("owner/brief/absent?revision=15", "", 404)
	if w := owner.request("POST", route, "unknown", strings.NewReader("{}")); w.Code != 404 {
		t.Fatal("mutation allowed")
	}
	ok := call(full, "", 200)
	var v library.Brief
	if json.Unmarshal(ok.Body.Bytes(), &v) != nil || len(v.Statements) != 1 || len(v.Pending) != 3 || v.Revision != 15 || v.Statements[0].Citations[0].Evidence != "ev1" || v.Statements[0].Citations[0].Scope != "plot A" {
		t.Fatal("omission or unscoped result")
	}
	digest := v.Digest
	v.Digest = ""
	if library.Digest(v) != digest {
		t.Fatal("digest")
	}
	tag := ok.Header().Get("ETag")
	if tag != "\""+digest+"\"" || !bytes.Equal(ok.Body.Bytes(), call(full, tag, 200).Body.Bytes()) {
		t.Fatal("unstable material")
	}
	call(full, "\"incorrect\"", 412)
	cached := func(want int) {
		req := httptest.NewRequest("GET", origin+"/v1/"+full, nil)
		req.Header.Set("If-None-Match", tag)
		req.AddCookie(owner.cookie)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != want || want == 304 && w.Body.Len() != 0 {
			t.Fatal("conditional response", w.Code)
		}
	}
	cached(304)
	st, e := app.Ledger.Status()
	if e != nil || st.Used.Attempts != 0 || app.Store.Revision() != 15 {
		t.Fatal("unexpected side effect")
	}
	if _, e = app.Store.Record(library.Event{Kind: "notice", Edition: "e2", Action: "retracted", Reporter: "fixture", Reviewer: "reader"}); e != nil {
		t.Fatal(e)
	}
	call(full, tag, 409)
	cached(409)
	call(route+"?revision=16", tag, 412)
	after := call(route+"?revision=16", "", 200)
	if !bytes.Contains(after.Body.Bytes(), []byte("insufficient evidence")) || bytes.Contains(after.Body.Bytes(), []byte("plot A")) {
		t.Fatal("stale assertion")
	}
	app.VolumeOK = func() bool { return true }
	call(route+"?revision=16", "", 403)
}
