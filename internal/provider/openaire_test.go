// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestGraphProductBoundaries(t *testing.T) {
	q := Query{Provider: "openaire", Op: "search", Terms: "gölge güneş", Tag: "dataset", From: "2024-06-08", To: "2026-02-01"}
	tm, e := Translate(q)
	if e != nil || tm.Parameters.Get("filter") != "type:dataset,from_publication_year:2024,to_publication_year:2026" || tm.Parameters.Get("select") == "" || tm.Parameters.Get("search") != q.Terms || tm.Parameters.Get("page") != "1" || tm.Parameters.Get("cursor") != "" {
		t.Error("missing product filters, projection or page")
	}
	for i, body := range []string{
		`{"id":"safe_1","type":"dataset","mainTitle":"Wrong year","publicationDate":"2023"}`,
		`{"id":"safe_1","type":"publication","mainTitle":"Wrong type","publicationDate":"2024"}`,
		`{"id":"safe_1","type":"dataset","mainTitle":"Unverified copy","publicationDate":"2024","instances":[{"urls":["file:///extra"]}]}`,
		`{"id":"safe_1","type":"dataset","mainTitle":"Private","publicationDate":"2024","private":true}`,
		`{"id":"safe_1","type":"dataset","mainTitle":"Ambiguous DOI","publicationDate":"2024","doi":"10.0000/y","pids":[{"scheme":"doi","value":"10.0000/z"}]}`,
	} {
		raw := `{"header":{"page":1,"pageSize":50,"numFound":1},"results":[` + body + `]}`
		if _, err := Parse(tm, []byte(raw)); err == nil {
			t.Error("accepted outside request", i)
		}
	}
}

func TestGraphProductVersions(t *testing.T) {
	q := Query{Provider: "openaire", Op: "resolve", ID: "https://doi.org/10.0000/OUTDOOR-16"}
	tm, err := Translate(q)
	if err != nil || tm.Parameters.Get("filter") != "ids.doi:10.0000/outdoor-16" || tm.Parameters.Has("search") || tm.Parameters.Has("cursor") || tm.Path != "/graph/v4/research-products" || tm.Cadence != 120*time.Second {
		t.Fatal("identifier filter")
	}
	data := productFixture(tm.Parameters.Get("filter"), false)
	p, e := Parse(tm, []byte(data))
	if e != nil || p.Status != "ok" || len(p.Items) != 1 {
		t.Fatal("one product", e)
	}
	r := p.Items[0]
	if r.ID != "demo_2026::canopy" || r.Date != "2024" || r.Language != "en" || r.Link != "https://doi.org/10.0000/outdoor-16" || r.Product.Collected != "2026-11-04T15:00:00Z" || len(r.Product.Instances) != 2 || r.Product.Instances[1].Date != "2026-02-01" {
		t.Fatal("lost a date, instance or pointer")
	}
	for _, id := range []string{"", "record", "10.0000/a,year:2024", "10.0000/a|dataset", "10.0000/a!b", "10.0000/a%2c", "10.0000/record@invalid", "10.0000/a:b"} {
		alt := q
		alt.ID = id
		if _, e := Translate(alt); e == nil {
			t.Error("combined filter value")
		}
	}
	for _, change := range []func(*Query){
		func(q *Query) { q.Terms = "topic" }, func(q *Query) { q.Tag = "dataset" },
		func(q *Query) { q.Cursor = "*" }, func(q *Query) { q.Language = "tr" },
		func(q *Query) { q.From = "2025-01-01"; q.To = "2025-02-01" },
		func(q *Query) { q.Op = "search"; q.Terms = "shade" },
		func(q *Query) { q.Op = "search"; q.Terms = "shade"; q.ID = ""; q.Tag = "publication|software" },
	} {
		alt := q
		change(&alt)
		if _, e := Translate(alt); e == nil {
			t.Error("undisclosed parameter")
		}
	}
	variant := strings.NewReplacer("collectedFrom", "collectedfrom", "2026-11-04T15:00:00Z", "2026-11-04T17:00:00+02:00").Replace(data)
	page, e := Parse(tm, []byte(variant))
	if e != nil || len(page.Items) != 1 {
		t.Fatal("alternate source spelling", e)
	}
	obs := observation(tm, library.Edition{Title: r.Title}, page.Items[0], 0, time.Unix(0, 0))
	if obs.Assertions["repositories"].Path != "/results/collectedfrom/value" || obs.Assertions["collected"].Raw != "2026-11-04T17:00:00+02:00" || obs.Assertions["collected"].Normal != "2026-11-04T15:00:00Z" {
		t.Error("missing original collection timestamp or path")
	}
	invalid := [][2]string{
		{`"type":"publication"`, `"type":"publication","visibility":"restricted"`},
		{"outdoor-16", "outdoor-17"}, {"10.0000/outdoor-16", "not-a-doi"},
		{`"type":"publication"`, `"type":"directory"`},
		{`"id":"demo_2026::canopy"`, `"id":"file:///entry"`},
		{`"mainTitle":"Outdoor shade measurements"`, `"mainTitle":123`},
		{`"code":"eng"`, `"code":"en"`},
		{`"authors":[`, `"authors":[{},`},
		{`"instances":[`, `"instances":[null,`},
		{`"publicationDate":"2024"`, `"publicationDate":"2024-02-31"`},
		{"2024-10-08", "2024-15-08"}, {"2026-11-04T15:00:00Z", "2026-11-04"},
		{"https://example.org/publication/16", "https://example.org/publication/16?access=none"},
		{`"collectedFrom":`, `"collectedfrom":[{"value":"Other"}],"collectedFrom":`},
		{`"header":`, `"error":"incomplete","header":`},
		{`"numFound":1`, `"numFound":2`},
		{`"pids":[`, `"pids":[{"scheme":"DOI","value":"10.0000/bad"},`},
		{`"pids":[`, `"pids":[null,`},
	}
	for i, pair := range invalid {
		raw := strings.Replace(data, pair[0], pair[1], 1)
		if data == raw {
			t.Fatal("fixture no longer exercised", i)
		}
		if _, e := Parse(tm, []byte(raw)); e == nil {
			t.Error("accepted conflicting product", i)
		}
	}
	missing, e := Parse(tm, []byte(`{"header":{"numFound":0,"page":1,"pageSize":50},"results":[]}`))
	if e != nil || missing.Status != "partial" {
		t.Fatal("empty DOI resolution was conclusive")
	}
	t.Logf("15 invalid request shapes and %d conflicting records", len(invalid))
}

