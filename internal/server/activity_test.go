// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestDiagnosticRedaction(t *testing.T) {
	c := setup(t)
	s := c.app
	s.Store.Profile = library.Defaults(true)
	a := manage(t, s)
	secret := library.ID("canary")
	content := "fixture-" + secret
	key := library.ID("op")
	w := a.request("POST", "owner/provider-bindings", key, bytes.NewReader(library.JSON(M{"provider": "crossref_polite", "operation": key, "value": content})))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	id := w.Header().Get("X-Request-ID")
	if !strings.HasPrefix(id, "req_") {
		t.Fatal("request id")
	}
	if out := a.request("POST", "searches", library.ID("act"), bytes.NewReader(library.JSON(M{"original": secret, "query": "field", "language": "en", "mode": "ranked"}))); out.Code != 201 {
		t.Fatal(out.Code)
	}
	directory := filepath.Join(s.Store.Root, "diagnostics")
	list, e := os.ReadDir(directory)
	if e != nil || len(list) != 2 {
		t.Fatal("events", e, len(list))
	}
	for _, entry := range list {
		data, e := os.ReadFile(filepath.Join(directory, entry.Name()))
		if e != nil {
			t.Fatal(e)
		}
		for _, marker := range []string{secret, key, a.csrf, a.cookie.Value, "crossref_polite", "/v1/", "fixture-"} {
			if bytes.Contains(data, []byte(marker)) || strings.Contains(entry.Name(), marker) {
				t.Fatal("private field reached diagnostics")
			}
		}
		if entry.Name() == "event-"+id && (!bytes.Contains(data, []byte(id)) || !bytes.Contains(data, []byte("operation=bind"))) {
			t.Fatal("request id mismatch")
		}
	}
}
