// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func postFixture() provider.Announcement {
	return provider.Announcement{Source: "neurips", Label: "Fictional winter workshop", Language: "en", URL: "https://blog.neurips.cc/2026/11/01/fictional-workshop/", Start: "2026-12-08", End: "2026-12-11", Published: "2026-11-02", Report: "10.0000/Winter-Study", Basis: "Permission for this synthetic pointer", Permit: true, Own: true, Index: true}
}
func TestAnnouncementWorkflow(t *testing.T) {
	c := setup(t)
	app := c.app
	st := app.Store
	now := time.Date(2026, 12, 13, 21, 30, 0, 0, time.UTC)
	st.Now = func() time.Time { return now }
	a := manage(t, app)
	x := postFixture()
	body := func(entry provider.Announcement, proof string) M { return M{"entry": entry, "confirm": proof} }
	request := func(key string, payload M, want int) M {
		t.Helper()
		w := a.request("POST", "announcements", key, bytes.NewReader(library.JSON(payload)))
		var result M
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("announcement %s status %d, want %d", key, w.Code, want)
		}
		if bytes.Contains(w.Body.Bytes(), []byte(x.Label)) || bytes.Contains(w.Body.Bytes(), []byte(x.URL)) {
			t.Fatal("receipt returned input")
		}
		return result
	}
	before, e := app.Ledger.Status()
	if e != nil {
		t.Fatal(e)
	}
	request("module-off", body(x, ""), 403)
	app.Announcements = true
	if w := c.do("announcements", "wrong-role", string(library.JSON(body(x, "")))); w.Code != 403 {
		t.Fatal("role", w.Code)
	}
	request("extra-input", M{"entry": x, "fetch": true}, 422)
	preview := request("local-preview", body(x, ""), 200)
	proof := preview["digest"].(string)
	if len(proof) != 64 {
		t.Fatal("preview")
	}
	var n int
	if e := st.DB.QueryRow("select count(*) from edition where source='neurips'").Scan(&n); e != nil || n != 0 {
		t.Fatal("preview wrote source")
	}
	altered := x
	altered.Label += " edited"
	request("local-preview", body(altered, ""), 409)
	request("wrong-preview", body(altered, proof), 409)
	saved := request("post-confirm", body(x, proof), 201)
	id := saved["edition"].(string)
	if again := request("post-confirm", body(x, proof), 201); again["edition"] != id {
		t.Fatal("duplicate")
	}
	now = now.Add(time.Minute)
	if again := request("same-pointer", body(x, proof), 201); again["edition"] != id {
		t.Fatal("repeated annotation")
	}
	q := library.Question{Original: "Fictional winter workshop", Mode: "ranked", From: "2026-12-09", To: "2026-12-10", Filters: &library.Filters{Focus: "developments", DateBasis: "event", Undated: "exclude", Source: x.Source}}
	q, e = st.Save(q)
	if e != nil {
		t.Fatal(e)
	}
	r, e := st.Local(q.ID, "")
	if e != nil || len(r.Hits) != 1 || r.Hits[0].Edition != id || r.Hits[0].Study != "" || r.Hits[0].MatchedDate != x.Start || r.Hits[0].MatchedUntil != x.End || r.Hits[0].Date != x.Published {
		t.Fatal("event overlap", e)
	}
	f, e := st.Findings(r, st.Revision())
	if e != nil || len(f.Dates) != 1 || f.StudyCount != 0 || f.Independent != 0 || f.Dates[0].Event != x.Start || f.Dates[0].Through != x.End || f.Dates[0].Publication != x.Published || f.Dates[0].Observed != "2026-12-13T21:30:00Z" || f.Attention.Current != 0 {
		t.Fatal("timeline", e)
	}
	if app.shareable(r) {
		t.Error("unpermitted lab disclosure")
	}
	if _, e = st.Passage(id, "", -1, 0); e == nil {
		t.Fatal("fabricated passage")
	}
	if announcement := library.Diff(library.Run{Lineage: r.Lineage}, r); len(announcement) != 1 || announcement[0].Kind != "manual announcement link" {
		t.Error("announced as live discovery")
	}
	check := func(clock, from, to string, want int) {
		t.Helper()
		q.Filters.DateBasis = clock
		q.From = from
		q.To = to
		if hits, e := st.Search(q, 25); e != nil || len(hits) != want {
			t.Errorf("%s %s %s: %d %v", clock, from, to, len(hits), e)
		}
	}
	check("publication", "2026-12-08", "2026-12-11", 0)
	check("publication", "2026-11-02", "2026-11-02", 1)
	check("event", "2026-12-11", "2026-12-11", 1)
	check("event", "2026-12-01", "2026-12-07", 0)
	check("event", "2026-12-12", "2026-12-21", 0)
	check("first_seen", "2026-12-13", "2026-12-13", 1)
	if hits, e := st.Search(library.Question{Query: x.Report, Mode: "identifier"}, 25); e != nil || len(hits) != 0 {
		t.Fatal("report DOI became the post identifier")
	}
	for _, audience := range []string{"local", "share"} {
		out, e := st.Bundle(library.Export{Run: r.ID, Revision: st.Revision(), Audience: audience})
		if e != nil {
			t.Fatal(e)
		}
		raw := library.Canonical(out)
		if _, e := library.VerifyBytes(raw, library.Hash(raw)); e != nil {
			t.Fatal(audience, e)
		}
		for _, field := range []string{x.Label, x.URL, x.Start, x.End, x.Report, x.Basis} {
			if bytes.Contains(raw, []byte(field)) != (audience == "local") {
				t.Fatal("disclosure", audience, field)
			}
		}
	}
	if _, e := st.Record(library.Event{Edition: id, Kind: "notice", Action: "concern", Reporter: "local review", Reviewer: "owner", Occurred: "2026-12-12"}); e != nil {
		t.Fatal(e)
	}
	f, e = st.Findings(r, st.Revision())
	if e != nil || f.Dates[0].Event != x.Start || f.Dates[0].Changed == "" {
		t.Fatal("notice lost event date", e)
	}
	set := func(disabled bool) {
		t.Helper()
		pref := M{"provider": x.Source, "disabled": disabled}
		plan := a.call("source-limits", pref, 200)
		if plan["local"] != true || plan["disabled"] != disabled {
			t.Fatal("preference preview")
		}
		pref["confirm"] = plan["digest"]
		a.call("source-limits", pref, 200)
	}
	a.call("source-limits", M{"provider": x.Source, "rate": 1}, 422)
	set(true)
	request("post-confirm", body(x, proof), 403)
	request("new-block", body(x, ""), 403)
	set(false)
	if err := app.Ledger.SetOperator(policy.Bound{Routes: map[string]policy.Rule{x.Source: {Disabled: true}}}); err != nil {
		t.Fatal(err)
	}
	request("admin-stop", body(x, ""), 403)
	if err := app.Ledger.SetOperator(policy.Bound{}); err != nil {
		t.Fatal(err)
	}
	after, e := app.Ledger.Status()
	if e != nil || library.Digest(before.Remaining) != library.Digest(after.Remaining) {
		t.Error("changed allowance", e)
	}
	if _, e := st.Edition(id); e != nil {
		t.Error("lost retained work")
	}
	if e := st.Revoke(id); e != nil {
		t.Fatal(e)
	}
	request("post-confirm", body(x, proof), 403)
	prev, e := st.Run(r.ID)
	if e != nil || prev.Complete || len(prev.Hits) != 0 || strings.Contains(string(library.JSON(prev)), x.Label) {
		t.Fatal("revoked pointer")
	}
}
func checkManualPostSchemas(t *testing.T, read func(string, string, *httptest.ResponseRecorder) any) {
	t.Helper()
	app := setup(t).app
	app.Announcements = true
	app.Store.Now = func() time.Time { return time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC) }
	a := manage(t, app)
	payload := M{"entry": postFixture()}
	preview := read("saveAnnouncement", "200", a.request("POST", "announcements", "schema-ann-preview", bytes.NewReader(library.JSON(payload)))).(M)
	payload["confirm"] = preview["digest"]
	saved := read("saveAnnouncement", "201", a.request("POST", "announcements", "schema-ann-save", bytes.NewReader(library.JSON(payload)))).(M)
	read("edition", "200", a.request("GET", "editions/"+saved["edition"].(string), "", nil))
}

