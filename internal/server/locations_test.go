// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestLocationReceipt(t *testing.T) {
	c := setup(t)
	s := c.app
	a := manage(t, s)
	in := M{"scenario": M{"sources": []string{"unpaywall"}}}
	post := func(key string) (int, M) {
		w := a.request("POST", "simulations", key, bytes.NewReader(library.JSON(in)))
		var out M
		if w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Error("reply", w.Code)
		}
		return w.Code, out
	}
	if w := c.do("simulations", "denied-location", string(library.JSON(in))); w.Code != 403 {
		t.Fatal(w.Code)
	}
	status, v := post("locations-preview")
	if status != 200 || v["location_review"] != nil {
		t.Fatal("preview", status)
	}
	in["confirm"] = v["digest"]
	const clients = 12
	var wg sync.WaitGroup
	var replies [clients]M
	for i := range clients {
		wg.Go(func() {
			code, r := post("locations-approved")
			if code != 201 {
				t.Errorf("confirmation %d", code)
			}
			replies[i] = r
		})
	}
	wg.Wait()
	views := 0
	run, ok := replies[0]["run"].(string)
	if !ok {
		t.Fatal("run")
	}
	for _, r := range replies {
		if r["run"] != run {
			t.Fatal("double dispatch")
		}
		if review, ok := r["location_review"].(M); ok {
			views++
			copies, ok := review["copies"].([]any)
			if !ok || len(copies) != 2 || review["status"] != "hybrid" || r["transient"] != "display only" {
				t.Fatal("missing review")
			}
			for _, key := range []string{"example.org", "@", "plot.pdf", "/archive/200", "https://"} {
				if bytes.Contains(library.JSON(review), []byte(key)) {
					t.Fatal("unsafe review field")
				}
			}
		} else if r["transient"] != "discarded" {
			t.Error("unclear replay")
		}
	}
	if views != 1 {
		t.Error("display count", views)
	}
	if code, v := post("locations-approved"); code != 201 || v["transient"] != "discarded" || v["location_review"] != nil || v["run"] != run {
		t.Error("receipt", code)
	}
	delete(in, "confirm")
	if code, _ := post("locations-approved"); code != 409 {
		t.Error("key reuse", code)
	}
	if state, e := s.Ledger.Status(); e != nil || state.Used.Attempts != 1 || state.Used.Files != 0 {
		t.Error("settlement", e)
	}
	saved, e := s.Store.Run(run)
	if e != nil || len(saved.Hits) != 0 || len(saved.Observations) != 0 || len(saved.Sources) != 1 || saved.Sources[0].Attempts != 1 {
		t.Fatal("fictitious evidence", e)
	}
	var count int
	if e = s.Store.DB.QueryRow("select count(*) from edition where source='unpaywall'").Scan(&count); e != nil || count != 0 {
		t.Fatal("stored edition", e)
	}
	inspect := func(b []byte) {
		for _, pattern := range []string{"plot.pdf", "/archive/200", "2026-02-19T08:20:45Z", "acceptedVersion", "pdf_reported", "publishedVersion"} {
			if bytes.Contains(b, []byte(pattern)) {
				t.Error("location retained", pattern)
			}
		}
	}
	for _, aud := range []string{"local", "share"} {
		b, e := s.Store.Bundle(library.Export{Run: run, Audience: aud, Revision: s.Store.Revision()})
		if e != nil {
			t.Fatal("export", e)
		}
		inspect(library.Canonical(b))
	}
	e = filepath.WalkDir(s.Store.Root, func(path string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		b, e := os.ReadFile(path)
		if e == nil {
			inspect(b)
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
}
