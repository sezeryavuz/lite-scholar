// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestPMIDInterruption(t *testing.T) {
	sc := Scenario{Sources: []string{"pubmed"}, AttemptLimit: 1}
	s, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || r.Complete || len(r.Hits) != 0 || len(r.Observations) != 0 {
		t.Fatalf("citation without summary: %v %d hits %d observations", e, len(r.Hits), len(r.Observations))
	}
	if len(r.Sources) != 2 || r.Sources[0].Status != "ok" || r.Sources[1].Status == "ok" || r.Sources[1].Attempts != 0 || !slices.Equal(r.Sources[0].Selection, []string{"32001", "32002"}) || !strings.Contains(r.Sources[0].Translated, "[Title/Abstract]") {
		t.Fatal("selection lost", r.Sources)
	}
	sc.Base, sc.Resume = r.ID, true
	bound, e := sc.ForRecovery(s)
	if e != nil {
		t.Fatal(e)
	}
	pending, kept, e := bound.Pending()
	if e != nil || len(pending) != 1 || kept != 1 || pending[0].Parameters.Get("id") != "32001,32002" || pending[0].Query.Op != "resolve" {
		t.Fatal(e, kept, pending)
	}
	a, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || !a.Complete || len(a.Hits) != 2 || len(a.Observations) != 2 || !a.Sources[0].Preserved || a.Sources[0].Attempts != 0 || a.Sources[1].Attempts != 1 || a.Sources[0].Translated != r.Sources[0].Translated {
		t.Fatal("recovery", e, a.Sources)
	}
	if v, e := l.Status(); e != nil || v.Used.Attempts != 2 {
		t.Fatal("extra debit", e)
	}
	for i, o := range a.Observations {
		if o.Rank != i+1 || o.Route != a.Sources[1].Fingerprint || o.Fields["selection_fingerprint"] != a.Sources[0].Fingerprint || o.Native != r.Sources[0].Selection[i] {
			t.Fatal("PMID rank or provenance", i)
		}
	}
	if a.Observations[0].Fields["pmcid"] != "PMC3311" || a.Observations[0].Fields["doi"] != "10.0000/field-health" {
		t.Error("citation identifiers")
	}
	for _, h := range a.Hits {
		m, e := s.Edition(h.Edition)
		if e != nil || m.Abstract != "" || m.Hash != "" || m.Original != "" || !strings.HasPrefix(m.Link, "https://example.org/biomed/") || m.Work != "pmid:"+m.Native {
			t.Fatal("metadata only", e)
		}
		if m.Native == "32001" && m.Date != "2025-11-12" || m.Native == "32002" && (m.Date != "2026-04" || m.Status != "retracted") {
			t.Error("citation date or notice", m.Native, m.Date, m.Status)
		}
	}
	for _, aud := range []string{"local", "share"} {
		b, e := s.Bundle(library.Export{Run: a.ID, Revision: s.Revision(), Audience: aud})
		if e != nil {
			t.Fatal(e)
		}
		data := library.Canonical(b)
		if bytes.Contains(data, []byte("[Title/Abstract]")) != (aud == "local") || bytes.Contains(data, []byte("selected_ids")) != (aud == "local") {
			t.Error("selection disclosure", aud)
		}
		if _, e = library.VerifyBytes(data, library.Hash(data)); e != nil {
			t.Fatal(e)
		}
	}
	sc.Base = a.ID
	again, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || library.Digest(a.Hits) != library.Digest(again.Hits) || !again.Sources[1].Preserved {
		t.Error("changed completed result", e)
	}
}
func TestPMIDExtraUID(t *testing.T) {
	tm := fixtureTemplate(t, "pubmed", "resolve")
	for _, b := range []string{
		`{"result":{"uids":["32001","999"],"32001":{"uid":"32001","title":"One"},"999":{"uid":"999","title":"Unrequested"}}}`,
		`{"result":{"uids":["999"],"32001":{"uid":"32001","title":"Mismatch"}}}`,
		`{"result":{"uids":["32001"],"32001":{"uid":"32001","title":"Conflicting","articleids":[{"idtype":"pubmed","value":"2"}]}}}`,
		`{"result":{"uids":["32001"],"32001":{"uid":"32001","title":"Conflicting","articleids":[{"idtype":"doi","value":"10.0000/two"},{"idtype":"doi","value":"10.0000/three"}]}}}`,
	} {
		if _, e := Parse(tm, []byte(b)); e == nil {
			t.Error("accepted inconsistent batch")
		}
	}
}

