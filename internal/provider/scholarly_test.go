// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Invented, non-resolving records. The metadata shape follows the provider
// manuals. No upstream bodies, credentials or dialer are used here.
const journalRow = `{"DOI":"10.0000/sky","type":"journal-article","title":["Exoplanet atmospheres · Ötegezegen atmosferleri"],"issued":{"date-parts":[[2024,3]]},"author":[{"given":"A.","family":"Example"}],"container-title":["Synthetic Sky"],"language":"tr"}`
const catalogRow = `{"id":"https://openalex.org/W123","doi":"https://doi.org/10.0000/SKY","ids":{"openalex":"https://openalex.org/W123","doi":"https://doi.org/10.0000/sky"},"display_name":"Exoplanet atmospheres · Ötegezegen atmosferleri","type":"article","language":"tr","publication_date":"2024-03-01","publication_date_precision":"month","publication_year":2024,"authorships":[{"author":{"display_name":"A. Example"}}],"is_retracted":false}`

func scholarlyReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestScholarlyTitleScreen(t *testing.T) {
	for _, c := range []struct{ terms, lang, title, want string }{
		{"exoplanet atmospheres", "en", "Earth atmospheres", "1/2"},
		{"exoplanet atmospheres", "en", "EXOPLANET atmospheres", "2/2"},
		{"exoplanet atmospheres", "en", "Exoplanetary atmosphere", "0/2"},
		{"ÖTEGEZEGEN İKLİMİ iklimi", "tr", "Ötegezegen iklimi", "2/2"},
		{"IŞIK", "tr", "Yıldız ışık eğrileri", "1/1"},
		{"---", "tr", "Ötegezegen", ""},
	} {
		if got := titleTerms(Query{Terms: c.terms, Language: c.lang}, c.title); got != c.want {
			t.Errorf("title screen %s, want %s", got, c.want)
		}
	}
}

func TestScholarlyTopicRoutes(t *testing.T) {
	for _, id := range []string{"crossref", "arxiv", "openalex"} {
		q := Query{Provider: id, Op: "search", Tag: "topic", Terms: "exoplanet atmospheres", Language: "en"}
		tm, err := Translate(q)
		if err != nil || tm.File || pageSize(q) != 10 || tm.MaxBytes != library.MiB {
			t.Errorf("topic %s", id)
			continue
		}
		v := tm.Parameters
		switch id {
		case "crossref":
			if v.Get("query.bibliographic") != q.Terms || v.Get("filter") != "type:journal-article" || v.Get("rows") != "10" || v.Get("sort") != "score" || v.Get("order") != "desc" || v.Get("cursor") != "*" || !strings.Contains(v.Get("select"), "updated-by") {
				t.Fatal("journal selection")
			}
		case "arxiv":
			if tm.Path != "/api/query" || tm.Host != "export.arxiv.org" || v.Get("search_query") != "all:exoplanet AND all:atmospheres" || v.Get("start") != "0" || v.Get("max_results") != "10" || v.Get("sortBy") != "relevance" || v.Has("id_list") {
				t.Fatal("preprint query")
			}
		case "openalex":
			if tm.Credits != 10 || v.Get("search") != q.Terms || v.Get("per_page") != "10" || !strings.Contains(v.Get("select"), "is_retracted") {
				t.Fatal("work search")
			}
		}
		next := "1"
		if id == "crossref" {
			next = "abc+"
		}
		follow, err := Follow(tm, next)
		if err != nil || pageSize(follow.Query) != 10 || follow.Query.Tag != "topic" || id == "arxiv" && follow.Parameters.Get("start") != "10" {
			t.Fatal("continuation", id)
		}
		q.ID = "10.0000/sky"
		if _, err = Translate(q); err == nil {
			t.Error("ambiguous request", id)
		}
	}
}

