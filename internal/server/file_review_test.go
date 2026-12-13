// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"testing"
)

func TestFilePreviewRights(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	call := func(key string, in M, code int) M {
		w := a.request("POST", "simulations", key, bytes.NewReader(library.JSON(in)))
		if w.Code != code {
			t.Fatalf("%s status %d expected %d", key, w.Code, code)
		}
		var v M
		if json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("unreadable response")
		}
		return v
	}
	start := M{"scenario": M{"sources": []string{"openalex"}, "academic": "doi"}}
	start["confirm"] = call("first-preview", start, 200)["digest"]
	run := call("first-confirm", start, 201)["run"].(string)
	r, e := s.Store.Run(run)
	if e != nil || len(r.Hits) != 1 {
		t.Fatal("seed result", e)
	}
	selected := r.Hits[0]
	in := M{"scenario": M{"base": run, "from_edition": selected.Edition, "sources": []string{"pmc"}, "copy": true}}
	result := call("file-review", in, 200)
	if v, ok := result["file_review"].(M); !ok || v["source_title"] != selected.Title || v["file_action"] != "transfer" {
		t.Fatal("unbound review")
	}
	if got := call("file-review", in, 200); library.Digest(got) != library.Digest(result) {
		t.Error("changed identical replay")
	}
	var n int
	if e = s.Store.DB.QueryRow("select count(*) from receipt where instr(result,?) or instr(result,?)", selected.Title, selected.Edition).Scan(&n); e != nil || n != 0 {
		t.Error("selected metadata persisted", n, e)
	}
	call("file-review", M{"scenario": M{"sources": []string{"pmc"}, "copy": true}}, 409)
	if e = s.Store.Revoke(selected.Edition); e != nil {
		t.Fatal(e)
	}
	if again := call("file-review", in, 403); again["file_review"] != nil {
		t.Error("stale review")
	}
	in["confirm"] = result["digest"]
	call("after-withdrawal", in, 403)
	u, _ := s.Ledger.Status()
	if u.Used.Files != 0 || u.Used.Attempts != 1 {
		t.Error("unexpected transfer")
	}
}
