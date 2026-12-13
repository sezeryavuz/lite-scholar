// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func TestOptionsBoundary(t *testing.T) {
	c := setup(t)
	s := c.app
	a := manage(t, s)
	var path string
	review := func(q library.Question) map[string]provider.SourceOption {
		t.Helper()
		q.Original = "canaryoriginal"
		q.Protocol = map[string]string{"setting": "canaryfield"}
		q, e := s.Store.Save(q)
		if e != nil {
			t.Fatal(e)
		}
		path = "owner/route-options/" + q.ID
		before, e := s.Ledger.Status()
		if e != nil {
			t.Fatal(e)
		}
		w := a.request("GET", path, "", nil)
		var result provider.SourceOptions
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Sources) != len(provider.Profiles()) || result.External != 0 || result.Payable != 0 || result.Cache || result.Deadline != 60 || result.Revision != q.Revision {
			t.Fatal(w.Code, "projection")
		}
		for _, value := range []string{"canary", "2020-03", "10.0000/record", "2000-01-01", `"confirm":`, "session_token", "plan_digest"} {
			if strings.Contains(strings.ToLower(w.Body.String()), value) {
				t.Fatal("unexpected value", value)
			}
		}
		after, e := s.Ledger.Status()
		if e != nil || before.Used != after.Used || before.Remaining != after.Remaining || result.Available != min(before.Limits.Attempts, before.Remaining.Daily) || result.Bytes != min(before.Limits.Bytes, before.Remaining.DailyBytes) {
			t.Fatal("cost", e)
		}
		options := map[string]provider.SourceOption{}
		for _, o := range result.Sources {
			if (o.Excluded == "") != (o.Costs != nil && len(o.Shapes) > 0) || o.Excluded != "" && o.Default {
				t.Fatal("eligibility", o.Source)
			}
			options[o.Source] = o
		}
		return options
	}
	q := library.Question{Mode: "ranked", Language: "en", Query: "canaryquery", Turkish: "canarytr", From: "2020-03-04", To: "2020-03-11",
		Filters:  &library.Filters{DateBasis: "publication", Author: "canaryauthor", Subject: "canarysubject", Kinds: []string{"canarykind"}},
		Variants: []library.Variant{{Language: "en", Field: "title", Concepts: [][]string{{"canaryalpha", "canarybeta gamma"}, {"canarydelta"}}, Exclude: []string{"canaryneg"}}, {Language: "tr", Query: `"canaryÖlçüm gölge" CANARY`}}}
	x := review(q)
	if v := x["openalex"]; !v.Default || v.Costs.Starts != 0 || v.Costs.Stop != "included balance" || v.Units != 10 || v.Shapes[0].Query != `(term1 OR "phrase2") AND (term3)` || v.Shapes[1].Language != "tr" || !slices.Contains(v.Shapes[0].Loss, "omissions stay local") || v.Shapes[1].Date == "" {
		t.Fatal("openalex", v)
	}
	if v := x["crossref"]; v.Shapes[0].Query != "term1 phrase2 term3" || v.Costs.Starts == 0 || !slices.Contains(v.Shapes[0].Fields, "filter") {
		t.Fatal("deposits", v)
	}
	if !x["trdizin"].Default || !x["trt"].Default || len(x["hn_search"].Shapes) != 4 || x["hn_search"].Shapes[0].Date != "" || len(x["nasa"].Shapes) != 1 || x["nasa"].Shapes[0].Query != "fixed feed · no terms" {
		t.Fatal("bilingual lanes")
	}
	if w := c.do(path, "", ""); w.Code != 403 {
		t.Fatal("bearer access", w.Code)
	}
	if w := a.request("GET", path+"?terms=canary", "", nil); w.Code != 422 {
		t.Fatal("query input", w.Code)
	}
	if w := a.request("POST", path, "dispatch-1", strings.NewReader("{}")); w.Code != 404 {
		t.Fatal("dispatch", w.Code)
	}
	if w := a.request("GET", "owner/route-options/unknown", "", nil); w.Code != 404 {
		t.Fatal("unknown id", w.Code)
	}
	if w := a.request("GET", "owner/discovery", "", nil); !bytes.Contains(w.Body.Bytes(), []byte(`"idle"`)) {
		t.Fatal("unrequested preview")
	}
	if e := s.Ledger.SetRoute("hn_search", true, 0); e != nil {
		t.Fatal(e)
	}
	q.Filters.DateBasis = "event"
	q.Filters.Focus = "developments"
	x = review(q)
	if x["crossref"].Excluded == "" || x["hn_search"].Default || x["hn_search"].Costs.Starts != 0 || x["hn_search"].Shapes[0].Date == "" {
		t.Fatal("stop, clock and lane")
	}
	q.Filters.Focus = "research"
	q.Filters.DateBasis = "publication"
	q.From = "2020-03"
	x = review(q)
	if x["hn_search"].Excluded == "" || x["crossref"].Shapes[0].Date != "" || slices.Contains(x["crossref"].Shapes[0].Fields, "filter") {
		t.Fatal("partial date expansion")
	}
	q.Mode = "identifier"
	q.Query = "doi:10.0000/CanaryIdentifier"
	x = review(q)
	if x["openaire"].Default || x["openaire"].Operation != "resolve" || len(x["openaire"].Shapes) != 1 || !slices.Contains(x["openaire"].Shapes[0].Fields, "filter") {
		t.Fatal("graph product resolution")
	}
	if !x["crossref"].Default || x["openalex"].Operation != "resolve" || len(x["openalex"].Shapes) != 1 || x["openalex"].Shapes[0].Query != "DOI only" || x["hn_search"].Excluded == "" || x["pmc"].Excluded == "" || x["unpaywall"].Operation != "locate" {
		t.Fatal("DOI resolution")
	}
	for _, input := range []library.Question{{Mode: "literal", Query: "canaryliteral"}, {Mode: "identifier", Query: "canary:33"}, {Mode: "identifier", Query: "10.0000/canary?title"}, {Mode: "any", Query: strings.Repeat("canary", 120)}} {
		for _, o := range review(input) {
			if o.Excluded == "" && o.Operation != "feed" {
				t.Fatal("unexpected term routing", o.Source)
			}
		}
	}
}

func TestOptionsExpiredOrSpent(t *testing.T) {
	c := setup(t)
	l := c.app.Ledger
	v := policy.Default()
	v.Daily = 1
	v.Attempts = 1
	if e := l.Set(v); e != nil {
		t.Fatal(e)
	}
	a := policy.Request{Host: "api.crossref.org", Route: "crossref", Max: v, RouteCap: 1, Interval: time.Second, Bytes: 1024, Manual: true, Free: true, Start: l.Now(), Run: "consumed"}
	token, e := l.Reserve(a)
	if e != nil {
		t.Fatal(e)
	}
	if e = l.Settle(token.ID, policy.Result{Status: "ok"}); e != nil {
		t.Fatal(e)
	}
	q := library.Question{Mode: "ranked", Query: "canary", Language: "en"}
	shape, e := q.SearchShape()
	if e != nil {
		t.Fatal(e)
	}
	for _, year := range []int{2026, 2027} {
		out, e := provider.CompareSources(shape, l, time.Date(year, 12, 18, 0, 0, 0, 0, time.UTC))
		if e != nil || out.Available != 0 {
			t.Fatal(e, out.Available)
		}
		for _, o := range out.Sources {
			if year == 2027 && o.Excluded == "" || o.Costs != nil && o.Costs.Starts != 0 {
				t.Fatal("expired or spent", o.Source)
			}
		}
	}
}
