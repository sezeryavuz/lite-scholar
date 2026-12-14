// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func TestRecoveryPreviewExpiresBeforeAuthorization(t *testing.T) {
	c := setup(t)
	s := c.app
	now := s.Store.Now().Add(time.Second)
	s.Store.Now = func() time.Time { return now }
	s.Ledger.Now = s.Store.Now
	a := manage(t, s)
	sc := provider.Scenario{Sources: []string{"crossref", "trt"}, TwoPages: true, PageGap: "crossref"}
	q, e := s.Store.Save(library.Question{Original: "authored fixture", Language: "en", Query: "shade", Mode: "ranked", Sources: sc.Sources, Protocol: map[string]string{"source_policy": provider.ScopeDigest(sc.Sources, now), "two_pages": "true", "bilingual": "false", "cloud_copy": "false"}})
	if e != nil {
		t.Fatal(e)
	}
	first, e := sc.Discover(t.Context(), s.Store, s.Ledger, q, s.Store.Now, func(_ context.Context, d time.Duration) error { now = now.Add(d); return nil })
	if e != nil || first.Complete {
		t.Fatal(e)
	}
	before, _ := s.Ledger.Status()
	sc.Resume = true
	sc.PageGap = ""
	sc.Base = first.ID
	type answer struct {
		Digest    string
		Preserved int `json:"preserved_pages"`
		Templates []provider.Template
	}
	post := func(key, confirmation string, status int) answer {
		t.Helper()
		w := a.request("POST", "simulations", key, bytes.NewReader(library.JSON(simulation{Scenario: sc, Confirm: confirmation})))
		var out answer
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("reply", w.Code)
		}
		return out
	}
	now = now.Add(time.Second * 121)
	pending := post("review-cursor", "", 200)
	if pending.Preserved != 2 || len(pending.Templates) != 1 || pending.Templates[0].Query.Page != 1 || pending.Templates[0].Query.Cursor != "continued" {
		t.Fatal("wrong frontier", pending.Preserved)
	}
	now = now.Add(time.Second * 180)
	post("narrow-confirm", pending.Digest, 409)
	wider := post("request-restart", "", 200)
	if wider.Preserved != 1 || len(wider.Templates) != 1 || wider.Templates[0].Query.Page != 0 || wider.Digest == pending.Digest {
		t.Fatal("unchanged scope")
	}
	after, e := s.Ledger.Status()
	if e != nil || before.Used != after.Used {
		t.Fatal("preview consumed budget")
	}
	if e := s.Store.Revoke(first.Hits[0].Edition); e != nil {
		t.Fatal(e)
	}
	post("rights-changed", wider.Digest, 403)
	status, _ := s.Ledger.Status()
	if status.Used != before.Used {
		t.Fatal("post-revocation dispatch")
	}
}
