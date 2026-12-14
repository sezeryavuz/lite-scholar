// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const workCopies = `{"id":"https://openalex.org/W100","ids":{"openalex":"https://openalex.org/W100","doi":"https://doi.org/10.0000/primary","pmid":"https://pubmed.ncbi.nlm.nih.gov/31001/","pmcid":"https://pmc.ncbi.nlm.nih.gov/articles/PMC100/"},"display_name":"Shade","authorships":[{"author":{"display_name":"A. Example"},"raw_affiliation_strings":["private-affiliation"]}],"publication_date":"2025-01-01","publication_date_precision":"year","publication_year":2025,"language":"tr","type":"article","has_fulltext":true,"has_content":{"pdf":true,"grobid_xml":false},"is_retracted":false,"abstract_inverted_index":{"private-abstract":[0]},"primary_location":{"id":"doi:10.0000/primary","doi":"https://doi.org/10.0000/primary","version":"publishedVersion","is_oa":false,"landing_page_url":"https://example.org/journal"},"locations_count":2,"locations":[{"id":"doi:10.0000/primary","doi":"https://doi.org/10.0000/primary","version":"publishedVersion","is_oa":false,"landing_page_url":"https://example.org/journal"},{"id":"doi:10.0000/secondary","doi":"https://doi.org/10.0000/secondary","version":"submittedVersion","is_oa":true,"license":"cc-by","pdf_url":"https://example.org/copy?x=private-link"}]}`

func TestOpenWorkMultipleCopies(t *testing.T) {
	for _, id := range []string{"W100", "10.0000/Primary", "10.0000/secondary"} {
		tm := mustTemplate(Query{Provider: "openalex", Op: "resolve", ID: id})
		p, e := Parse(tm, []byte(workCopies))
		if e != nil || p.Status != "ok" || len(p.Items) != 1 {
			t.Fatal("resolve", id, e)
		}
		r := p.Items[0]
		w := r.Work
		if library.DOI(r.DOI) != "10.0000/primary" || r.Date != "2025" || w.Year != "2025" || w.Precision != "year" || w.RawDate != "2025-01-01" || r.License != "" || r.Version != "publishedVersion" || w.Locations[1].Version != "submittedVersion" || w.Locations[1].License != "cc-by" || w.PMID != "31001" || w.PMCID != "PMC100" || w.PDF != "true" || w.TEI != "false" || !w.AbstractIndex || len(w.Authors) != 1 || strings.Contains(string(library.JSON(p)), "private-") {
			t.Error("moved license, identity or text", id)
		}
	}
	tm := mustTemplate(Query{Provider: "openalex", Op: "locate", ID: "10.0000/secondary"})
	for i, replace := range [][2]string{
		{"10.0000/secondary", "10.0000/other"},
		{`"is_retracted":false`, `"is_retracted":"false"`},
		{`"is_oa":true`, `"is_oa":0`},
		{`"is_oa":true`, `"is_oa":true,"is_published":true`},
		{"publishedVersion", "unknownVersion"},
		{"2025-01-01", "2025-08-11"},
		{`"id":"https://openalex.org/W100"`, `"id":"https://openalex.org/W99"`},
		{`"grobid_xml":false`, `"grobid_xml":"true"`},
		{"https://pmc.ncbi.nlm.nih.gov/articles/", "https://example.org/"},
	} {
		if _, e := Parse(tm, []byte(strings.ReplaceAll(workCopies, replace[0], replace[1]))); e == nil {
			t.Error("mixed work", i)
		}
	}
	limited, e := Parse(tm, []byte(strings.Replace(workCopies, `"locations_count":2`, `"locations_count":3`, 1)))
	if e != nil || limited.Status != "partial" || limited.Warning == "" {
		t.Error("hidden location gap", e)
	}
}

const doiFacts = `{"DOI":"10.0000/EXAMPLE","title":["A study","Çalışma"],"type":"journal-article","author":[{"given":"A.","family":"Example","affiliation":[{"name":"private-contact"}]},{"name":"Research Group"}],"published":{"date-parts":[[2025]]},"published-print":{"date-parts":[[2025,2]]},"published-online":{"date-parts":[[2024,12,12]]},"indexed":{"date-time":"2026-12-01T02:20:00+02:00","date-parts":[[2026,12,1]]},"publisher":"Field Press","container-title":["Journal"],"funder":[{"name":"Example foundation"}],"abstract":"private-abstract","reference-count":3,"reference":[{"DOI":"10.0000/earlier"},{"unstructured":"private-reference"}],"license":[{"URL":"https://example.org/license","start":{"date-parts":[[2024,12]]},"content-version":"vor"}],"link":[{"URL":"https://example.org/text","content-type":"text/plain","content-version":"vor","intended-application":"text-mining"},{"URL":"https://example.org/download?x=private-target"}]}`

