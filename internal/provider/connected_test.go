// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func connectedFixture(t *testing.T, names string) (Execution, library.Question, *fakeTime) {
	t.Helper()
	b, c, _ := harness(t)
	c.t = c.t.Add(5 * 24 * time.Hour)
	dir := t.TempDir()
	os.Chmod(dir, 0700)
	st, err := library.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	st.Now = c.now
	q, err := st.Save(library.Question{Original: "never disclose this", Query: "shade"})
	if err != nil {
		t.Fatal(err)
	}
	// Never construct a dialer in the application fixture.
	d := &Connections{enabled: map[string]bool{}, wire: Fixture{}}
	for _, id := range strings.Split(names, ",") {
		p, ok := Lookup(id)
		if !ok || len(capability(p, c.t).Operations) == 0 {
			t.Fatal("unavailable fixture profile", id)
		}
		d.enabled[id] = true
	}
	return Execution{Connections: d, Ledger: b.Ledger, Store: st, Wait: c.advance, Actor: "reader", Inputs: map[string][]byte{}, Guard: func(save func() error) error {
		if save != nil {
			return save()
		}
		return nil
	}}, q, c
}

func TestConnectionBoundary(t *testing.T) {
	e, q, c := connectedFixture(t, "crossref,openalex,hn_search")
	for _, ip := range []string{"::1", "::ffff:127.0.0.1", "127.0.0.1", "169.254.169.254", "0.0.0.0", "192.0.2.8", "10.0.0.1", "fd00::23", "64:ff9b::1", "2002::1", "100.64.20.5"} {
		if routable(netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		if !routable(netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	for _, v := range []string{"openalex_key", "crossref,crossref", "publisher", "bad", "oai_demo", "pmc_legacy", "github_code"} {
		if _, err := Connect(v, c.t); err == nil {
			t.Fatal(v)
		}
	}
	if e.Connections.Allows("crossref", "search", c.t.AddDate(1, 0, 0)) || e.Connections.Allows("pubmed", "search", c.t) {
		t.Fatal("policy")
	}
	n := 0
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		n++
		if r.URL.Scheme != "https" || strings.Contains(r.URL.String(), "never") || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("disclosure")
		}
		return Fixture{}.RoundTrip(r)
	})
	p := Plan{Question: q.ID, Mode: "connected", Pages: 1, Routes: []Query{{Provider: "openalex", Op: "search", Terms: "shade"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || r.Status != "failed" || n != 0 {
		t.Fatal(err, n, r.Status)
	}
	p.Routes = []Query{{Provider: "openalex", Op: "resolve", ID: "W100"}, p.Routes[0], {Provider: "crossref", Op: "search", Terms: "shade"}, {Provider: "hn_search", Op: "search", Tag: "story", Terms: "shade"}}
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || n != 4 || len(r.Hits) < 4 || len(r.Observations) < 5 {
		t.Fatal(err, n, len(r.Hits), r.Sources)
	}
	found := false
	for _, h := range r.Hits {
		m, err := e.Store.Edition(h.Edition)
		if err != nil || m.Rights.Quote || m.Rights.Redistribute || m.Rights.Lab || m.Abstract != "" {
			t.Fatal("projection")
		}
		if h.Source == "hn_search" {
			found = true
			if strings.Contains(h.Title, "shade") || h.Link != hnLink(m.Native) || h.Lane != "discussion" {
				t.Fatal(h)
			}
		}
	}
	if !found {
		t.Fatal("missing discussion")
	}
	invalid := p
	invalid.Routes = []Query{p.Routes[0], p.Routes[0]}
	if _, err := invalid.Templates(e.Connections, c.t); err == nil {
		t.Fatal("duplicate")
	}
}

func TestConnectedGapsAndPaging(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref,datacite")
	n := 0
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		n++
		if n == 3 {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://example.org/"}}, Body: http.NoBody}, nil
		}
		return Fixture{TwoPages: true}.RoundTrip(r)
	})
	p := Plan{Question: q.ID, Mode: "connected", Pages: 2, Routes: []Query{{Provider: "crossref", Op: "search", Terms: "shade"}, {Provider: "datacite", Op: "search", Terms: "shade"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || r.Complete || n != 3 || len(r.Hits) != 51 || r.Sources[2].HTTP != 302 {
		t.Fatal(err, n, len(r.Hits), r.Sources)
	}
	p.Base, p.Resume = r.ID, true
	block, err := e.Discover(t.Context(), p, q)
	if err != nil || n != 3 || block.Sources[2].Reason != "route paused" {
		t.Fatal("unreviewed recovery", err, n)
	}
	probe, err := e.Discover(t.Context(), Plan{Question: q.ID, Mode: "connected", Pages: 1, Probe: true, Routes: p.Routes[1:]}, q)
	if err != nil || len(probe.Hits) > 0 || probe.Sources[0].Status != "ok" || n != 4 {
		t.Fatal("probe", err, n, probe.Sources)
	}
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || n != 5 || !r.Sources[0].Preserved || len(r.Hits) <= 51 {
		t.Fatal(err, len(r.Hits), n, r.Sources)
	}
	p.Routes[0].Terms = "other"
	if _, err := e.Discover(t.Context(), p, q); err == nil || n != 5 {
		t.Fatal("different disclosure")
	}
}

func TestConnectedInputsAndBounds(t *testing.T) {
	e, q, _ := connectedFixture(t, "pubmed,opencitations")
	e.Inputs["pubmed"] = []byte("public@example.org")
	canary := "synthetic-count-token"
	e.Inputs["opencitations"] = []byte(canary)
	hits := 0
	count := "1"
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		hits++
		if r.URL.Hostname() == "eutils.ncbi.nlm.nih.gov" {
			if r.Method != "POST" || r.URL.RawQuery != "" || r.ParseForm() != nil || r.Form.Get("email") != "public@example.org" || r.Form.Get("tool") == "" {
				t.Fatal("contact")
			}
			r.URL.RawQuery = r.Form.Encode()
			return Fixture{}.RoundTrip(r)
		}
		if r.Header.Get("Authorization") != canary || strings.Contains(r.URL.String(), canary) {
			t.Fatal("binding")
		}
		if strings.Contains(r.URL.Path, "-count/") {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"count":"` + count + `"}]`))}, nil
		}
		return Fixture{}.RoundTrip(r)
	})
	p := Plan{Question: q.ID, Mode: "connected", Pages: 1, Routes: []Query{{Provider: "pubmed", Op: "search", Terms: "shade"}, {Provider: "opencitations", Op: "incoming", ID: "10.0000/plot-a"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || hits != 4 || len(r.Hits) < 2 || strings.Contains(string(library.JSON(r)), canary) || strings.Contains(string(library.JSON(r)), "public@example") {
		t.Fatal(err, hits, len(r.Hits), r.Sources)
	}
	count = "51"
	p.Routes = p.Routes[1:]
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || r.Complete || hits != 5 || len(r.Hits) > 0 {
		t.Fatal(err, hits)
	}
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"count":"1","echo":"` + canary + `"}]`))}, nil
	})
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || r.Sources[0].Status != "invalid" || strings.Contains(string(library.JSON(r)), canary) {
		t.Fatal("reflected input")
	}
}