func TestAnnouncementPolicyCutoff(t *testing.T) {
	c := setup(t)
	app := c.app
	st := app.Store
	now := time.Date(2027, 3, 12, 23, 59, 57, 0, time.UTC)
	st.Now = func() time.Time { return now }
	app.Announcements = true
	a := manage(t, app)
	entry := postFixture()
	entry.Source = "research_blog"
	entry.URL = "https://research.google/blog/fictional-example/"
	entry.Published = ""
	entry.Start = ""
	entry.End = ""
	entry.Until = now.Add(time.Second).Format(time.RFC3339)
	call := func(key, proof string, want int) M {
		t.Helper()
		payload := library.JSON(linkRequest{Entry: entry, Confirm: proof})
		w := a.request("POST", "announcements", key, bytes.NewReader(payload))
		var out M
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
		return out
	}
	first := call("earlier-permission", "", 200)["digest"].(string)
	id := call("saved-permission", first, 201)["edition"].(string)
	next := entry
	next.Label = "A different local label"
	next.Until = ""
	entry = next
	proof := call("changed-annotation", "", 200)["digest"].(string)
	changed := call("track-change", proof, 201)["edition"].(string)
	old, e := st.Edition(id)
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := st.Edition(changed)
	if e != nil || id == changed || fresh.Work != old.Work || fresh.Title != entry.Label || old.Title == fresh.Title {
		t.Fatal("overwriting local history", e)
	}
	now = now.Add(time.Second)
	if e := st.Expire(); e != nil {
		t.Fatal(e)
	}
	if _, e := st.Edition(id); e == nil {
		t.Fatal("expired permission remained readable")
	}
	if _, e := st.Edition(changed); e != nil {
		t.Fatal("lost independent permission", e)
	}
	now = now.Add(2 * time.Second)
	call("changed-annotation", "", 403)
	call("track-change", proof, 403)
	call("confirm-expired", proof, 403)
	call("new-preview", "", 403)
	if _, e := st.Edition(changed); e != nil {
		t.Fatal("disabled intake erased permitted owner notes")
	}
}