func TestPMIDBoundBatch(t *testing.T) {
	sc := Scenario{Sources: []string{"pubmed"}, Bilingual: true}
	tms, err := sc.Preview()
	if err != nil || len(tms) != 4 {
		t.Fatal(err)
	}
	st, l, c, q := simulator(t, sc.Sources)
	start := c.now()
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !r.Complete || len(r.Hits) != 3 || len(r.Observations) != 3 || c.now().Sub(start) < 3*time.Second {
		t.Fatal(e, len(r.Hits), r.Sources)
	}
	o := r.Observations[2]
	if o.Native != "32003" || o.Rank != 1 || o.Variant != "tr" || o.Kind != "notice" || o.Fields["language"] != "tr" || o.Fields["status"] != "" || o.Fields["types"] != "Published Erratum" || o.Assertions["title"].Path != "/result/32003/title" {
		t.Error("Turkish notice", o.Kind, o.Native, o.Rank)
	}
	x := simulationState{}
	selection := r.Sources[0]
	x.selectPMIDs(tms[0], selection)
	if _, denied := x.summaryAllowed(tms[1]); denied.Status != "" {
		t.Fatal(denied)
	}
	for _, change := range []string{"missing", "changed", "reordered", "warning", "stale", "zero"} {
		bad := selection
		switch change {
		case "missing":
			bad.Selection = nil
		case "changed":
			bad.Selection = []string{"123", "124"}
		case "reordered":
			bad.Selection = []string{"32002", "32001"}
		case "warning":
			bad.Status = "partial"
		case "stale":
			bad.Fingerprint = "obsolete"
		case "zero":
			v := 0
			bad.Status = "empty"
			bad.Total = &v
			bad.Observed = 0
			bad.Selection = nil
		}
		x.selectPMIDs(tms[0], bad)
		b, c, g := harness(t)
		x.now = c.now
		sent := 0
		b.Transport = round(func(*http.Request) (*http.Response, error) { sent++; return nil, library.Invalid })
		cov := x.page(t.Context(), sc, b, g, &searchPass{current: tms[1]})
		if sent != 0 || cov.Attempts != 0 || cov.Status != "denied" && !(change == "zero" && cov.Status == "empty") {
			t.Error(change, cov.Status, sent)
		}
	}
}

func TestPMIDLimits(t *testing.T) {
	for _, pair := range [][2]string{{"entry", "edat"}, {"modification", "lr"}, {"publication", "dp"}} {
		tm, e := Translate(Query{Provider: "pubmed", Op: "search", Terms: `"heat stress"[MeSH Terms] OR gölge[tiab]`, Clock: pair[0], From: "2025-01-01", To: "2026-02-03"})
		if e != nil || !strings.HasSuffix(tm.Parameters.Get("term"), "2025/01/01:2026/02/03["+pair[1]+"]") || tm.Parameters.Get("tool") != "LiteScholar" || tm.Parameters.Has("api_key") || tm.Parameters.Has("email") {
			t.Fatal(e, pair)
		}
	}
	base := fixtureTemplate(t, "pubmed", "search")
	page := Page{Status: "ok", Translation: "shade[Title/Abstract]"}
	for i := 0; i < 50; i++ {
		page.Items = append(page.Items, Record{ID: strconv.Itoa(30000000 + i), Type: "identifier"})
	}
	summary, err := PubMedSummary(base, page)
	if err != nil || len(strings.Split(summary.Parameters.Get("id"), ",")) != 50 || !strings.HasSuffix(summary.Path, "/esummary.fcgi") {
		t.Fatal(err)
	}
	page.Items = append(page.Items, Record{ID: "31000", Type: "identifier"})
	if _, e := PubMedSummary(base, page); e == nil {
		t.Error("overlong batch")
	}
	for _, bad := range []string{"", "1,1", "0", "1,2,", "1,,2", "2&tool=other", "0.1", "-1", "abc", "9 8", "1%2C2"} {
		if _, e := Translate(Query{Provider: "pubmed", Op: "resolve", ID: bad}); e == nil {
			t.Error("PMID", bad)
		}
	}
}