func TestConnectedCopiesAndRevocation(t *testing.T) {
	e, q, _ := connectedFixture(t, "pmc,pmc_cloud")
	p := Plan{Question: q.ID, Mode: "connected", Pages: 1, FileSHA: pmcJATSHash, Routes: []Query{{Provider: "pmc", Op: "jats", ID: pmcObjectKey}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || len(r.Hits) < 2 || r.Hits[0].Hash == "" && r.Hits[1].Hash == "" {
		t.Fatal(err, r.Sources)
	}
	p.FileSHA = strings.Repeat("0", 64)
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || r.Complete || r.Sources[1].Status != "invalid" {
		t.Fatal(err, r.Sources)
	}
	ctx, cancel := context.WithCancel(t.Context())
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) { cancel(); return Fixture{}.RoundTrip(r) })
	if _, err = e.Discover(ctx, p, q); err == nil {
		t.Fatal("revoked")
	}
}

func TestConnectedResumePageAllowance(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref")
	first, second := 0, 0
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("cursor") == "*" {
			first++
		} else {
			second++
		}
		return Fixture{TwoPages: true}.RoundTrip(r)
	})
	p := Plan{Question: q.ID, Mode: "connected", Pages: 1, Routes: []Query{{Provider: "crossref", Op: "search", Terms: "shade"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || r.Complete || first != 1 || second != 0 || len(r.Hits) != 50 || r.Sources[0].Checkpoint != "next_page" {
		t.Fatal(err, len(r.Hits), r.Sources)
	}
	p.Resume, p.Base = true, r.ID
	r, err = e.Discover(t.Context(), p, q)
	if err != nil || !r.Complete || first != 1 || second != 1 || len(r.Hits) != 51 || !r.Sources[0].Preserved || r.Sources[0].Attempts != 0 || r.Sources[1].Attempts != 1 {
		t.Fatal(err, first, second, len(r.Hits), r.Sources)
	}
}

// A search result with an unusable title must not erase its independently
// valid neighbors or promote their upstream positions. No live transport.
func TestConnectedMixedDeposits(t *testing.T) {
	e, q, _ := connectedFixture(t, "crossref")
	const one = `{"DOI":"10.0000/one","title":["Shade over sites"],"published":{"date-parts":[[2025]]}}`
	const rejected = `{"DOI":"10.0000/two","title":["<i>unapproved</i> markup"]}`
	const three = `{"DOI":"10.0000/three","title":["Shade at noon"],"published":{"date-parts":[[2026]]}}`
	page := func(rows string) string {
		return `{"status":"ok","message-type":"work-list","message":{"total-results":3,"items":[` + rows + `]}}`
	}
	body := page(one + "," + rejected + "," + three)
	e.Connections.wire = round(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	p := Plan{Mode: "connected", Question: q.ID, Pages: 1, Routes: []Query{{Provider: "crossref", Op: "search", Terms: "shade"}}}
	r, err := e.Discover(t.Context(), p, q)
	if err != nil || r.Complete || len(r.Hits) != 2 || len(r.Observations) != 2 || r.Observations[0].Rank != 1 || r.Observations[1].Rank != 3 || len(r.Sources) != 1 || r.Sources[0].Observed != 3 || r.Sources[0].Skipped != 1 || r.Sources[0].Status != "partial" || strings.Contains(string(library.JSON(r)), "unapproved") {
		t.Fatal("mixed page", err, len(r.Hits), r.Status)
	}
	tm := mustTemplate(p.Routes[0])
	tm.connected = true
	for _, invalid := range []string{page(rejected), strings.Replace(body, "work-list", "work", 1), strings.Replace(body, "total-results\":3", "total-results\":2", 1), body + " trailing"} {
		if _, err := Parse(tm, []byte(invalid)); err == nil {
			t.Error("accepted an invalid page")
		}
	}
}

func TestRejectedDepositDiagnostics(t *testing.T) {
	tm := mustTemplate(Query{Provider: "crossref", Op: "search", Terms: "shade"})
	tm.connected = true
	for body, want := range map[string]string{
		"private-trace": "decode · invalid JSON, size or page structure",
		`{"status":"error","message":"private-trace"}`:                                           "envelope · malformed · /message",
		`{"status":"ok","message":{"items":[{},{}],"total-results":1}}`:                          "envelope · inconsistent · /message/total-results",
		`{"status":"ok","message":{"items":[{"title":["private-trace"]},{}],"total-results":2}}`: "record · missing · /message/items/0/DOI",
	} {
		_, err := Parse(tm, []byte(body))
		if err == nil || scholarlyReason(tm, err) != want {
			t.Error(want)
		}
	}
	p, err := Parse(tm, []byte(`{"status":"ok","message":{"items":[],"total-results":1}}`))
	if err != nil || p.Status != "partial" || p.Warning != "reported total exceeds visible page" {
		t.Fatal("incomplete response")
	}
}
