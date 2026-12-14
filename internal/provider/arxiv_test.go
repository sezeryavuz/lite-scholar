// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const atomHead = `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:a="http://arxiv.org/schemas/atom" xmlns:o="http://a9.com/-/spec/opensearch/1.1/"><o:totalResults>1</o:totalResults><o:startIndex>0</o:startIndex>`
const atomItem = `<entry><id>http://arxiv.org/abs/2601.00001v2</id><title>Shade at noon</title><published>2026-01-01T00:00:00Z</published><updated>2026-12-05T00:00:00Z</updated><author><name>A. Example</name></author><summary>Outdoor comparisons, synthetic data.</summary><category term="cs.LG"/><a:primary_category term="cs.LG"/><a:doi>10.0000/illustration</a:doi><a:journal_ref>Fictional review 2</a:journal_ref></entry>`

func TestAtomContradictions(t *testing.T) {
	tm := fixtureTemplate(t, "arxiv", "resolve")
	valid := atomHead + atomItem + "</feed>"
	if _, e := Parse(tm, []byte(valid)); e != nil {
		t.Fatal(e)
	}
	cases := []struct{ name, old, replacement string }{
		{"fragmented version", "00001v2", "0000<span>3</span>1v2"},
		{"HTML summary", "<summary>", "<summary type=\"html\">"},
		{"duplicate version", "</id>", `</id><id>http://arxiv.org/abs/2601.00001v2</id>`},
		{"title repeated", "</title>", "</title><title>Different study</title>"},
		{"wrong namespace", "http://www.w3.org/2005/Atom", "urn:other"},
		{"ambiguous attributes", `term="cs.LG"`, `term="cs.LG" term="cs.AI"`},
		{"outside root", "</feed>", "</feed>trailing data"},
		{"empty author", "A. Example", " "},
		{"reversed dates", "2026-12-05", "2025-12-05"},
		{"unknown primary", `primary_category term="cs.LG"`, `primary_category term="cs.AI"`},
		{"duplicate DOI", "</a:doi>", "</a:doi><a:doi>10.0000/other</a:doi>"},
		{"bad DOI", "10.0000/illustration", "not-an-id"},
		{"ambiguous alternate", "</entry>", `<link rel="alternate" href="https://arxiv.org/abs/2601.00001v1"/></entry>`},
	}
	for _, tc := range cases {
		b := strings.Replace(valid, tc.old, tc.replacement, 1)
		if b == valid {
			t.Fatal("invalid test", tc.name)
		}
		if _, e := Parse(tm, []byte(b)); e == nil {
			t.Error("accepted", tc.name)
		}
	}
}

func TestPreprintSearch(t *testing.T) {
	search := Query{Provider: "arxiv", Op: "search", Terms: `(ti:"canopy temperature" OR abs:gölge) AND cat:cs.LG ANDNOT au:Example`}
	x, err := Translate(search)
	if err != nil || x.Parameters.Get("search_query") != `( ti:"canopy temperature" OR abs:gölge ) AND cat:cs.LG ANDNOT au:Example` || x.Parameters.Get("sortBy") != "lastUpdatedDate" || x.Parameters.Get("sortOrder") != "descending" || x.Cadence != 3*time.Second {
		t.Fatal(err, x)
	}
	same := strings.Replace(atomHead, ">1<", ">2<", 1) + atomItem + strings.Replace(atomItem, "http://arxiv.org/abs/", "https://arxiv.org/abs/", 1) + "</feed>"
	if _, err := Parse(x, []byte(same)); err == nil {
		t.Error("scheme aliases of same version")
	}
	if p, err := Parse(x, []byte(`<feed xmlns="http://www.w3.org/2005/Atom"/>`)); err != nil || p.Status != "partial" || p.Warning == "" {
		t.Fatal("a missing count must not look like a definitive zero", err, p)
	}
	for _, bad := range []string{`fi:word`, `cat:cs.LG!`, `au:""`, `a(b)`, `(a OR)`, `OR b`, `a OR OR b`, `"missing end`, `(((((term)))))`, `x&start=99`, `id:2601.00001`} {
		q := search
		q.Terms = bad
		if _, err := Translate(q); err == nil {
			t.Error("unexpected expression", bad)
		}
	}
	for _, id := range []string{"hep-th/9901001v2", "math.GT/0601001", "0704.0001", "1412.9999", "1501.00001v1", "2601.00001v21"} {
		q := Query{Provider: "arxiv", Op: "resolve", ID: id}
		if x, err := Translate(q); err != nil || x.Parameters.Get("id_list") != id || x.Parameters.Has("search_query") {
			t.Error("identity", err, id)
		}
	}
	for _, id := range []string{"hep-th/9106001v2", "math.GT/0704001", "0703.0001", "0704.00001", "1501.0001v1", "2600.00001v21", "2601.00000", "2601.00001v0", "2601.00001,2601.00002", "2601.00001v02"} {
		if _, err := Translate(Query{Provider: "arxiv", Op: "resolve", ID: id}); err == nil {
			t.Error("unexpected id", id)
		}
	}
}

