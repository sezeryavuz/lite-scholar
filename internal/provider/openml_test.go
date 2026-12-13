// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestDatasetSelectors(t *testing.T) {
	q := Query{Provider: "openml", Op: "search", Terms: "Gölge sensors", Tag: "trees", DataVersion: "3"}
	tm, e := Translate(q)
	if e != nil || tm.URL() != "https://www.openml.org/api/v1/json/data/list/status/active/data_name/G%C3%B6lge%20sensors/tag/trees/data_version/3/limit/50/offset/0" || tm.File {
		t.Fatal("scope", e, tm.Path)
	}
	second, e := Follow(tm, "1")
	if e != nil || !strings.HasSuffix(second.Path, "/tag/trees/data_version/3/limit/50/offset/50") {
		t.Fatal("offset", e)
	}
	q.Terms = ""
	if tm, e := Translate(q); e != nil || strings.Contains(tm.Path, "data_name") || !strings.Contains(tm.Path, "/tag/trees/") {
		t.Error("tag only", e)
	}
	for _, bad := range []Query{
		{Provider: "openml", Op: "search", Terms: "trees/status/deactivated"},
		{Provider: "openml", Op: "search", Terms: "a%2Fb"},
		{Provider: "openml", Op: "search", Terms: "example?foo"},
		{Provider: "openml", Op: "search", Terms: "trees", Tag: ".."},
		{Provider: "openml", Op: "search", Terms: "trees", DataVersion: "-1"},
		{Provider: "openml", Op: "search", DataVersion: "2"},
		{Provider: "openml", Op: "search", Terms: "trees", From: "2026-02-01", To: "2026-02-02"},
		{Provider: "openml", Op: "resolve", ID: "21", Tag: "study"},
		{Provider: "openml", Op: "resolve", ID: "21", Terms: "study"},
		{Provider: "openml", Op: "resolve", ID: "0"},
		{Provider: "openml", Op: "resolve", ID: "21", DataVersion: "1"},
		{Provider: "datacite", Op: "search", Terms: "trees", DataVersion: "2"},
	} {
		if _, e := Translate(bad); e == nil {
			t.Error("unexpected request", bad)
		}
	}
}

func TestDatasetScope(t *testing.T) {
	tm := mustTemplate(Query{Provider: "openml", Op: "search", Terms: "shade", Tag: "trees", DataVersion: "2"})
	create := func() obj {
		return obj{"did": "12", "name": "shade", "tag": []string{"trees"}, "version": "2", "status": "active", "upload_date": "2026-10-15 08:30:00", "licence": "CC-BY-4.0", "paper_url": "https://example.org/paper", "url": "https://example.org/download-canary", "parameters": "unused-canary", "description": "unused-canary"}
	}
	parse := func(row obj) (Page, error) { return Parse(tm, library.JSON(obj{"data": obj{"dataset": []obj{row}}})) }
	p, e := parse(create())
	if e != nil || p.Status != "ok" || len(p.Items) != 1 || p.Items[0].Date != "2026-10-15" || p.Items[0].Dataset.Paper != "https://example.org/paper" || strings.Contains(string(library.JSON(p)), "canary") {
		t.Fatal("projection", e)
	}
	for _, tc := range []struct {
		k string
		v any
	}{
		{"visibility", "private"}, {"private", true}, {"status", "in_preparation"}, {"status", "deactivated"}, {"status", nil},
		{"name", "different"}, {"did", "invalid"}, {"did", 0}, {"id", "45"}, {"version", "3"}, {"version", nil},
		{"tag", []string{"other"}}, {"tag", nil}, {"tag", []string{"trees", "example@example.org"}}, {"creator", "contact@example.org"},
		{"upload_date", "invalid"}, {"upload_date", "2026-02-29"}, {"paper_url", "https://example.org/path?private=value"}, {"license", "other"},
	} {
		r := create()
		r[tc.k] = tc.v
		if p, e := parse(r); e == nil || len(p.Items) != 0 {
			t.Error("unverified row", tc.k)
		}
	}
	resolve := fixtureTemplate(t, "openml", "resolve")
	entry := create()
	delete(entry, "did")
	entry["id"] = "12"
	entry["status"] = "deactivated"
	lookup := func() (Page, error) { return Parse(resolve, library.JSON(obj{"data_set_description": entry})) }
	if _, e := lookup(); e != library.Denied {
		t.Fatal("visibility not established", e)
	}
	entry["visibility"] = "public"
	entry["upload_date"] = "2026-10-16T00:45:00+03:00"
	if v, e := lookup(); e != nil || v.Items[0].Status != "deactivated" || v.Items[0].Date != "2026-10-15T21:45:00Z" {
		t.Fatal("exact status", e)
	}
	entry["id"] = "13"
	if _, e := lookup(); e != library.Conflict {
		t.Error("wrong source identifier", e)
	}
}