func TestPMIDSortedBinding(t *testing.T) {
	q := Query{Provider: "pubmed", Op: "resolve", ID: "32002,32001"}
	tm, e := Translate(q)
	if e != nil {
		t.Fatal(e)
	}
	first := obj{"uid": "32001", "title": "Synthetic One", "articleids": []obj{{"idtype": "pmc", "value": "PMC483.2"}}, "elocationid": "doi: 10.0000/geothermal", "pubdate": "2024 Winter", "lang": []string{"tur", "eng"}, "abstract": "private-abstract", "fulltext": "private-file", "url": "https://example.com/injected"}
	second := obj{"uid": "32002", "title": "Synthetic two", "pubtype": []string{"Retraction of Publication"}, "pubdate": "2021 May-Jun"}
	batch := obj{"uids": []string{"32001", "32002"}, "32001": first, "32002": second}
	parse := func() (Page, error) { return Parse(tm, library.JSON(obj{"result": batch})) }
	p, e := parse()
	if e != nil || len(p.Items) != 2 || p.Items[0].ID != "32002" || p.Items[0].Date != "" || p.Items[0].Type != "notice" || p.Items[0].Status != "" {
		t.Fatal(e, p)
	}
	r := p.Items[1]
	if r.ID != "32001" || r.Language != "tr" || r.Date != "2024" || r.Citation.Publication != "2024 Winter" || r.Citation.PMCID != "PMC483.2" || r.DOI != "10.0000/geothermal" {
		t.Fatal(r.ID, r.Citation)
	}
	m := library.Edition{Native: r.ID, Title: r.Title, Date: r.Date, DOI: r.DOI, Language: r.Language}
	keepCitation(&m, r)
	o := observation(tm, m, r, 0, time.Now())
	if o.Assertions["doi"].Path != "/result/32001/elocationid" || o.Assertions["date"].Raw != "2024 Winter" || o.Assertions["date"].Normal != "2024" || o.Assertions["language"].Raw != "tur" || o.Fields["last_revision"] != "" || o.Basis != "publication" || m.Rights != (library.Rights{}) {
		t.Error("citation provenance or rights")
	}
	for _, v := range []any{r, o, m} {
		b := string(library.JSON(v))
		for _, s := range []string{"private-abstract", "private-file", "injected"} {
			if strings.Contains(b, s) {
				t.Error("unexpected retained field", s)
			}
		}
	}
	for _, u := range []any{nil, "32002", []string{"32001", "32001"}, []string{"32001"}, []string{"32001", "32003"}, []any{32001, "32002"}} {
		batch["uids"] = u
		if _, e := parse(); e == nil {
			t.Error("bad response order", u)
		}
	}
	batch["uids"] = []string{"32002", "32001"}
	for _, bad := range []obj{
		{"error": "unavailable"}, {"uid": 32001}, {"title": " "}, {"title": strings.Repeat("a", 4097)}, {"lang": "eng"},
		{"authors": []obj{{"name": ""}}}, {"history": "unknown"},
		{"history": []obj{{"pubstatus": "pubmed", "date": "2024/13/30"}}},
		{"history": []obj{{"pubstatus": "revised", "date": "2024 Jan 4"}, {"pubstatus": "revised", "date": "2024 Jan 5"}}},
		{"articleids": []obj{{"idtype": "pmc", "value": "pmc1"}}},
		{"articleids": []obj{{"idtype": "pmc", "value": "PMC1.2000000000"}}},
		{"articleids": []obj{{"idtype": "pmc", "value": "PMC1"}, {"idtype": "pmc", "value": "PMC2"}}},
		{"articleids": []obj{{"idtype": "doi", "value": "10.0000/different"}}},
		{"elocationid": "doi: invalid"},
	} {
		x := obj{}
		for k, v := range first {
			x[k] = v
		}
		for k, v := range bad {
			x[k] = v
		}
		batch["32001"] = x
		if _, e := parse(); e == nil {
			t.Error("invalid record accepted", bad)
		}
	}
}