func TestScholarlyMixedCoverage(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref,openalex,arxiv")
	const bad = `{"DOI":"10.0000/bad","title":["withheld"],"type":"journal-article","issued":{"date-parts":[[2024]]},"reference-count":0,"reference":[{"DOI":"10.0000/other"}]}`
	first := `{"status":"ok","message-type":"work-list","message":{"total-results":100,"next-cursor":"opaque","items":[` + bad + "," + journalRow + "," + journalRow + `]}}`
	atom := strings.Replace(atomHead, ">1<", ">2<", 1) + strings.Replace(atomItem, "2601.00001v2", "no-version", 1) + strings.Replace(atomItem, "10.0000/illustration", "10.0000/sky", 1) + "</feed>"
	starts := 0
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		starts++
		if strings.Contains(r.URL.String(), "never") || r.Header.Get("Authorization") != "" {
			t.Fatal("private disclosure")
		}
		switch r.Host {
		case "api.crossref.org":
			return scholarlyReply(first), nil
		case "api.openalex.org":
			if r.URL.Query().Get("select") == "" {
				t.Fatal("missing projection")
			}
			return scholarlyReply(catalogRow), nil
		case "export.arxiv.org":
			return scholarlyReply(atom), nil
		}
		t.Fatal("unexpected service")
		return nil, nil
	})
	routes := []Query{{Provider: "crossref", Op: "search", Tag: "topic", Terms: "exoplanet atmospheres", Language: "en"}, {Provider: "openalex", Op: "resolve", Tag: "citation", ID: "10.0000/sky"}, {Provider: "arxiv", Op: "search", Tag: "topic", Terms: "exoplanet atmospheres", Language: "en"}}
	r, err := e.Discover(t.Context(), Plan{Mode: "connected", Question: q.ID, Routes: routes, Pages: 1}, q)
	if err != nil || starts != 3 || r.Complete || len(r.Hits) != 3 || len(r.Observations) != 4 || len(r.Sources) != 3 {
		t.Fatalf("mixed %v starts=%d hits=%d receipts=%d", err, starts, len(r.Hits), len(r.Observations))
	}
	if r.Observations[0].Fields["title_terms"] != "2/2" || r.Observations[2].Rank != 0 || r.Observations[2].Fields["title_terms"] != "" {
		t.Fatal("confused a DOI lookup with topic discovery")
	}
	if r.Observations[0].Rank != 2 || r.Observations[1].Rank != 3 || r.Observations[3].Rank != 2 {
		t.Fatal("source positions shifted")
	}
	for i, field := range []string{"/message/items/0/reference-count", "", "/feed/entry/0/id"} {
		c := r.Sources[i]
		if field != "" && (c.Skipped != 1 || c.Status != "partial" || !strings.Contains(c.Reason, field)) || c.Attempts != 1 || strings.Contains(c.Reason, "withheld") || strings.Contains(c.Request, "exoplanet") {
			t.Fatalf("coverage %d %s", i, c.Reason)
		}
	}
	families := map[string]int{}
	for _, h := range r.Hits {
		m, err := e.Store.Edition(h.Edition)
		if err != nil || m.Rights.Quote || m.Rights.Host || m.Rights.Redistribute || m.Rights.Retrieve || m.Retrieved == "" || m.Link == "" {
			t.Fatal("edition rights")
		}
		if m.Source == "arxiv" {
			if m.Kind != "preprint" || m.Version != "v2" || m.DOI != "" {
				t.Fatal("preprint")
			}
		} else if m.Date != "2024-03" || m.Basis == "index" || m.Language != "tr" || !strings.Contains(m.Title, "Ötegezegen") {
			t.Fatal("date or language")
		}
		if h.Votes["openalex"] != 0 {
			t.Fatal("identifier lookup increased a family's score")
		}
		families[h.Family]++
	}
	x := library.Export{Run: r.ID, Audience: "local", Revision: e.Store.Revision()}
	b, err := e.Store.Bundle(x)
	again, reopen := e.Store.Bundle(x)
	if err != nil || reopen != nil || library.Digest(b) != library.Digest(again) || b.Manifest == "" {
		t.Fatal("non-reproducible scholarly export")
	}
	csl := string(library.JSON(b.Payloads["csl-json"]))
	if !strings.Contains(csl, "Synthetic Sky") || !strings.Contains(csl, "Example") || strings.Contains(csl, "withheld") || strings.Contains(csl, "abstract") {
		t.Fatal("unexpected bibliography")
	}
	if len(families) != 2 || families["doi:10.0000/sky"] != 2 || families["arxiv:2601.00001"] != 1 {
		t.Fatal("study family mismatch")
	}
}

