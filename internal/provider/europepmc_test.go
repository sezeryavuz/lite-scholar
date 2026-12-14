// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestEuropeRecords(t *testing.T) {
	tm := fixtureTemplate(t, "europepmc", "search")
	base := obj{"source": "MED", "id": "32001", "pmcid": "PMC3311", "doi": "10.0000/field-health", "title": "Noon heat exposure under shade", "firstPublicationDate": "2025-11-12", "firstIndexDate": "2025-11-19", "citedByCount": 0,
		"url": "https://example.com/private-location", "abstractText": "private-abstract", "authorString": "private-author", "fullTextUrlList": "private-document"}
	parse := func(changes obj) (Page, error) {
		x := obj{}
		for k, v := range base {
			x[k] = v
		}
		for k, v := range changes {
			x[k] = v
		}
		return Parse(tm, library.JSON(obj{"hitCount": 1, "resultList": obj{"result": []obj{x}}}))
	}
	p, e := parse(nil)
	if e != nil || len(p.Items) != 1 {
		t.Fatal(e)
	}
	r := p.Items[0]
	if r.ID != "MED:32001" || r.Date != "2025" || r.Life.PMID != "32001" || r.Life.Citations != "0" || r.Life.FirstIndex != "2025-11-19" || r.Updated != "" {
		t.Fatal("wrong clocks", r.Life)
	}
	m := library.Edition{}
	keepLifeIndex(&m, r)
	if m.Work != "pmid:32001" || m.Rights != (library.Rights{}) {
		t.Error("missing fixture relationship or inferred permissions")
	}
	// Altered metadata leaves a suggestion, never a silent merge.
	r.Title += " (other)"
	keepLifeIndex(&m, r)
	if m.Work == "pmid:32001" {
		t.Error("joined conflicting title")
	}
	if strings.Contains(string(library.JSON(p)), "private-") {
		t.Error("unapproved field")
	}
	p, e = parse(obj{"citedByCount": nil, "source": "PPR", "id": "PPR17", "versionNumber": 3, "firstPublicationDate": nil, "pubYear": "2024"})
	if e != nil || p.Items[0].Type != "preprint" || p.Items[0].Life.Citations != "" || p.Items[0].Date != "2024" || p.Items[0].Version != "3" {
		t.Fatal("preprint", e)
	}
	p, e = parse(obj{"source": "PMC", "id": "PMC3311", "pmcid": "PMC3311.1"})
	if e != nil || p.Items[0].Life.PMCID != "PMC3311.1" {
		t.Fatal("version", e)
	}
	for _, bad := range []obj{
		{"source": ""}, {"source": "med"}, {"source": "ABC:other"}, {"source": "MED", "id": "PPR17"}, {"source": "PPR", "id": "17"},
		{"source": "PMC", "id": "PMC2"}, {"id": "00"}, {"id": "../file"}, {"id": nil}, {"pmid": true}, {"pmid": "9988"},
		{"pmcid": "PMCinvalid"}, {"doi": "10.0000/"}, {"pubYear": "2025-06-01"}, {"firstIndexDate": "2021-02-29"},
		{"firstPublicationDate": "2025-11"}, {"versionNumber": 0}, {"citedByCount": -1}, {"citedByCount": 1.5}, {"title": " "},
	} {
		if _, e := parse(bad); e == nil {
			t.Error("bad publication", bad)
		}
	}
}

func TestEuropeClocks(t *testing.T) {
	q := Query{Provider: "europepmc", Op: "search", Terms: "TITLE:shade OR ABSTRACT:gölge", From: "2026-12-01", To: "2026-12-10", Clock: "first_index"}
	index, e := Translate(q)
	if e != nil || index.Parameters.Get("resultType") != "lite" || index.Parameters.Get("query") != "(TITLE:shade OR ABSTRACT:gölge) AND FIRST_IDATE:[2026-12-01 TO 2026-12-10]" {
		t.Fatal(index, e)
	}
	q.Clock = "publication"
	pub, e := Translate(q)
	if e != nil || !strings.Contains(pub.Parameters.Get("query"), "FIRST_PDATE:") {
		t.Fatal(e)
	}
	raw := []byte(`{"hitCount":1,"resultList":{"result":[{"id":"23","source":"MED","title":"Earlier","firstPublicationDate":"2023-12-10","firstIndexDate":"2026-12-01"}]}}`)
	if _, e = Parse(pub, raw); e == nil {
		t.Error("publication range")
	}
	if p, e := Parse(index, raw); e != nil || p.Status != "ok" || p.Items[0].Date != "2023" {
		t.Fatal(e, p)
	}
	for _, v := range []string{
		`{"resultList":{"result":[]}}`,
		`{"hitCount":0,"nextCursorMark":"next","resultList":{"result":[]}}`,
		`{"hitCount":2,"nextCursorMark":"*","resultList":{"result":[]}}`,
		`{"hitCount":1,"resultList":{"result":[{"id":"2","source":"MED","title":"No date"}]}}`,
	} {
		if p, e := Parse(index, []byte(v)); e != nil || p.Status != "partial" || len(p.Items) > 0 {
			t.Error("incorrect completeness", e, p)
		}
	}
	for _, v := range []string{
		`{"hitCount":0,"nextCursorMark":false,"resultList":{"result":[]}}`,
		`{"hitCount":0,"error":"denied","resultList":{"result":[]}}`,
		`{"hitCount":0,"nextCursorMark":"//untrusted","resultList":{"result":[]}}`,
	} {
		if _, e := Parse(index, []byte(v)); e == nil {
			t.Error("invalid envelope")
		}
	}
}

func TestEuropeRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"europepmc"}}
	st, l, c, q := simulator(t, sc.Sources)
	discover := func() library.Run {
		x, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	a := discover()
	if !a.Complete || len(a.Sources) != 1 || len(a.Observations) != 2 || a.Sources[0].Clock != "publication" {
		t.Fatal(a.Sources)
	}
	sc.Base, sc.Resume = a.ID, true
	again := discover()
	if len(again.Sources) != 1 || !again.Sources[0].Preserved {
		t.Fatal("added index route during initial resume")
	}
	sc.Base, sc.Resume, sc.AttemptLimit = a.ID, false, 1
	b := discover()
	if b.Complete || len(b.Sources) != 2 || b.Sources[1].Clock != "first_index" || b.Sources[1].Attempts != 0 {
		t.Fatal("ceiling", b.Sources)
	}
	sc.Base, sc.Resume = b.ID, true
	d := discover()
	if !d.Complete || !d.Sources[0].Preserved || len(d.Observations) != 3 || d.Sources[1].Attempts != 1 {
		t.Fatal("resume", d.Sources)
	}
	if d.Observations[0].Edition != a.Observations[0].Edition || a.Observations[0].Fields["cited_by"] != "0" || d.Observations[0].Fields["cited_by"] != "2" {
		t.Fatal("citation count changed edition")
	}
	for i, run := range []library.Run{a, d, a} {
		f, err := st.Findings(run, st.Revision())
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, row := range f.CitationCounts {
			if row.Edition != a.Observations[0].Edition {
				continue
			}
			found++
			if row.Count != []int{0, 2, 0}[i] || row.Captured != run.Observations[0].Captured || row.Provider != "europepmc" {
				t.Fatal("cross-snapshot citation value", i)
			}
		}
		if found != 1 || f.Independent != 0 || f.PairedUnits != 0 || f.StudyCount != 0 {
			t.Fatal("no citation count or changed study count", found)
		}
	}
	old, _ := st.Edition(a.Observations[1].Edition)
	newer, _ := st.Edition(d.Observations[1].Edition)
	if old.ID == newer.ID || old.Version != "1" || newer.Version != "2" || old.Work != newer.Work {
		t.Fatal("version drift")
	}
	late := d.Observations[2]
	if late.Native != "MED:33001" || late.Precision != "year" || late.Fields["date"] != "2023" || late.Fields["first_publication"] != "2023-11-02" || late.Fields["first_index"] != "2026-12-02" || late.Assertions["first_index"].Path != "/resultList/result/firstIndexDate" {
		t.Error("late deposit")
	}
	report, e := st.Findings(d, st.Revision())
	if e != nil {
		t.Fatal(e)
	}
	seen := false
	for _, row := range report.Dates {
		if row.Edition == late.Edition {
			seen = row.Publication == "2023" && row.Indexed == "2026-12-02" && row.Changed == ""
		}
	}
	if !seen {
		t.Error("wrong timeline")
	}
	high := map[string]string{}
	for _, w := range d.Windows {
		high[w.Basis] = w.Hi
	}
	if high["publication"] != "2025-11-12" || high["first_index"] != "2026-12-02" {
		t.Error("wrong frontier", high)
	}
	for _, audience := range []string{"local", "share"} {
		bundle, e := st.Bundle(library.Export{Run: d.ID, Audience: audience, Revision: st.Revision()})
		if e != nil {
			t.Fatal(e)
		}
		data := library.Canonical(bundle)
		if _, e = library.VerifyBytes(data, library.Hash(data)); e != nil {
			t.Error(e)
		}
		for _, value := range []string{`"first_index":"2026-12-02"`, `"first_publication":"2023-11-02"`} {
			if bytes.Contains(data, []byte(value)) != (audience == "local") {
				t.Error("disclosure", audience)
			}
		}
	}
}
