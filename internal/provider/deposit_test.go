// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func depositPage(id string, rows ...obj) []byte {
	if id == "datacite" {
		return library.JSON(obj{"meta": obj{"page": 1, "total": len(rows), "totalPages": 1}, "data": rows})
	}
	return library.JSON(obj{"hits": obj{"total": len(rows), "hits": rows}})
}

func TestDepositIdentity(t *testing.T) {
	for _, tc := range []struct {
		provider string
		field    string
		value    any
	}{
		{"datacite", "type", "clients"},
		{"datacite", "attributes.state", "draft"},
		{"datacite", "attributes.state", "registered"},
		{"datacite", "attributes.state", nil},
		{"datacite", "attributes.doi", "10.0000/sensor"},
		{"datacite", "attributes.relatedIdentifiers", []obj{{"relationType": "IsVersionOf", "relatedIdentifierType": "doi", "relatedIdentifier": "10.0000/sensor.3"}}},
		{"datacite", "attributes.creators", []obj{{"name": "contact@example.org"}}},
		{"datacite", "attributes.rightsList", []obj{{"rights": "person@example.org"}}},
		{"datacite", "attributes.registered", "2026-12"},
		{"datacite", "attributes.publicationYear", 0},
		{"datacite", "attributes.types", obj{"resourceTypeGeneral": "Unmapped"}},
		{"datacite", "attributes.url", "https://example.org/file?token=unexpected"},
		{"zenodo", "status", "draft"},
		{"zenodo", "status", nil},
		{"zenodo", "is_published", false},
		{"zenodo", "submitted", false},
		{"zenodo", "draft", true},
		{"zenodo", "deleted", true},
		{"zenodo", "doi", "10.0000/other"},
		{"zenodo", "conceptdoi", "10.0000/plot-dataset.3"},
		{"zenodo", "conceptrecid", 322},
		{"zenodo", "pids", obj{"doi": obj{"identifier": "10.0000/other"}}},
		{"zenodo", "access", obj{"record": "restricted", "files": "public"}},
		{"zenodo", "access", obj{"record": "public", "files": "public", "embargo": obj{"active": true}}},
		{"zenodo", "metadata.embargo_date", "2030-01-01"},
		{"zenodo", "metadata.access_right", "restricted"},
		{"zenodo", "metadata.access_right", "closed"},
		{"zenodo", "metadata.access_right", "embargoed"},
		{"zenodo", "metadata.creators", []obj{{"name": "contact@example.org"}}},
		{"zenodo", "metadata.publication_date", "2026-12-32"},
		{"zenodo", "metadata.license", obj{"contact": "person@example.org"}},
	} {
		create := sensorRecord
		if tc.provider == "zenodo" {
			create = plotRecord
		}
		valid, bad := create("2"), create("3")
		ptr := bad
		outer, inner, sub := strings.Cut(tc.field, ".")
		if sub {
			ptr = dict(bad[outer])
			outer = inner
		}
		ptr[outer] = tc.value
		tm := fixtureTemplate(t, tc.provider, "search")
		if p, e := Parse(tm, depositPage(tc.provider, valid, bad)); e == nil || len(p.Items) != 0 {
			t.Errorf("%s.%s admitted an unsafe or inconsistent second row", tc.provider, tc.field)
		}
	}
	for _, provider := range []string{"datacite", "zenodo"} {
		tm := fixtureTemplate(t, provider, "resolve")
		var b []byte
		if provider == "datacite" {
			b = library.JSON(obj{"data": sensorRecord("3")})
		} else {
			b = library.JSON(plotRecord("3"))
		}
		if p, e := Parse(tm, b); e != library.Conflict || len(p.Items) > 0 {
			t.Error(provider, "wrong version matched", e)
		}
	}
	record := plotRecord("2")
	delete(record, "status")
	delete(record, "is_published")
	if _, e := Parse(fixtureTemplate(t, "zenodo", "resolve"), library.JSON(record)); e != library.Denied {
		t.Error("unpublished", e)
	}
}

