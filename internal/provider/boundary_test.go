// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// These envelopes represent real empty collections. Resolves, individual
// files and single-item operations must instead explain a missing target.
func emptyCollection(tm Template) string {
	switch tm.Query.Op {
	case "feed":
		return "<rss><channel/></rss>"
	case "recent", "releases", "since":
		return "[]"
	case "pages":
		if tm.Query.Provider == "oai_demo" {
			return instituteEnvelope(tm.Parameters, `<error code="noRecordsMatch"/>`)
		}
		return `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><error code="noRecordsMatch"/></OAI-PMH>`
	case "incoming", "outgoing":
		if tm.Query.Provider == "opencitations" {
			return "[]"
		}
		if tm.Query.Op == "outgoing" {
			return ""
		}
	case "search", "title", "answers", "newest", "repositories", "issues":
	default:
		return ""
	}
	switch tm.Query.Provider {
	case "openalex":
		return `{"meta":{"count":0},"results":[]}`
	case "crossref", "crossref_polite":
		return `{"status":"ok","message":{"total-results":0,"items":[]}}`
	case "hn_search":
		return `{"hits":[],"page":0,"nbPages":0}`
	case "arxiv":
		return `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:os="http://a9.com/-/spec/opensearch/1.1/"><os:totalResults>0</os:totalResults><os:startIndex>0</os:startIndex></feed>`
	case "pubmed":
		return `{"esearchresult":{"count":"0","idlist":[],"retstart":"0"}}`
	case "github":
		return `{"items":[],"incomplete_results":false,"total_count":0}`
	case "stack":
		return `{"items":[],"has_more":false,"quota_remaining":250}`
	case "trdizin":
		return `{"items":[],"page":1,"total":0}`
	case "datacite":
		return `{"data":[],"meta":{"total":0,"page":1,"totalPages":0}}`
	case "zenodo":
		return `{"hits":{"hits":[],"total":0}}`
	case "europepmc":
		return `{"hitCount":0,"resultList":{"result":[]}}`
	case "openml":
		return `{"data":{"dataset":[]}}`
	case "openaire":
		return `{"header":{"page":1,"pageSize":50,"numFound":0},"results":[]}`
	}
	return ""
}