func TestPMIDReviewSplit(t *testing.T) {
	q := Query{Provider: "pubmed", Op: "search", Language: "tr", Terms: "gölge[tiab]", Clock: "modification", From: "2024-02-28", To: "2024-03-01"}
	tm, e := Translate(q)
	if e != nil {
		t.Fatal(e)
	}
	base := obj{"count": "10001", "retstart": "0", "retmax": "1", "idlist": []string{"32001"}, "querytranslation": "gölge[Title/Abstract]"}
	parse := func(changes obj) (Page, error) {
		x := obj{}
		for k, v := range base {
			x[k] = v
		}
		for k, v := range changes {
			x[k] = v
		}
		return Parse(tm, library.JSON(obj{"esearchresult": x}))
	}
	p, e := parse(nil)
	if e != nil || p.Warning != pubmedDepth || p.Status != "partial" {
		t.Fatal(e, p)
	}
	a, e := SplitPubMed(tm, p)
	if e != nil || len(a) != 2 || a[0].Query.From != q.From || a[0].Query.To != "2024-02-29" || a[1].Query.From != "2024-03-01" || a[1].Query.To != q.To {
		t.Fatal(e, a)
	}
	for _, w := range a {
		if w.Query.Language != q.Language || w.Query.Clock != q.Clock || w.Query.Terms != q.Terms || w.Query.Page != 0 || !strings.HasSuffix(w.Parameters.Get("term"), "[lr]") {
			t.Error("widened scope", w)
		}
	}
	for _, change := range []string{"no clock", "no bounds", "same day", "other page", "tampered"} {
		tm2 := tm
		switch change {
		case "no clock":
			tm2.Query.Clock = ""
		case "no bounds":
			tm2.Query.To = ""
		case "same day":
			tm2.Query.From = q.To
		case "other page":
			tm2.Query.Page = 1
		case "tampered":
			tm2.Host = "example.org"
		}
		if change != "tampered" && change != "no bounds" {
			tm2, e = Translate(tm2.Query)
			if e != nil {
				t.Fatal(e)
			}
		}
		if _, e := SplitPubMed(tm2, p); e == nil {
			t.Error(change)
		}
	}
	for _, change := range []obj{
		{"count": "10000"}, {"count": "0"}, {"retstart": "1"}, {"retstart": nil}, {"retmax": "51"}, {"retmax": "0"}, {"warninglist": obj{"phrasesignored": []string{"gölge"}}}, {"errorlist": obj{}}, {"querytranslation": ""}, {"querytranslation": true}, {"querytranslation": "line\nbreak"}, {"querytranslation": strings.Repeat("q", 8193)}, {"idlist": []int{32001}},
	} {
		x, e := parse(change)
		if e == nil {
			if x.Status != "partial" {
				t.Error("inconsistent selection", x.Status)
			}
			if _, e := SplitPubMed(tm, x); e == nil {
				t.Error("unexpected split")
			}
			if _, e := PubMedSummary(tm, x); e == nil {
				t.Error("unexpected batch")
			}
		}
	}
}

// A status-only change must warn holders of the original edition even if
// an older index entry subsequently lacks the adverse publication type.
func TestPMIDStatusChange(t *testing.T) {
	st, _, clock, _ := simulator(t, []string{"pubmed"})
	x := simulationState{store: st, now: clock.now, lists: map[string][]library.Hit{}}
	q, err := Translate(Query{Provider: "pubmed", Op: "resolve", ID: "701"})
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for index, retracted := range []bool{false, true, true, false} {
		types := []string{"Journal Article"}
		if retracted {
			types = append(types, "Retracted Publication")
		}
		r := obj{"uid": "701", "title": "Synthetic independent citation", "pubtype": types}
		p, e := Parse(q, library.JSON(obj{"result": obj{"uids": []string{"701"}, "701": r}}))
		if e != nil {
			t.Fatal(e)
		}
		if e = x.keep(q, Response{Page: p}); e != nil {
			t.Fatal(e)
		}
		event := x.run.Observations[index]
		if index == 0 {
			id = event.Edition
		}
		m, e := st.Edition(id)
		if e != nil || event.Edition != id || m.Work != "pmid:701" {
			t.Errorf("observation %d, distinct edition %t, work %s", index, event.Edition != id, m.Work)
		}
		if index == 0 && m.Status != "unchecked" || index > 0 && (m.Status != "retracted" || st.Revision() != 1) {
			t.Error(index, m.Status, st.Revision())
		}
		if (event.Fields["status"] == "retraction") != retracted {
			t.Error("origin state overwritten", index)
		}
	}
}