func TestDepositCredits(t *testing.T) {
	for _, provider := range []string{"datacite", "zenodo"} {
		row := sensorRecord("2")
		attributes := dict(row["attributes"])
		if provider == "zenodo" {
			row = plotRecord("2")
			delete(row, "status")
			row["files"] = []obj{{"links": obj{"download": "https://example.org/hidden-check"}}}
			attributes = dict(row["metadata"])
			attributes["license"] = "CC-BY-4.0"
			delete(row, "doi")
		} else {
			attributes["registered"] = "2026-12-05T13:30:00+03:00"
			rels := attributes["relatedIdentifiers"].([]obj)
			attributes["relatedIdentifiers"] = append(rels, obj{"relationType": "References", "relatedIdentifierType": "URL", "relatedIdentifier": "https://example.org/hidden-check"})
		}
		attributes["creators"] = []obj{{"name": "Lab A", "email": "hidden-check@example.org"}, {"name": "Lab B"}}
		attributes["description"] = "hidden-check"
		tm := fixtureTemplate(t, provider, "search")
		p, e := Parse(tm, depositPage(provider, row))
		if e != nil || len(p.Items) != 1 || p.Status != "ok" || strings.Contains(string(library.JSON(p)), "hidden-check") {
			t.Fatal(provider, "projection", e)
		}
		r := p.Items[0]
		m := library.Edition{Source: provider, Kind: r.Type, Native: r.ID, Version: r.Version, DOI: r.DOI, Title: r.Title, Date: r.Date}
		keepDeposit(&m, r)
		o := observation(tm, m, r, 0, time.Unix(0, 0))
		if m.Lane() != "data" || m.Date == r.Updated || m.Version != "2" || m.Native == "" || m.DOI == "" || !strings.Contains(string(m.CSL), `"literal":"Lab B"`) || !strings.Contains(o.Fields["relationships"], "10.0000/plot-a") || o.Fields["creators"] != "Lab A · Lab B" || o.Fields["license"] == "" || m.Hash != "" || m.Original != "" {
			t.Fatal(provider, "version or credit")
		}
		if provider == "datacite" {
			if o.Fields["publication"] != "2024-05" || o.Fields["registered"] != "2026-12-05T10:30:00Z" || o.Fields["version_of"] != "10.0000/sensor" || o.Fields["omitted_identifiers"] != "1" || o.Assertions["registered"].Path != "/data/attributes/registered" || o.Assertions["registered"].Raw != "2026-12-05T13:30:00+03:00" {
				t.Fatal("registration or roles")
			}
		} else if o.Fields["concept_doi"] != "10.0000/plot-dataset" || o.Fields["parent_record"] != "320" || o.Assertions["doi"].Path != "/hits/hits/metadata/doi" || o.Assertions["state"].Raw != "true" {
			t.Fatal("parent or record")
		}
	}
}