func TestPerOperationFailureAccounting(t *testing.T) {
	profiles, operations, checks, collections := 0, 0, 0, 0
	for _, p := range Profiles() {
		detail, e := Describe(p.ID, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
		if e != nil {
			t.Fatal(e)
		}
		any := false
		for _, op := range detail.Operations {
			if !op.Fixture || op.State == "local" {
				continue
			}
			any = true
			operations++
			t.Run(p.ID+"/"+op.Name, func(t *testing.T) {
				tm := fixtureTemplate(t, p.ID, op.Name)
				empty := emptyCollection(tm)
				if empty != "" {
					collections++
				} else {
					empty = "{}"
				}
				for _, test := range []struct {
					label string
					code  int
					body  string
					want  string
				}{
					{"absent", 200, empty, "empty"},
					{"no-body", 200, "", "invalid"},
					{"stale", 304, "", "partial"},
					{"moved", 302, "", "denied"},
					{"forbidden", 403, "no", "denied"},
					{"unauthorized", 401, "", "denied"},
					{"throttled", 429, "wait", "throttled"},
					{"transient", 503, "offline", "unavailable"},
					{"timeout", 0, "", "unavailable"},
					{"cancel", 200, "held", "cancelled"},
					{"wire", 200, "large", "invalid"},
					{"malformed", 200, "<html>unknown</html>", "invalid"},
				} {
					checks++
					b, c, g := harness(t)
					if tm.Credits > 0 {
						pre := fixtureTemplate(t, "openalex", "resolve")
						if b.Call(t.Context(), grant(pre, g), pre).Coverage.Status != "ok" {
							t.Fatal("balance unavailable")
						}
						c.t = c.t.Add(time.Second)
					}
					start, _ := b.Ledger.Status()
					ctx, cancel := context.WithCancel(t.Context())
					sent := 0
					b.Transport = round(func(r *http.Request) (*http.Response, error) {
						sent++
						if r.URL.Host != tm.Host || r.URL.Scheme != "https" {
							t.Fatal("changed authority")
						}
						if test.label == "cancel" {
							cancel()
						}
						if test.code == 0 {
							return nil, context.DeadlineExceeded
						}
						h := http.Header{}
						h.Set("Location", "https://example.org/redirect")
						if test.code == 429 {
							h.Set("Retry-After", c.t.Add(90*time.Second).Format(http.TimeFormat))
						}
						length := len(test.body)
						if test.label == "wire" {
							length = tm.MaxBytes + 1
						}
						return &http.Response{StatusCode: test.code, Header: h, ContentLength: int64(length), Body: io.NopCloser(strings.NewReader(test.body))}, nil
					})
					got := b.Call(ctx, grant(tm, g), tm)
					cancel()
					end, e := b.Ledger.Status()
					if e != nil {
						t.Fatal(e)
					}
					n := 1
					if (test.code == 503 || test.code == 0) && !tm.File && tm.Cadence < time.Minute {
						n = min(3, tm.Cap)
					}
					v := got.Coverage
					if n != sent || n != len(got.Receipts) || n != v.Attempts || v.HTTP != test.code || c.t.Sub(g.Start) > time.Minute || v.Checkpoint != "unchanged" || v.Cache != "not cached" {
						t.Errorf("%s expected %d attempts, sent %d, status %s, reason %s", test.label, n, sent, v.Status, v.Reason)
					}
					if test.label == "absent" && empty == "{}" {
						if v.Status == "ok" || v.Status == "empty" {
							t.Error("missing single record called clean", v.Status)
						}
					} else if v.Status != test.want && !(test.want == "unavailable" && v.Status == "partial" && (tm.Cap < 3 || tm.Cadence >= time.Minute)) {
						t.Errorf("%s wanted %s got %s %s", test.label, test.want, v.Status, v.Reason)
					}
					bytes := len(test.body) * n
					if test.label == "wire" || test.label == "timeout" {
						bytes = tm.MaxBytes * n
					}
					calls := end.Used.Attempts - start.Used.Attempts
					debit := end.Used.Bytes - start.Used.Bytes
					if tm.File {
						calls = end.Used.Files - start.Used.Files
						debit = end.Used.FileBytes - start.Used.FileBytes
					}
					if calls != n || debit != bytes || v.Bytes != debit || v.Credits != n*tm.Credits || v.Credits != end.Used.Credits-start.Used.Credits || len(got.Original) != 0 || len(got.Page.Items) != 0 {
						t.Errorf("%s inconsistent settlement, %d calls debit %d shown %d expected %d", test.label, calls, debit, v.Bytes, bytes)
					}
					if test.code == 429 && end.Hosts[tm.Host].Pause != c.t.Add(90*time.Second).UnixMilli() {
						t.Error("wrong cooldown")
					}
					b.Ledger.Close()
				}
			})
		}
		if any {
			profiles++
		}
	}
	if operations == 0 || collections == 0 {
		t.Fatal("empty test set")
	}
	t.Logf("%d profiles, %d operations, %d empty collections, %d classified response cases", profiles, operations, collections, checks)
}

func TestEmptyIsNotMissing(t *testing.T) {
	for _, tc := range []struct{ id, op, body string }{
		{"openalex", "search", `{"meta":{"count":1},"results":[]}`},
		{"openalex", "search", `{"meta":{"count":-1},"results":[]}`},
		{"crossref", "search", `{"status":"ok","message":{"total-results":3,"items":[]}}`},
		{"crossref", "search", `{"status":"ok","message":{"total-results":51,"items":[{"DOI":"10.0000/item","title":["test"]}]}}`},
		{"hn_search", "search", `{"page":0,"nbPages":2,"hits":[]}`},
		{"hn_search", "newest", `{"page":0,"nbPages":-1,"hits":[]}`},
		{"europepmc", "search", `{"nextCursorMark":"another","resultList":{"result":[]}}`},
		{"pubmed", "search", `{"esearchresult":{"count":"3","idlist":[]}}`},
		{"pmc_id", "resolve", `{"status":"ok","records":[]}`},
		{"arxiv", "resolve", `<feed xmlns="http://www.w3.org/2005/Atom"/>`},
		{"doaj", "pages", `<feed/>`},
		{"doaj", "pages", `<OAI-PMH><ListRecords><resumptionToken>later</resumptionToken></ListRecords></OAI-PMH>`},
	} {
		tm := fixtureTemplate(t, tc.id, tc.op)
		p, err := Parse(tm, []byte(tc.body))
		if err == nil && p.Status != "partial" {
			t.Errorf("%s/%s missing page or target reported %q", tc.id, tc.op, p.Status)
		}
	}
}
