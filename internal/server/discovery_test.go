// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func TestPreviewScopeAndPolicyChange(t *testing.T) {
	c := setup(t)
	s := c.app
	a := manage(t, s)
	other := manager{t: t, s: s, cookie: s.cookie(s.issue(Principal{Actor: "owner", Role: "owner", Library: s.Store.Library, CSRF: "other", Expiry: time.Now().Add(time.Hour)})), csrf: "other"}
	if w := c.do("owner/discovery", "", ""); w.Code != http.StatusForbidden {
		t.Fatal("unscoped preview", w.Code)
	}
	in := M{"scenario": M{"sources": []string{"openalex", "hn_search"}}}
	preview := a.request("POST", "simulations", "scope-preview", bytes.NewReader(library.JSON(in)))
	var v struct {
		Digest  string
		Windows []policy.Forecast
		Budget  map[string]any
	}
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &v) != nil || len(v.Windows) != 4 || v.Windows[1].Starts != 0 || v.Windows[1].Stop != "included balance" || v.Budget["run_attempts"] != float64(48) {
		t.Fatal("quote", preview.Code, v)
	}
	if bytes.Contains(preview.Body.Bytes(), []byte("Shade trial in plot A")) {
		t.Fatal("local title persisted in receipt")
	}
	if w := other.request("GET", "owner/discovery", "", nil); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("idle")) {
		t.Fatal("cross-session")
	}
	var p struct {
		State, Digest string
		Local         []struct{ Edition, Title string }
	}
	owner := a.request("GET", "owner/discovery", "", nil)
	if owner.Code != 200 || json.Unmarshal(owner.Body.Bytes(), &p) != nil || p.State != "preview" || p.Digest != v.Digest || len(p.Local) == 0 {
		t.Fatal("local results", owner.Code)
	}
	if s.Store.Revoke(p.Local[0].Edition) != nil {
		t.Fatal("withdraw")
	}
	current := a.request("GET", "owner/discovery", "", nil)
	if current.Code != 200 || bytes.Contains(current.Body.Bytes(), []byte(`"edition":"`+p.Local[0].Edition+`"`)) {
		t.Fatal("stale withdrawn edition")
	}
	if s.Ledger.SetOperator(policy.Bound{Routes: map[string]policy.Rule{"hn_search": {SpacingMS: 10000}}}) != nil {
		t.Fatal("operator")
	}
	in["confirm"] = v.Digest
	if w := a.request("POST", "simulations", "rerate-confirm", bytes.NewReader(library.JSON(in))); w.Code != 409 {
		t.Fatal("accepted changed route", w.Code)
	}
	after, e := s.Ledger.Status()
	if e != nil || after.Used.Attempts != 0 {
		t.Fatal("unreviewed attempt", e)
	}
}