func TestDepositPaging(t *testing.T) {
	q := Query{Provider: "datacite", Op: "search", Terms: "shade", Tag: "dataset", Cursor: "1"}
	tm, e := Translate(q)
	if e != nil || tm.Parameters.Get("resource-type-id") != "dataset" || tm.Parameters.Get("page[cursor]") != "1" || tm.Parameters.Has("page[number]") {
		t.Fatal("cursor request", e)
	}
	next := "opaque+2/=="
	more := q
	more.Page, more.Cursor = 1, next
	target, e := Translate(more)
	if e != nil {
		t.Fatal(e)
	}
	u := target.URL()
	var first obj
	if library.Decode(pageCase(t, q), &first) != nil {
		t.Fatal("fixture")
	}
	reference := func(s string) (Page, error) {
		first["links"] = obj{"next": s}
		return Parse(tm, library.JSON(first))
	}
	a, e := reference(u)
	if e != nil || a.Next != next || a.Status != "ok" || len(a.Items) != 50 || a.Total == nil || *a.Total != 51 {
		t.Fatal("first page", e, a.Next)
	}
	follow, e := Follow(tm, a.Next)
	if e != nil || follow.URL() != u || follow.Query.Tag != q.Tag {
		t.Fatal("query changed", e)
	}
	last, e := Parse(follow, pageCase(t, follow.Query))
	if e != nil || last.Status != "ok" || last.Next != "" || len(last.Items) != 1 {
		t.Fatal(e, last.Status)
	}
	for _, bad := range []string{strings.Replace(u, "https:", "http:", 1), strings.Replace(u, "api.", "alternate.", 1), u + "#fragment", u + "&query=shade", u + "&page%5Bcursor%5D=2", strings.Replace(u, "shade", "other", 1), strings.Replace(u, "/dois", "/other", 1), tm.URL(), strings.Replace(u, "https://", "https://account@", 1)} {
		if p, e := reference(bad); e == nil || p.Next != "" || len(p.Items) != 0 {
			t.Error("accepted altered continuation")
		}
	}
	for id, raw := range map[string]string{"datacite": `{"data":[]}`, "zenodo": `{"hits":{"hits":[]}}`} {
		if p, e := Parse(fixtureTemplate(t, id, "search"), []byte(raw)); e != nil || p.Status != "partial" || p.Warning == "" {
			t.Error(id, "missing count presented as complete")
		}
	}
}

func TestDepositFilters(t *testing.T) {
	for _, id := range []string{"datacite", "zenodo"} {
		create := sensorRecord
		key, day, term := "query", "2024-04-30", "publicationYear:[2024 TO 2024]"
		if id == "zenodo" {
			create = plotRecord
			key, day, term = "q", "2026-12-07", "publication_date:[2026-12-07 TO 2026-12-07]"
		}
		row := create("2")
		q := Query{Provider: id, Op: "search", Tag: "dataset", Terms: "noon OR shade", From: day, To: day, Clock: "publication"}
		tm, e := Translate(q)
		if e != nil || !strings.Contains(tm.Parameters.Get(key), term) || !strings.Contains(tm.Parameters.Get(key), "(noon OR shade)") || tm.File {
			t.Fatal("query", e)
		}
		if _, e := Parse(tm, depositPage(id, row)); e != nil {
			t.Error("publication range", id, e)
		}
		q.Clock = "updated"
		if _, e := Parse(mustTemplate(q), depositPage(id, row)); e == nil && id == "datacite" {
			t.Error("update confused with publication")
		}
		q.From, q.To = "2026-12-06", "2026-12-07"
		tm = mustTemplate(q)
		if _, e := Parse(tm, depositPage(id, row)); e != nil || !strings.Contains(tm.Parameters.Get(key), "updated:[2026-12-06 TO 2026-12-07]") {
			t.Fatal("update", id, e)
		}
		if id == "zenodo" && (tm.Parameters.Get("all_versions") != "true" || tm.Parameters.Get("size") != "25") {
			t.Error("guest window")
		}
		q.Tag = "software"
		if _, e := Parse(mustTemplate(q), depositPage(id, row)); e != library.Conflict {
			t.Fatal("resource mismatch", id, e)
		}
		for _, change := range []func(*Query){
			func(q *Query) { q.Tag = "unexpected" }, func(q *Query) { q.ID = "42" },
			func(q *Query) { q.Clock = "registration" }, func(q *Query) { q.Cursor = "fresh" },
		} {
			x := q
			change(&x)
			if _, e := Translate(x); e == nil {
				t.Fatal("accepted unsupported selector", id)
			}
		}
		exact := fixtureTemplate(t, id, "resolve").Query
		exact.Terms = "combined"
		if _, e := Translate(exact); e == nil {
			t.Error("combined search and lookup", id)
		}
	}
}
