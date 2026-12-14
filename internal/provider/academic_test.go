// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestAcademicExactLookup(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "crossref"}, Academic: "doi", Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	preview, e := sc.Preview()
	if e != nil || len(preview) != 2 {
		t.Fatal("preview", e)
	}
	for _, entry := range preview {
		if entry.Query.Op != "resolve" || entry.Query.ID != "10.0000/plot-a" || entry.Query.Terms != "" || entry.File || len(entry.Parameters) != 0 {
			t.Fatal("sent more than the identifier")
		}
	}
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !r.Complete || len(r.Hits) != 2 || len(r.Observations) != 2 {
		t.Fatal("resolve", e, r.Status, len(r.Hits))
	}
	var deposit string
	for _, h := range r.Hits {
		m, err := st.Edition(h.Edition)
		if err != nil || m.Rights.Retrieve || m.Rights.Quote || m.Original != "" || m.Hash != "" || m.Basis != "publication" || h.Votes["openalex"] != 0 || h.Votes["crossref"] != 0 || h.Study != "trial-A" {
			t.Error("rights, date or extra vote", h.Source, err)
		}
		if h.Source == "crossref" {
			deposit = h.Edition
		}
	}
	if deposit == "" {
		t.Fatal("no deposit")
	}
	for _, o := range r.Observations {
		f, a := o.Fields, o.Assertions
		if o.Rank != 0 || o.Reason != "resolve lookup" || o.Basis != "publication" || f["requested_doi"] != "10.0000/plot-a" || a["abstract"].Omission == "" || !strings.Contains(f["authors"], "Canopy Methods Group") {
			t.Error("provenance", o.Provider)
		}
		if o.Provider == "openalex" && (a["pmid"].Raw != "https://pubmed.ncbi.nlm.nih.gov/31001/" || a["pmcid"].Raw != "https://pmc.ncbi.nlm.nih.gov/articles/PMC100/" || f["pmid"] != "31001" || f["pmcid"] != "PMC100" || !strings.Contains(f["locations"], "submittedVersion") || a["title"].Path != "/display_name" || a["work_id"].Raw != "https://openalex.org/W100" || f["cached_pdf"] != "true") {
			t.Error("work attributes")
		}
		if o.Provider == "crossref" && (f["published_print"] != "2026-02" || a["title"].Path != "/message/title/0" || a["registered"].Path != "/message/created/date-time" || f["references_omitted"] != "1" || !strings.Contains(f["content_links"], "text-mining")) {
			t.Error("DOI deposit attributes")
		}
	}
	status, e := st.Edition(deposit)
	if e != nil || status.Status != "no notice found" || status.Checked == "" {
		t.Error("missing negative outcome")
	}
	before := library.Digest(r)
	sc.Base = r.ID
	current, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !current.Complete || len(current.Hits) != 2 {
		t.Fatal(e, current.Status)
	}
	events, e := st.Events(current.ID, st.Revision())
	if e != nil || len(events) != 2 {
		t.Fatal("event log", e, len(events))
	}
	changed := events[1]
	if changed.Edition != deposit || changed.Action != "corrected" || changed.Occurred != "2026-12-10" || changed.Link != "https://doi.org/10.0000/notice" || !strings.Contains(changed.Reporter, "publisher") {
		t.Fatal("missing notice details")
	}
	for _, h := range current.Hits {
		if h.Edition == deposit && h.Status != "corrected" || h.Source == "openalex" && h.Status != "unchecked" {
			t.Error("transferred notice")
		}
	}
	old, e := st.Run(r.ID)
	if e != nil || library.Digest(old) != before {
		t.Fatal("original changed", e)
	}
}
func TestAcademicLocations(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex"}, Academic: "location"}
	st, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !r.Complete || len(r.Hits) != 1 || r.Hits[0].Native != "W100" {
		t.Fatal(e, r.Status)
	}
	obs := r.Observations[0]
	if obs.Fields["doi_match"] != "secondary location" || obs.Fields["requested_doi"] != "10.0000/preprint-a" || obs.Fields["doi"] != "10.0000/plot-a" || obs.Fields["license"] != "" || obs.Rank != 0 || obs.Reason != "locate lookup" {
		t.Error("secondary location identity")
	}
	state, _ := l.Status()
	if state.Used.Files != 0 || state.Used.Attempts != 1 || state.Used.Credits != 0 {
		t.Error("unexpected location charge")
	}
}

func TestAcademicFieldRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref", "openalex"}, Academic: "fields", TwoPages: true, Bilingual: true, PageGap: "crossref"}
	st, l, c, q := simulator(t, sc.Sources)
	for _, item := range []string{"title", "title_abstract"} {
		plan, e := sc.Preview()
		if e != nil || !slices.ContainsFunc(plan, func(v Template) bool { return v.Query.Tag == item && v.Query.Language == "tr" }) {
			t.Fatal(item, e)
		}
	}
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || r.Complete {
		t.Fatal("partial", e, r.Status)
	}
	sc.Base, sc.Resume, sc.PageGap = r.ID, true, ""
	bad := sc
	bad.Academic = ""
	if _, err := bad.ForRecovery(st); err == nil {
		t.Error("changed selector for retry")
	}
	c.t = c.t.Add(121 * time.Second)
	recovery, e := sc.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	plans, _, e := recovery.Pending()
	if e != nil || len(plans) == 0 {
		t.Fatal("no retry", e)
	}
	for _, tm := range plans {
		if tm.Query.Provider != "crossref" || !tm.Parameters.Has("query.title") || tm.Query.Page != 1 {
			t.Error("expanded route", tm.Query.Op, tm.Query.Page)
		}
	}
	restored, e := recovery.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !restored.Complete {
		t.Fatal("restore", e, restored.Status)
	}
	for _, o := range restored.Observations {
		if o.Rank == 0 {
			continue
		}
		if o.Provider == "openalex" && !strings.HasPrefix(o.Assertions["title"].Path, "/results/") || o.Provider == "crossref" && !strings.HasPrefix(o.Assertions["title"].Path, "/message/items/") {
			t.Error("wrong result path")
		}
	}
}