func TestDatasetStatus(t *testing.T) {
	sc := Scenario{Sources: []string{"openml"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	step := func() library.Run {
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	before := step()
	if !before.Complete || len(before.Hits) != 1 || len(before.Sources) != 1 || len(before.Observations) != 1 {
		t.Fatal("exact selector", before.Status, len(before.Hits))
	}
	v := before.Hits[0]
	o := before.Observations[0]
	if v.Native != "12" || v.Lane != "data" || v.Date != "2025-10-08" || o.Assertions["upload"].Raw != "2025-10-08 15:04:05" || o.Assertions["dataset_id"].Path != "/data/dataset/did" || o.Fields["license"] != "CC-BY-4.0" || o.Fields["paper_link"] != "https://example.org/article/a" {
		t.Fatal("identity and attribution")
	}
	sc.Base, sc.AttemptLimit = before.ID, 1
	interrupted := step()
	if interrupted.Complete || len(interrupted.Hits) != 1 || interrupted.Hits[0].Edition != v.Edition || len(interrupted.Observations) != 1 || interrupted.Observations[0].Fields["status"] != "deactivated" || interrupted.Observations[0].Rank != 0 || interrupted.Observations[0].Assertions["status"].Path != "/data_set_description/status" || interrupted.Hits[0].Status != "changed" {
		t.Fatal("lost status change", interrupted.Hits, interrupted.Status)
	}
	sc.Base, sc.Resume, sc.AttemptLimit = interrupted.ID, true, 0
	after := step()
	if !after.Complete || len(after.Hits) != 2 || !after.Sources[0].Preserved || after.Sources[1].Attempts != 1 {
		t.Fatal("unexpected retry", after.Status, len(after.Hits))
	}
	for _, h := range after.Hits {
		m, e := st.Edition(h.Edition)
		if e != nil || h.Family != v.Family || m.Basis != "upload" || m.Hash != "" || m.Original != "" || m.Rights.Retrieve || m.Rights.Quote || !strings.Contains(m.Rights.Attribution, "Synthetic canopy team") || strings.Contains(string(m.CSL), "issued") {
			t.Fatal("dataset permission or bibliographic date", e)
		}
	}
	changes := map[string]bool{}
	for _, d := range library.Diff(before, after) {
		changes[d.Kind] = true
	}
	if !changes["changed"] || !changes["new dataset version"] || len(changes) != 2 {
		t.Fatal("version comparison", changes)
	}
	report, e := st.Findings(after, st.Revision())
	if e != nil || report.Independent != 0 || report.StudyCount != 0 || len(report.Families) != 1 || len(report.Dates) != 2 {
		t.Fatal("independent confirmations", e)
	}
	for _, d := range report.Dates {
		if d.Uploaded == "" || d.Publication != "" {
			t.Error("publication implied", d)
		}
	}
	if state, e := l.Status(); e != nil || state.Used.Attempts != 3 || state.Used.Files != 0 {
		t.Error("unexpected request", e)
	}
	saved, e := st.Run(before.ID)
	if e != nil || saved.Hits[0].Status != "unchecked" || saved.Observations[0].Fields["status"] != "active" {
		t.Error("earlier snapshot changed", e)
	}
}