func TestScholarlyTransportAndZero(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref,arxiv")
	e.Connections.wire = round(func(req *http.Request) (*http.Response, error) {
		if req.Host == "export.arxiv.org" {
			return nil, &net.DNSError{Name: "hidden", Err: "withheld"}
		}
		return scholarlyReply(`{"status":"ok","message":{"total-results":0,"items":[]}}`), nil
	})
	plan := Plan{Mode: "connected", Pages: 1, Question: q.ID, Routes: []Query{{Provider: "crossref", Op: "search", Terms: "shade"}, {Provider: "arxiv", Op: "search", Terms: "shade"}}}
	r, err := e.Discover(t.Context(), plan, q)
	if err != nil || r.Complete || len(r.Hits) != 0 || r.Status != "partial" || r.Sources[0].Status != "empty" || r.Sources[1].Attempts != 1 || r.Sources[1].Bytes != library.MiB || !strings.Contains(r.Sources[1].Reason, "DNS") || strings.Contains(r.Sources[1].Reason, "withheld") {
		t.Fatal("transport, zero or debit")
	}
	for _, err := range []error{errors.New("withheld"), context.DeadlineExceeded, library.Denied} {
		if strings.Contains(transportFailure(err).Error(), "withheld") {
			t.Fatal("external message")
		}
	}
}

func TestScholarlyRecordDiagnostics(t *testing.T) {
	tm := mustTemplate(Query{Provider: "openalex", Op: "search", Tag: "topic", Terms: "atmospheres"})
	tm.connected = true
	const prefix = `{"meta":{"count":2,"page":1,"per_page":10},"results":[`
	conflict := strings.Replace(catalogRow, "10.0000/sky", "10.0000/mismatch", 1)
	for _, check := range []struct{ raw, path string }{
		{conflict, "inconsistent · /results/0/ids/doi"},
		{`{"display_name":"private-trace"}`, "missing · /results/0/id"},
		{strings.Replace(catalogRow, "2024-03-01", "2024-03-11", 1), "inconsistent · /results/0/publication_date"},
		{strings.Replace(catalogRow, "2024-03-01", "2024-15-01", 1), "malformed · /results/0/publication_date"},
	} {
		page, err := Parse(tm, []byte(prefix+check.raw+","+catalogRow+"]}"))
		if err != nil || page.Status != "partial" || page.Omitted != 1 || len(page.Items) != 1 || page.Items[0].PagePosition != 2 || !strings.Contains(page.Warning, check.path) || strings.Contains(page.Warning, "private-trace") {
			t.Error(check.path)
		}
	}
	lookup := mustTemplate(Query{Provider: "openalex", Op: "resolve", Tag: "citation", ID: "10.0000/other"})
	lookup.connected = true
	if _, err := Parse(lookup, []byte(catalogRow)); !errors.Is(err, library.Conflict) || !strings.Contains(scholarlyReason(lookup, err), "/identifier") || lookup.Credits != 0 {
		t.Fatal("unrelated DOI")
	}
	if _, err := Parse(tm, []byte(`{"meta":{"count":0,"page":2},"results":[]}`)); err == nil || !strings.Contains(scholarlyReason(tm, err), "/meta/page") {
		t.Fatal("inconsistent pagination")
	}
	if reason := scholarlyReason(tm, library.Denied); !strings.HasPrefix(reason, "policy") {
		t.Fatal("policy refusal")
	}
}

func TestScholarlyRetainIndependentSource(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref,arxiv")
	e.Connections.wire = round(func(req *http.Request) (*http.Response, error) {
		if req.Host == "api.crossref.org" {
			return scholarlyReply(`{"status":"ok","message":{"total-results":2,"items":[{},{"DOI":"private-trace"}]}}`), nil
		}
		if req.Host != "export.arxiv.org" || req.Header.Get("Accept") != "application/atom+xml" {
			t.Fatal("unexpected route")
		}
		return scholarlyReply(atomHead + atomItem + "</feed>"), nil
	})
	p := Plan{Mode: "connected", Pages: 1, Question: q.ID, Routes: []Query{{Provider: "crossref", Op: "search", Tag: "topic", Terms: "sky"}, {Provider: "arxiv", Op: "search", Tag: "topic", Terms: "sky"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || r.Status != "partial" || r.Complete || len(r.Hits) != 1 || r.Hits[0].Source != "arxiv" || len(r.Sources) != 2 {
		t.Fatal("missing successful preprint after rejected deposits", err)
	}
	c := r.Sources[0]
	if c.Status != "invalid" || c.Attempts != 1 || r.Sources[1].Attempts != 1 || c.Total == nil || *c.Total != 2 || c.Skipped != 2 || c.Observed != 2 || c.Reason != "record · missing · /message/items/0/DOI" {
		t.Fatal("invalid deposit accounting", c.Status, c.Skipped, c.Observed, c.Reason)
	}
}
