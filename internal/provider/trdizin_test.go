// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestNationalFacets(t *testing.T) {
	q := Query{Provider: "trdizin", Op: "search", Terms: "gölge", Language: "tr", RecordLanguage: "en", Tag: "RETRACTED", From: "2024-12-30", To: "2026-01-02"}
	tm, e := Translate(q)
	if e != nil {
		t.Fatal(e)
	}
	v := tm.Parameters
	if tm.Path != "/api/defaultSearch/publication/" || v.Get("order") != "relevance-DESC" || v.Get("page") != "1" || v.Get("limit") != "50" || v.Get("facet-publicationType") != "RETRACTED" || v.Get("facet-publicationLanguage") != "ENG" || !slices.Equal(v["facet-publication_year"], []string{"2024", "2025", "2026"}) || !strings.Contains(tm.Loss, "boundary") || tm.Cadence != 5*time.Second {
		t.Fatal(tm)
	}
	next, e := Follow(tm, "1")
	if e != nil || next.Parameters.Get("page") != "2" || next.Query.RecordLanguage != "en" || !slices.Equal(next.Parameters["facet-publication_year"], v["facet-publication_year"]) {
		t.Fatal("changed facets")
	}
	base := obj{"title": "Synthetic citation", "id": 61, "year": "2025", "language": "ENG", "publicationType": "RETRACTED", "doi": "10.0000/synthetic", "url": "https://unrelated.invalid/bad", "abstract": "private-abstract", "fullText": "document-only"}
	parse := func(patch obj) (Page, error) {
		row := obj{}
		for k, v := range base {
			row[k] = v
		}
		for k, v := range patch {
			row[k] = v
		}
		return Parse(tm, library.JSON(obj{"page": 1, "total": 1, "items": []obj{row}}))
	}
	p, e := parse(nil)
	if e != nil || p.Status != "ok" || p.Items[0].Status != "retraction" || p.Items[0].Link != "https://search.trdizin.gov.tr/tr/yayin/detay/61" {
		t.Fatal(p, e)
	}
	for _, v := range []string{"private-abstract", "document-only", "unrelated.invalid"} {
		if strings.Contains(string(library.JSON(p)), v) {
			t.Errorf("copied %s", v)
		}
	}
	for _, patch := range []obj{
		{"id": "00"}, {"id": "tr:5"}, {"id": nil}, {"year": "2025-02-02"}, {"year": 2027}, {"year": nil}, {"language": "TUR"}, {"language": "unknown"},
		{"publicationType": "RESEARCH"}, {"publicationType": "UNKNOWN"}, {"publicationType": nil}, {"title": nil}, {"title": " "}, {"otherTitles": []string{""}}, {"doi": "10.0000/"}, {"doi": false},
	} {
		if _, e := parse(patch); e == nil {
			t.Error("accepted incompatible field", patch)
		}
	}
	for _, k := range []string{"span", "tag", "language", "id", "other provider"} {
		bad := q
		switch k {
		case "span":
			bad.From = "2014-01-01"
		case "tag":
			bad.Tag = "INJECTED"
		case "language":
			bad.RecordLanguage = "xx"
		case "id":
			bad.ID = "61"
		case "other provider":
			bad.Provider = "crossref"
		}
		if _, e := Translate(bad); e == nil {
			t.Error("unchecked field", k)
		}
	}
	for _, m := range []obj{
		{"items": []obj{}}, {"items": []obj{}, "total": 0}, {"items": []obj{}, "page": 1}, {"items": []obj{}, "page": 2, "total": 0}, {"items": []obj{}, "page": 1, "limit": 100, "total": 0}, {"error": "denied", "items": []obj{}, "page": 1, "total": 0},
	} {
		if x, e := Parse(tm, library.JSON(m)); e == nil && x.Status != "partial" {
			t.Error("false zero", x.Status)
		}
	}
}

func TestNationalDOI(t *testing.T) {
	tm, e := Translate(Query{Provider: "trdizin", Op: "resolve", ID: "DOI:10.0000/KENT"})
	if e != nil || tm.Path != "/api/public/yayin/doi/" || tm.Parameters.Get("doi") != "10.0000/kent" || len(tm.Parameters) != 1 {
		t.Fatal(tm, e)
	}
	one := obj{"id": "62", "doi": "10.0000/kent", "title": "Düzeltme", "language": "TUR", "publicationType": "CORRECTION"}
	p, e := Parse(tm, library.JSON(one))
	if e != nil || len(p.Items) != 1 || p.Items[0].Date != "" || p.Items[0].Type != "notice" || p.Items[0].Status != "" {
		t.Fatal(p, e)
	}
	for _, raw := range []string{"10.0000/other", "not-an-id", ""} {
		one["doi"] = raw
		if _, e = Parse(tm, library.JSON(one)); e == nil {
			t.Fatal("wrong edition")
		}
	}
	if _, e = Follow(tm, "1"); e == nil {
		t.Fatal("followed a single publication")
	}
}

func TestNationalRecover(t *testing.T) {
	sc := Scenario{Sources: []string{"trdizin"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	discover := func() library.Run {
		x, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	a := discover()
	if !a.Complete || len(a.Hits) != 1 || len(a.Observations) != 2 || len(a.Sources) != 2 || a.Hits[0].Votes["trdizin"] != 1 {
		t.Fatal("repeated evidence", len(a.Hits), len(a.Observations), a.Complete)
	}
	for i, o := range a.Observations {
		if o.Precision != "year" || o.Basis != "publication year" || o.Fields["year"] != "2025" || o.Fields["doi"] != "10.0000/kent" || o.Assertions["language"].Raw != "TUR" || o.Fields["language"] != "tr" || o.Variant != []string{"tr", "en"}[i] || o.Edition != a.Hits[0].Edition {
			t.Fatal("language and date", i)
		}
	}
	id := a.Hits[0].Edition
	sc.Base = a.ID
	sc.AttemptLimit = 1
	b := discover()
	if b.Complete || len(b.Sources) != 3 || b.Sources[0].Operation != "resolve" || b.Sources[0].Attempts != 1 || b.Sources[1].Attempts != 0 || st.Revision() != 1 {
		t.Fatal("status check not saved", b.Sources, st.Revision())
	}
	sc.Resume, sc.Base, sc.AttemptLimit = true, b.ID, 0
	bound, e := sc.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	pending, kept, e := bound.Pending()
	if e != nil || kept != 1 || len(pending) != 2 || pending[0].Query.Op != "search" || pending[1].Query.Op != "search" {
		t.Fatal("pending", e, kept)
	}
	d := discover()
	if !d.Complete || !d.Sources[0].Preserved || len(d.Hits) != 2 || st.Revision() != 1 {
		t.Fatal("retry", len(d.Hits), d.Complete)
	}
	h, _ := st.Edition(id)
	if h.Status != "retracted" || h.Date != "2025" || h.Hash != "" || h.Abstract != "" || h.Link != "https://example.org/tr/61" {
		t.Error(h.Status, h.Date)
	}
	seen := false
	for _, o := range d.Observations {
		if o.Native == "62" && o.Kind == "notice" && o.Fields["publication_type"] == "CORRECTION" && o.Fields["status"] == "" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("lost correction")
	}
	if v, e := l.Status(); e != nil || v.Used.Attempts != 5 {
		t.Error("debits", e, v.Used.Attempts)
	}
	x, e := st.Run(a.ID)
	if e != nil || x.Hits[0].Status != a.Hits[0].Status || x.Hits[0].Status == "retracted" {
		t.Fatal("snapshot changed")
	}
}
