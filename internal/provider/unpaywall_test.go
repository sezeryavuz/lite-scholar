// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"maps"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestLocationDisclosure(t *testing.T) {
	tm := fixtureTemplate(t, "unpaywall", "locate")
	if len(tm.Parameters) != 0 || tm.File || tm.Path != "/v2/10.0000/plot-a" || strings.ContainsAny(tm.URL(), "?@") {
		t.Fatal("unexpected contact, field or file")
	}
	row := obj{"host_type": "publisher", "version": "publishedVersion", "license": nil, "url_for_pdf": nil,
		"url_for_landing_page": "https://example.org/discard-location", "updated": "deprecated", "unreviewed": "not-retained"}
	other := obj{"host_type": "repository", "version": "submittedVersion", "license": "custom-private", "url_for_pdf": "https://example.org/paper", "is_best": false}
	all := obj{"doi": "10.0000/plot-a", "oa_status": "bronze", "is_oa": true, "oa_locations": []obj{row, other}, "best_oa_location": row,
		"updated": "2025-10-23T12:00:00", "oa_locations_embargoed": []obj{{"secret": "future-file"}}}
	p, e := Parse(tm, library.JSON(all))
	if e != nil || p.Locations == nil || p.Locations.Updated != "2025-10-23T12:00:00" || len(p.Locations.Locations) != 2 {
		t.Fatal(e)
	}
	a, b := p.Locations.Locations[0], p.Locations.Locations[1]
	if !a.Preferred || a.PDF || a.License != "unknown" || b.Preferred || !b.PDF || b.License != "unverified" {
		t.Fatal("incorrect rights inference")
	}
	if bytes.Contains(library.JSON(p), []byte("publishedVersion")) {
		t.Error("generic page serialization retained review")
	}
	for _, key := range []string{"https", "discard-location", "not-retained", "custom-private", "future-file", "deprecated"} {
		if bytes.Contains(library.JSON(p.Locations), []byte(key)) {
			t.Error("unreviewed disclosure")
		}
	}
	closed := obj{"doi": "10.0000/plot-a", "oa_status": "closed", "is_oa": false, "oa_locations": []obj{}, "best_oa_location": nil}
	if v, e := Parse(tm, library.JSON(closed)); e != nil || v.Status != "ok" || len(v.Locations.Locations) != 0 {
		t.Error("valid closed report", e)
	}
	for _, change := range []obj{
		{"doi": "10.0000/other"}, {"is_oa": false}, {"oa_status": "closed"}, {"oa_status": "unknown"}, {"updated": "yesterday"},
		{"error": "limit"}, {"oa_locations": []obj{}}, {"oa_locations": []obj{row, row}}, {"oa_locations": []obj{other}}, {"best_oa_location": nil},
		{"best_oa_location": other}, {"best_oa_location": "missing"}, {"oa_locations": make([]obj, 65)},
	} {
		bad := maps.Clone(all)
		maps.Copy(bad, change)
		if _, e := Parse(tm, library.JSON(bad)); e == nil {
			t.Error("inconsistent lookup")
		}
	}
	for _, change := range []obj{
		{"host_type": "unconfirmed"}, {"version": "vague"}, {"license": true}, {"url_for_landing_page": nil},
		{"url_for_pdf": "https://user@example.org/file"}, {"url_for_pdf": "http://example.org/trap"},
		{"url_for_pdf": "https://127.0.0.1/private"}, {"url_for_pdf": "https://example.org/path?query=x"},
		{"url_for_pdf": "file:///private"}, {"url_for_pdf": false}, {"is_best": false},
	} {
		bad := maps.Clone(all)
		item := maps.Clone(row)
		maps.Copy(item, change)
		bad["oa_locations"] = []obj{item}
		bad["best_oa_location"] = item
		if _, e := Parse(tm, library.JSON(bad)); e == nil {
			t.Error("unsafe location")
		}
	}
	q := tm.Query
	q.Terms = "private"
	if _, e := Translate(q); e == nil {
		t.Error("terms in DOI-only request")
	}
}

func TestLocationNoTransfer(t *testing.T) {
	seen := 0
	sc := (Scenario{Sources: []string{"unpaywall"}}).OnLocations(func(x LocationReview) {
		seen++
		if len(x.Locations) != 2 || !x.Locations[0].PDF || x.Locations[1].PDF {
			t.Error("unavailable review")
		}
	})
	s, l, c, q := simulator(t, sc.Sources)
	discover := func() library.Run {
		r, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		if len(r.Observations) != 0 || len(r.Hits) != 0 || strings.Contains(string(library.JSON(r)), "plot.pdf") {
			t.Fatal("retained location")
		}
		return r
	}
	first := discover()
	if !first.Complete || seen != 1 || first.Sources[0].Validator != "" || !strings.Contains(first.Sources[0].Reason, "discarded") {
		t.Fatal(first.Sources)
	}
	sc.Base, sc.Resume = first.ID, true
	if r := discover(); seen != 1 || !r.Sources[0].Preserved || r.Sources[0].Attempts != 0 {
		t.Error("stale view or duplicate lookup")
	}
	sc.Resume = false
	if e := l.SetRoute("unpaywall", true, 0); e != nil {
		t.Fatal(e)
	}
	if r := discover(); r.Complete || seen != 1 || r.Sources[0].Attempts != 0 {
		t.Error("disabled lookup")
	}
	if e := l.SetRoute("unpaywall", false, 0); e != nil {
		t.Fatal(e)
	}
	if r := discover(); !r.Complete || seen != 2 || r.Sources[0].Attempts != 1 {
		t.Error("fresh review")
	}
	if state, e := l.Status(); e != nil || state.Used.Attempts != 2 || state.Used.Files != 0 {
		t.Fatal("unexpected debit", e)
	}
}