func TestGraphProductCursor(t *testing.T) {
	q := Query{Provider: "openaire", Op: "search", Tag: "dataset", Terms: "shade", Cursor: "*"}
	tm, e := Translate(q)
	if e != nil || tm.Parameters.Has("page") || tm.Parameters.Get("cursor") != "*" || tm.Parameters.Get("filter") != "type:dataset" {
		t.Fatal("initial cursor")
	}
	next := "AoE/D2M+NGU=="
	raw := func(q Query, cursor string) []byte {
		var body obj
		if library.Decode(pageCase(t, q), &body) != nil {
			t.Fatal("fixture")
		}
		h := dict(body["header"])
		delete(h, "page")
		if cursor != "" {
			h["nextCursor"] = cursor
		}
		return library.JSON(body)
	}
	p, e := Parse(tm, raw(q, next))
	if e != nil || len(p.Items) != 50 || p.Next != next || p.Status != "ok" || p.Total == nil || *p.Total != 51 {
		t.Fatal("full page", e)
	}
	second, e := Follow(tm, p.Next)
	if e != nil || second.Parameters.Has("page") || second.Parameters.Get("cursor") != next || second.Query.Page != 1 ||
		second.Parameters.Get("search") != tm.Parameters.Get("search") || second.Parameters.Get("filter") != tm.Parameters.Get("filter") ||
		!strings.Contains(second.URL(), "cursor=AoE%2FD2M%2BNGU%3D%3D") {
		t.Fatal("cursor did not preserve scope")
	}
	for _, end := range []string{next, ""} {
		tail, e := Parse(second, raw(second.Query, end))
		if e != nil || tail.Next != "" || tail.Status != "ok" || len(tail.Items) != 1 {
			t.Error("ambiguous end of page", e)
		}
	}
	for _, gap := range []string{"", "*"} {
		p, e := Parse(tm, raw(q, gap))
		if e != nil || p.Status != "partial" || p.Next != "" {
			t.Error("false exhaustion")
		}
	}
	if p, e := Parse(second, raw(second.Query, "extra")); e != nil || p.Status != "partial" || p.Next != "" {
		t.Error("ignored unexpected cursor")
	}
	for _, cursor := range []string{"https://other.invalid/", "//other.invalid/path", "a&filter=b", "a\nb", strings.Repeat("x", 2049)} {
		if _, e := Parse(tm, raw(q, cursor)); e == nil {
			t.Error("untrusted cursor")
		}
		if _, e := Follow(tm, cursor); e == nil {
			t.Error("new route")
		}
	}
	if _, e := Parse(tm, pageCase(t, q)); e == nil {
		t.Error("mixed paging modes")
	}
	if _, e := Follow(second, next); e == nil {
		t.Error("repeated cursor")
	}
	q.Cursor = next
	if _, e := Translate(q); e == nil {
		t.Error("noninitial token")
	}
	q.Cursor, q.Page = "*", 1
	if _, e := Translate(q); e == nil {
		t.Error("unexpected restart")
	}
	q.Page, q.Cursor = 3, next
	last, e := Translate(q)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := Follow(last, "blocked"); e == nil {
		t.Error("fifth page")
	}
}

func TestGraphProductRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"openaire"}}
	st, l, c, q := simulator(t, sc.Sources)
	step := func() library.Run {
		t.Helper()
		start := c.now()
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil || c.now().Sub(start) > 60*time.Second {
			t.Fatal("discovery deadline", e)
		}
		return r
	}
	initial := step()
	if len(initial.Observations) != 1 || len(initial.Hits) != 1 || !initial.Complete {
		t.Fatal("initial sample", initial.Status)
	}
	if initial.Sources[0].Checkpoint != "sample only" {
		t.Error("year-only result advanced a daily checkpoint")
	}
	o, h := initial.Observations[0], initial.Hits[0]
	m, e := st.Edition(h.Edition)
	if e != nil || m.Rights.Retrieve || m.Rights.Quote || !strings.Contains(m.Rights.Attribution, "OpenAIRE Graph · Example repository · Canopy fixture group") || m.Hash != "" || m.Basis != "product publication" || m.Date != "2024" {
		t.Fatal("product scope", e)
	}
	if o.Assertions["doi"].Path != "/results/pids/0/value" || o.Assertions["title"].Path != "/results/mainTitle" || o.Assertions["language"].Raw != "eng" || o.Assertions["language"].Normal != "en" || o.Precision != "year" || o.Updated != "" || !strings.Contains(o.Fields["instances"], "2026-02-01") {
		t.Fatal("untraceable statement")
	}
	c.t = c.t.Add(3 * time.Minute)
	sc.Base = initial.ID
	partial := step()
	if partial.Complete || len(partial.Sources) != 2 || partial.Sources[0].Operation != "resolve" || partial.Sources[0].Attempts != 1 || partial.Sources[1].Attempts != 0 || len(partial.Observations) != 1 || partial.Observations[0].Rank != 0 {
		t.Fatal("status recheck", partial.Sources)
	}
	sc.Base, sc.Resume = partial.ID, true
	bound, e := sc.ForRecovery(st)
	if e != nil {
		t.Fatal("recovery", e)
	}
	pending, preserved, e := bound.Pending()
	if e != nil || preserved != 1 || len(pending) != 1 || pending[0].Query.Op != "search" {
		t.Fatal("wrong page pending", e)
	}
	c.t = c.t.Add(3 * time.Minute)
	restored := step()
	if !restored.Complete || len(restored.Hits) != 2 || len(restored.Observations) != 3 || !restored.Sources[0].Preserved || restored.Sources[1].Attempts != 1 {
		t.Fatal("recovered coverage", restored.Status, len(restored.Hits), len(restored.Observations), restored.Sources)
	}
	if restored.Observations[0].Edition != h.Edition || restored.Observations[0].Fields["collected"] == o.Fields["collected"] {
		t.Error("collection-only change")
	}
	byLane := map[string]library.Hit{}
	for _, hit := range restored.Hits {
		byLane[hit.Lane] = hit
	}
	if byLane["research"].Edition != h.Edition || byLane["data"].Date != "2025-10" || byLane["data"].Language != "tr" {
		t.Error("late deposit, language or date")
	}
	report, e := st.Findings(restored, st.Revision())
	if e != nil || report.Independent != 0 || report.StudyCount != 0 {
		t.Error("independent confirmations", e)
	}
	if state, e := l.Status(); e != nil || state.Used.Attempts != 3 || state.Used.Files != 0 {
		t.Error("wrong debit", e)
	}
	saved, e := st.Run(initial.ID)
	if e != nil || library.Digest(saved) != library.Digest(initial) {
		t.Error("earlier product changed")
	}
	share, e := st.Bundle(library.Export{Run: restored.ID, Revision: st.Revision(), Audience: "share"})
	if e != nil || !strings.Contains(string(library.JSON(share.Payloads["disclosure"])), "OpenAIRE Graph") {
		t.Error("credit lost", e)
	}
	for _, at := range []string{"2026-12-31", "2027-01-01", "2027-01-02"} {
		now, _ := time.Parse(time.DateOnly, at)
		proposal := Scenario{Sources: sc.Sources, Scheduled: true, due: now, Base: restored.ID}
		plan, e := proposal.Preview()
		if e != nil || len(plan) != 1 || plan[0].File || plan[0].Query.Op != "search" {
			t.Fatal("calendar", e)
		}
		year := now.AddDate(0, 0, -1).Year()
		if plan[0].Parameters.Get("filter") != fmt.Sprintf("from_publication_year:%d,to_publication_year:%d", year-2, year) {
			t.Fatal("overlap at rollover")
		}
	}
}
