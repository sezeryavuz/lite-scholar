// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestSessionCacheScopeAndWithdrawal(t *testing.T) {
	c := setup(t)
	s := c.app
	a := manage(t, s)
	sc := M{"sources": []string{"crossref"}, "cache": true}
	post := func(data any, want int) M {
		t.Helper()
		w := a.request("POST", "simulations", library.ID("op"), bytes.NewReader(library.JSON(data)))
		var v M
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("simulation", w.Code)
		}
		return v
	}
	in := M{"scenario": sc}
	preview := post(in, 200)
	sc["cache"] = false
	in["confirm"] = preview["digest"]
	post(in, 409)
	sc["cache"] = true
	result := post(in, 201)
	run, err := s.Store.Run(result["run"].(string))
	if err != nil || len(run.Hits) == 0 || !strings.HasPrefix(run.Sources[0].Cache, "stored") {
		t.Fatal("missing snapshot", err)
	}
	if w := c.do("owner/cache", library.ID("deny"), "{}"); w.Code != 403 {
		t.Fatal("reviewer accessed owner cache", w.Code)
	}
	second := manager{t: t, s: s, cookie: s.cookie(s.issue(Principal{Actor: "other", Role: "owner", Library: s.Store.Library, CSRF: "other", Expiry: time.Now().Add(time.Hour), Auth: s.Store.Now()})), csrf: "other"}
	own := a.call("cache", M{}, 200)
	their := second.call("cache", M{}, 200)
	if own["entries"] != float64(1) || their["entries"] != float64(0) {
		t.Fatal("owner isolation")
	}
	second.call("cache", M{"confirm": own["digest"]}, 409)
	if s.Store.Revoke(run.Hits[0].Edition) != nil {
		t.Fatal("withdrawal")
	}
	if x := a.call("cache", M{}, 200); x["entries"] != float64(0) {
		t.Fatal("withdrew research but left cache")
	}
	a.call("cache", M{"confirm": own["digest"]}, 409)
	old, err := s.Store.Run(run.ID)
	if err != nil || old.Complete || len(old.Hits) >= len(run.Hits) {
		t.Fatal("withdrawal missing from replay")
	}
	if status, e := s.Ledger.Status(); e != nil || status.Used.Attempts != 1 {
		t.Fatal("cache controls affected budget")
	}
}
func TestCachedProbeDenied(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	q := M{"scenario": M{"sources": []string{"hn_official"}, "cache": true}}
	w := a.request("POST", "simulations", library.ID("op"), bytes.NewReader(library.JSON(q)))
	if w.Code != 422 {
		t.Fatal("unsupported metadata source", w.Code)
	}
	if state, e := s.Ledger.Status(); e != nil || state.Used.Attempts != 0 {
		t.Fatal("provider traffic")
	}
}