func TestCrossrefFactsAndIndexRange(t *testing.T) {
	q := Query{Provider: "crossref", Op: "search", Terms: "shade", Tag: "title", Clock: "index", From: "2026-12-01", To: "2026-12-01"}
	tm := mustTemplate(q)
	if tm.Parameters.Get("query.title") != "shade" || tm.Parameters.Has("query.bibliographic") || tm.Parameters.Get("filter") != "from-index-date:2026-12-01,until-index-date:2026-12-01" {
		t.Fatal("title and index scope")
	}
	raw := fmt.Sprintf(`{"status":"ok","message-type":"work-list","message":{"total-results":1,"items":[%s]}}`, doiFacts)
	p, e := Parse(tm, []byte(raw))
	if e != nil || p.Status != "ok" {
		t.Fatal(e)
	}
	r := p.Items[0]
	d := r.Crossref
	if r.ID != "10.0000/example" || r.DOI != "10.0000/EXAMPLE" || r.Date != "2025" || r.Updated != "2026-12-01T00:20:00Z" || d.Print != "2025-02" || d.Online != "2024-12-12" || d.MissingReferences != 2 || len(r.References) != 1 || len(d.Licenses) != 1 || d.Licenses[0].Start != "2024-12" || d.Links[0].Purpose != "text-mining" || d.OmittedLinks != 1 || !slices.Equal(d.Authors, []string{"A. Example", "Research Group"}) || d.Funders[0] != "Example foundation" || strings.Contains(string(library.JSON(r)), "private-") {
		t.Error("incorrect deposit facts")
	}
	for i, pair := range [][2]string{
		{`"total-results":1`, `"total-results":"1"`},
		{`"work-list"`, `"work"`},
		{`[2025,2]`, `[2025,2,29]`},
		{`[2026,12,1]`, `[2025,12,1]`},
		{"2026-12-01T", "2026-12-02T"},
		{`"reference-count":3`, `"reference-count":1`},
		{`"author":[`, `"author":[{"family":"omit@example.org"},`},
	} {
		if _, e := Parse(tm, []byte(strings.Replace(raw, pair[0], pair[1], 1))); e == nil {
			t.Error("malformed deposit", i)
		}
	}
	q.Clock = ""
	if _, e := Parse(mustTemplate(q), []byte(raw)); e == nil {
		t.Error("index date used for publication")
	}
}

func TestCrossrefNoticeDirections(t *testing.T) {
	st, _, c, _ := simulator(t, []string{"crossref"})
	state := simulationState{store: st, now: c.now, lists: map[string][]library.Hit{}}
	var rows []library.Input
	for _, id := range []string{"a", "b", "c"} {
		rows = append(rows, library.Input{Meta: library.Edition{Source: "crossref", Native: "10.0000/" + id, DOI: "10.0000/" + id, Title: "Article " + id, Rights: library.ExampleRights()}})
	}
	saved, e := st.Import(rows)
	if e != nil {
		t.Fatal(e)
	}
	tm := mustTemplate(Query{Provider: "crossref", Op: "notices", ID: "10.0000/c"})
	raw := `{"status":"ok","message":{"DOI":"10.0000/c","title":["Correction and retraction notice"],"update-to":[{"DOI":"10.0000/a","type":"correction","updated":{"date-parts":[[2026,12,8]]},"source":"publisher"},{"DOI":"10.0000/b","type":"retraction","updated":{"date-parts":[[2026,12,9]]},"source":"retraction-watch"}]}}`
	p, e := Parse(tm, []byte(raw))
	if e != nil || len(p.Items[0].Crossref.Notices) != 2 {
		t.Fatal(e)
	}
	for range 2 {
		if e = state.keep(tm, Response{Page: p}); e != nil {
			t.Fatal(e)
		}
	}
	for i, want := range []string{"corrected", "retracted", "unchecked"} {
		m, e := st.Edition(saved[i].ID)
		if e != nil || m.Status != want {
			t.Error("wrong target", i, want, e)
		}
	}
	if st.Revision() != 2 {
		t.Error("duplicate delivery", st.Revision())
	}
	tm = mustTemplate(Query{Provider: "crossref", Op: "notices", ID: "10.0000/a"})
	p, e = Parse(tm, []byte(`{"status":"ok","message":{"DOI":"10.0000/a","updated-by":[{"DOI":"10.0000/c","type":"correction","updated":{"date-parts":[[2026,12,8]]},"source":"publisher"}]}}`))
	if e != nil || state.keep(tm, Response{Page: p}) != nil || st.Revision() != 2 {
		t.Error("repeated inverse statement")
	}
}

func TestAcademicCacheAllowlist(t *testing.T) {
	for _, id := range []string{"openalex", "crossref"} {
		_, c, g, tm, pages := cacheFixture(t)
		raw := `{"status":"ok","message":` + doiFacts + "}"
		tm.Query.ID = "10.0000/example"
		if id == "openalex" {
			tm.Query.Provider = id
			tm.Query.ID = "W100"
			raw = workCopies
		}
		tm = mustTemplate(tm.Query)
		g = grant(tm, g)
		ctx := pages.Attach(t.Context(), g.Actor, g.Library, "test", false)
		plan := planCache(ctx, g, tm, c.t)
		page, e := Parse(tm, []byte(raw))
		if e != nil {
			t.Fatal(e)
		}
		h := http.Header{}
		h.Set("ETag", fmt.Sprintf("\"ls-%064d\"", 2))
		h.Set("Cache-Control", "public, max-age=3600")
		if !plan.save(page, h, c.t) {
			t.Fatal("eligible projection", id)
		}
		hit := planCache(ctx, g, tm, c.t.Add(time.Minute))
		if !hit.valid(c.t.Add(time.Minute)) || library.Digest(page) != library.Digest(hit.view) {
			t.Fatal("projection lost fields", id)
		}
		if id == "openalex" {
			page.Items[0].Work.Locations[0].PDF = "https://example.org/unsafe?x=1"
		} else {
			page.Items[0].Crossref.Links[0].URL = "https://example.org/unsafe?x=1"
		}
		if plan.save(page, h, c.t) {
			t.Error("nested unsafe link cached", id)
		}
		page, _ = Parse(tm, []byte(raw))
		if id == "openalex" {
			page.Items[0].Work.Pulled = "true"
		} else {
			page.Items[0].Crossref.Notices = []DOIUpdate{{Type: "retraction"}}
		}
		if plan.save(page, h, c.t) {
			t.Error("cached notice", id)
		}
	}
}