func TestAcademicScope(t *testing.T) {
	for i, sc := range []Scenario{
		{Academic: "unknown", Sources: []string{"openalex"}},
		{Academic: "fields", Sources: []string{"mit"}},
		{Academic: "location", Sources: []string{"crossref", "openalex"}},
		{Academic: "location", Sources: []string{"openalex"}, Scheduled: true},
		{Academic: "notice", Sources: []string{"openalex"}},
		{Academic: "notice", Sources: []string{"crossref"}, Cache: true},
		{Academic: "doi", Sources: []string{"crossref"}, Extended: true},
		{Academic: "doi", Sources: []string{"crossref"}, TwoPages: true, PageGap: "crossref"},
	} {
		if _, e := sc.Preview(); e == nil {
			t.Error("invalid route", i)
		}
	}
	for _, mode := range []string{"fields", "doi"} {
		v := library.Subscription{Allowed: []string{"openalex", "crossref"}}
		sc := scheduleScenario(v, library.Question{Protocol: map[string]string{"academic": mode}})
		if sc.Academic != mode {
			t.Error("silent broadening")
		}
	}
}

func TestAcademicRecoveredTarget(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref", "openalex"}, Offline: []string{"crossref"}}
	st, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || r.Complete {
		t.Fatal("initial", e)
	}
	c.t = c.t.Add(5 * time.Minute)
	sc.Base, sc.Offline = r.ID, nil
	now, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !now.Complete || !slices.ContainsFunc(now.Hits, func(h library.Hit) bool { return h.Source == "crossref" && h.Status == "corrected" }) {
		t.Error("unresolved review despite matching DOI deposit later in the same pass", e, now.Status)
	}
	events, e := st.Events(now.ID, st.Revision())
	if e != nil || len(events) != 1 || events[0].Action != "corrected" {
		t.Error("notice count", e, len(events))
	}
}
func TestAcademicCachedLookup(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref"}, Academic: "doi", Cache: true}
	st, l, c, q := simulator(t, sc.Sources)
	cache := &MetadataCache{}
	cache.Constrain(library.Defaults(true), library.Footprint{Pressure: "normal"}, c.t)
	ctx := cache.Attach(t.Context(), "fixture", st.Library, "test", false)
	r, e := sc.Discover(ctx, st, l, q, c.now, c.advance)
	if e != nil || !r.Complete || len(r.Hits) != 1 {
		t.Fatal("initial", e, r.Status)
	}
	m, e := st.Edition(r.Hits[0].Edition)
	if e != nil || m.Checked == "" {
		t.Fatal("first check", e)
	}
	c.t = c.t.Add(time.Minute)
	now, e := sc.Discover(ctx, st, l, q, c.now, c.advance)
	if e != nil || !now.Complete || len(now.Sources) != 1 || now.Sources[0].Attempts != 0 {
		t.Fatal("cache hit", e, now.Status)
	}
	again, e := st.Edition(r.Hits[0].Edition)
	if e != nil || m.Checked != again.Checked || r.Observations[0].Captured != now.Observations[0].Captured {
		t.Error("cached observation advanced a notice check", e)
	}
}
func TestAcademicFallbackProvenance(t *testing.T) {
	item, e := openalexRecord(Query{Provider: "openalex", Op: "resolve", ID: "W100"}, obj{"id": "W100", "title": "Shade", "ids": obj{"doi": "https://doi.org/10.0000/test"}})
	if e != nil {
		t.Fatal(e)
	}
	o := observation(Template{Query: Query{Provider: "openalex", Op: "resolve", ID: "W100"}}, library.Edition{Title: item.Title}, item, 0, time.Now())
	if o.Assertions["doi"].Path != "/ids/doi" || o.Assertions["title"].Path != "/title" {
		t.Error("lost actual source path", o.Assertions["doi"].Path, o.Assertions["title"].Path)
	}
}
func TestAcademicUnmatchedNotice(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref"}, Academic: "notice"}
	st, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || r.Complete || len(r.Hits) != 1 || r.Hits[0].Native != "10.0000/notice" || r.Hits[0].Status != "unchecked" || st.Revision() != 0 {
		t.Fatal("notice applied to itself", e, r.Status, st.Revision())
	}
	if !slices.ContainsFunc(r.Sources, func(v library.Coverage) bool {
		return v.Operation == "notice review" && v.Status == "partial" && v.Checkpoint == "unchanged" && slices.Equal(v.Selection, []string{"10.0000/plot-a"})
	}) {
		t.Error("unresolved target hidden")
	}
}
