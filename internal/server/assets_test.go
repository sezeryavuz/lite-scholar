// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Run in both a complete checkout and the Docker build stage. A browser
// test of the former cannot detect a module missing only from the latter.
func TestEmbeddedBrowserFiles(t *testing.T) {
	s := setup(t).app
	read := func(path, name, mime string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", origin+path, nil))
		want, err := assets.ReadFile("web/" + name)
		if w.Code != 200 || err != nil || len(want) == 0 || !bytes.Equal(want, w.Body.Bytes()) {
			t.Fatalf("browser file %q absent or mismatched (%d)", name, w.Code)
		}
		h := w.Header()
		if h.Get("Content-Type") != mime+"; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Cache-Control") != "no-store" || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self'") {
			t.Fatal("browser file policy", name)
		}
		return want
	}
	index := read("/", "index.html", "text/html")
	if bytes.Contains(index, []byte("Simulate discovery")) || !bytes.Contains(index, []byte("desk.js")) {
		t.Fatal("production surface")
	}
	s.PracticeUI = true
	exercise := read("/", "exercise.html", "text/html")
	if !bytes.Contains(exercise, []byte("Simulate discovery")) {
		t.Fatal("offline exercises missing")
	}
	refs := regexp.MustCompile(`<(script|link)\s[^>]*(?:src|href)="([^"]+)"`).FindAllSubmatch(index, -1)
	files, err := assets.ReadDir("web")
	if err != nil || len(refs) != bytes.Count(index, []byte("<script"))+bytes.Count(index, []byte("<link")) {
		t.Fatal("browser references and embedded inventory differ")
	}
	seen := map[string]bool{}
	for _, ref := range refs {
		path := string(ref[2])
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path[1:], "/?#") || seen[path] {
			t.Fatal("expected one local reference per asset")
		}
		seen[path] = true
		mime := map[string]string{"script": "text/javascript", "link": "text/css"}[string(ref[1])]
		read(path, path[1:], mime)
	}
	for _, ref := range regexp.MustCompile(`<(script|link)\s[^>]*(?:src|href)="([^"]+)"`).FindAllSubmatch(exercise, -1) {
		path := string(ref[2])
		if !seen[path] {
			read(path, path[1:], "text/javascript")
			seen[path] = true
		}
	}
	if len(seen)+2 != len(files) || !seen["/page.js"] || !seen["/app.js"] {
		t.Fatal("reader or application unavailable")
	}
}