func TestPreprintProjection(t *testing.T) {
	p, _ := Lookup("arxiv")
	for field, prefix := range map[string]string{"title": "ti", "author": "au", "abstract": "abs", "body": "all", "subject": "all"} {
		v := library.VariantShape{Number: 1, Language: "tr", Field: field, Groups: [][]bool{{true, false}, {false}}, Exclude: 1}
		o, _ := optionsFor(p, library.SearchShape{Mode: "ranked", Variants: []library.VariantShape{v}}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
		if len(o.Shapes) != 1 {
			t.Fatal(o.Excluded)
		}
		s := o.Shapes[0]
		expected := strings.ReplaceAll(`( @:"phrase1" OR @:term2 ) AND ( @:term3 )`, "@", prefix)
		if s.Query != expected || !slices.Contains(s.Loss, "omissions stay local") || (prefix == "all") != strings.Contains(strings.Join(s.Loss, " "), "broader provider field") {
			t.Error(field, s)
		}
	}
}

func TestPreprintStudy(t *testing.T) {
	sc := Scenario{Sources: []string{"arxiv"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	start := c.now()
	r, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !r.Complete || len(r.Hits) != 1 || len(r.Observations) != 2 || c.now().Sub(start) < 3*time.Second {
		t.Fatal(err, r.Status, len(r.Hits), len(r.Observations), c.now().Sub(start))
	}
	m, err := st.Edition(r.Hits[0].Edition)
	if err != nil || m.Native != "2601.00001v2" || m.Work != "arxiv:2601.00001" || m.Version != "v2" || m.Basis != "first submission" || m.DOI != "" || !strings.Contains(m.Note, "10.0000/sensor-study") || m.Date != "2026-01-02T00:00:00Z" || m.Abstract == "" || !strings.HasPrefix(m.Link, "https://example.org/") {
		t.Fatal("preprint edition", err, m)
	}
	for _, o := range r.Observations {
		if o.Edition != m.ID || o.Fields["journal_doi"] != "10.0000/sensor-study" || o.Fields["primary_category"] != "cs.LG" || o.Assertions["version"].Path != "feed/entry/id" || o.Assertions["link"].Raw != "https://arxiv.org/abs/2601.00001v2" || o.Assertions["date"].Path != "feed/entry/published" || o.Updated != "2026-12-09T12:00:00Z" {
			t.Fatal("lost provenance", o)
		}
	}
	if r.Observations[0].Variant == r.Observations[1].Variant || r.Hits[0].Votes["arxiv"] != 1 {
		t.Fatal("translation votes")
	}
	q.Filters = &library.Filters{Author: "Example", Subject: "stat.AP"}
	if h, e := st.Search(q, 10); e != nil || len(h) != 1 || h[0].Edition != m.ID {
		t.Error("metadata filter", e, h)
	}
	q.Filters = &library.Filters{DateBasis: "publication", Undated: "exclude"}
	if h, e := st.Search(q, 10); e != nil || len(h) != 0 {
		t.Error("submission promoted to publication", e, h)
	}
	q.Filters = &library.Filters{Subject: "cs.AI"}
	if h, e := st.Search(q, 10); e != nil || len(h) != 0 {
		t.Error("absent category", e, h)
	}
	b, e := st.Bundle(library.Export{Run: r.ID, Audience: "local", Revision: st.Revision()})
	if e != nil {
		t.Fatal(e)
	}
	data := library.Canonical(b)
	if _, e = library.VerifyBytes(data, library.Hash(data)); e != nil {
		t.Fatal("offline export", e)
	}
}

func TestPreprintRefresh(t *testing.T) {
	sc := Scenario{Sources: []string{"arxiv"}}
	st, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || len(r.Hits) != 1 || len(r.Sources) != 1 {
		t.Fatal("initial", e, r.Sources)
	}
	sc.Base = r.ID
	sc.Resume = true
	a, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || len(a.Sources) != 1 || !a.Sources[0].Preserved {
		t.Fatal("initial recovery added lookup", e, a.Sources)
	}
	sc.Resume = false
	sc.AttemptLimit = 1
	a, e = sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || len(a.Sources) != 2 || a.Complete || a.Sources[0].Operation != "resolve" || a.Sources[0].Status != "ok" {
		t.Fatal("limited refresh", e, a.Sources)
	}
	sc.Base = a.ID
	sc.Resume = true
	b, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || len(b.Sources) != 2 || !b.Complete || !b.Sources[0].Preserved || b.Sources[0].Attempts != 0 || b.Sources[1].Attempts != 1 || len(b.Observations) != 2 {
		t.Fatal("refresh recovery", e, b.Sources)
	}
	old, rev := b.Observations[0], b.Observations[1]
	if old.Native != "2601.00001v2" || old.Rank != 0 || old.Edition != r.Hits[0].Edition || rev.Native != "2601.00001v3" || rev.Rank != 1 || rev.Edition == old.Edition {
		t.Fatal("revision identity", old.Native, rev.Native)
	}
	if len(b.Hits) != 2 || b.Hits[0].Family != b.Hits[1].Family {
		t.Fatal("study family", b.Hits)
	}
	if prior, e := st.Edition(old.Edition); e != nil || prior.Version != "v2" || prior.Title != "Shade sensor benchmark" {
		t.Error("old edition changed", e)
	}
}
