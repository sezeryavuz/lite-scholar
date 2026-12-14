package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func fixtureTemplate(t *testing.T, provider, op string) Template {
	t.Helper()
	q := Query{Provider: provider, Op: op, Terms: "shade"}
	switch provider {
	case "oai_demo":
		q.Terms = ""
		if op == "resolve" {
			q.ID = instituteRecord
		}
		if op == "pages" {
			q.Clock, q.From, q.To, q.Terms = "datestamp", "2026-12-01", "2026-12-10", instituteFilter
		}
	case "doaj":
		q.Clock, q.From, q.To = "datestamp", "2026-11-01", "2026-11-11"
	case "openalex":
		if op != "search" {
			q.Terms, q.ID = "", "W100"
		}
	case "crossref", "crossref_polite":
		if op != "search" {
			q.Terms, q.ID = "", "10.0000/plot-a"
		}
	case "pmc_id":
		q.Terms, q.ID = "", "10.0000/plot-a"
	case "opencitations":
		q.ID = "10.0000/plot-a"
	case "unpaywall":
		q.Terms, q.ID = "", "10.0000/plot-a"
	case "openaire":
		if op == "resolve" {
			q.Terms, q.ID = "", "10.0000/outdoor-16"
		}
	case "datacite":
		if op == "resolve" {
			q.Terms, q.ID = "", "10.0000/sensor.2"
		}
	case "pmc", "pmc_cloud":
		q.Terms, q.ID = "", "PMC100.2"
	case "hn_search":
		q.Tag = "story"
	case "hn_official":
		q.Terms = ""
		if op == "item" {
			q.ID = "701"
		}
	case "zenodo":
		if op == "resolve" {
			q.Terms, q.ID = "", "321"
		}
	case "openml":
		if op == "resolve" {
			q.Terms, q.ID = "", "12"
		} else {
			q.Terms = "Canopy-demo"
		}
	case "trdizin":
		if op == "resolve" {
			q.ID, q.Terms = "10.0000/kent", ""
		}
	case "pubmed":
		if op == "resolve" {
			q.ID, q.Terms = "32001", ""
		}
	case "arxiv":
		q.ID = "2601.00001v2"
	case "stack":
		if op == "answers" {
			q.ID, q.Terms = "103", ""
		}
	case "github":
		q.ID = demoProject
		switch op {
		case "repositories":
			q.ID = ""
		case "since":
			q.Terms = ""
			q.From, q.To = "2026-12-01", "2026-12-10"
		case "releases":
			q.Terms = ""
		case "tag":
			q.Terms, q.Tag = "", demoTag
		}
	}
	if op == "feed" {
		q.Terms = ""
	}
	tm, e := Translate(q)
	if e != nil {
		t.Fatal(provider, op, e)
	}
	return tm
}

func TestOfflineContract(t *testing.T) {
	when := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	total := 0
	for _, profile := range Profiles() {
		d, e := Describe(profile.ID, when)
		if e != nil || d.Fingerprint == "" || d.Mapper == "" || d.Owner == "" || d.Revocation == "" || len(d.Operations) == 0 {
			t.Fatal(profile.ID)
		}
		notes := d.Review
		if notes.Area == "" || notes.Area == "unclassified" || notes.Language == "" || notes.Grammar == "" || notes.Allowance == "" || notes.Reset == "" || notes.Attribution == "" || notes.Evidence == "" || notes.Cache != "off" || len(notes.ReferenceURLs) == 0 {
			t.Error("missing access review", profile.ID)
		}
		for _, u := range notes.ReferenceURLs {
			if !library.SafeLink(u) {
				t.Fatal("invalid reference", profile.ID)
			}
		}
		expired, e := Describe(profile.ID, when.AddDate(1, 0, 0))
		if e != nil {
			t.Fatal(e)
		}
		for i, op := range d.Operations {
			if !op.Fixture || op.State == "local" {
				continue
			}
			if expired.Operations[i].Fixture {
				t.Fatal("expired policy", profile.ID)
			}
			total++
			t.Run(profile.ID+"/"+op.Name, func(t *testing.T) {
				tm := fixtureTemplate(t, profile.ID, op.Name)
				limits := op.Limits
				if limits == nil || limits.Cap != tm.Cap || limits.Cadence != int(tm.Cadence.Milliseconds()) || limits.File != tm.File || limits.Decoded != tm.MaxBytes || limits.Credits != tm.Credits || limits.Starts < 1 || limits.Starts > limits.Cap || limits.Parallel != 1 || limits.Wire != tm.MaxBytes || limits.Duration < 5000 {
					t.Fatal("inconsistent published limits", limits)
				}
				if profile.ID == "hn_official" && (limits.Cap != 16 || limits.Starts != 12) || profile.ID == "europepmc" && limits.Cadence != 5000 || profile.feed() && (limits.Pool != "feeds" || limits.PoolCap != 3 || limits.Cadence != 21600000) {
					t.Fatal("source limits", limits)
				}
				if tm.Host != profile.Host || !strings.HasPrefix(tm.URL(), "https://"+profile.Host+"/") {
					t.Fatal("destination")
				}
				req, _ := http.NewRequest("GET", tm.URL(), nil)
				response, e := Fixture{}.RoundTrip(req)
				if e != nil || response.StatusCode != 200 {
					t.Fatal("fixture response")
				}
				data, _ := io.ReadAll(response.Body)
				response.Body.Close()
				p, e := Parse(tm, data)
				if e != nil || p.Status != "ok" || len(p.Items) == 0 && !tm.File {
					t.Fatal("valid fixture", p.Status, e)
				}
				again, _ := Parse(tm, data)
				if library.Digest(again) != library.Digest(p) {
					t.Fatal("nondeterministic parser")
				}
				for _, bad := range []string{"", `{"invalid":[}`, "<html>trap</html>", "<missing>", `{"id":1,"id":2}`} {
					if _, e = Parse(tm, []byte(bad)); e == nil {
						t.Fatal("unexpected success", bad)
					}
				}
				if _, e := Follow(tm, "https://example.org/wrong"); e == nil {
					t.Fatal("cursor changed authority")
				}
				b, c, g := harness(t)
				// Price discovery is itself accounted separately.
				if tm.Credits > 0 {
					check := mustTemplate(Query{Provider: "openalex", Op: "resolve", ID: "W100"})
					if b.Call(t.Context(), grant(check, g), check).Coverage.Status != "ok" {
						t.Fatal("balance")
					}
					c.t = c.t.Add(time.Second)
				}
				initial, _ := b.Ledger.Status()
				ctx, stop := context.WithCancel(t.Context())
				stop()
				if b.Call(ctx, grant(tm, g), tm).Coverage.Attempts != 0 {
					t.Fatal("cancel")
				}
				v := b.Call(t.Context(), grant(tm, g), tm)
				if v.Coverage.Status != "ok" || v.Coverage.Attempts != 1 || v.Coverage.Bytes != len(data) || v.Coverage.HTTP != 200 || len(v.Receipts) != 1 || v.Coverage.Cache != "not cached" {
					t.Fatal(v.Coverage)
				}
				final, _ := b.Ledger.Status()
				if final.Used.Credits-initial.Used.Credits != tm.Credits || final.Used.Attempts+final.Used.Files-initial.Used.Attempts-initial.Used.Files != 1 {
					t.Fatal("balance delta")
				}
			})
		}
	}
	t.Logf("%d registered fixture operations", total)
}

func TestContractFailureMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("full adapter conformance")
	}
	sc := Scenario{Sources: []string{"openalex", "crossref", "pmc", "pmc_id", "pmc_cloud", "hn_search", "hn_official", "mit", "trt", "nasa", "arxiv", "pubmed", "trdizin", "tubitak", "w3c", "datacite", "zenodo", "europepmc", "unpaywall", "opencitations", "doaj", "openml", "openaire", "github", "stack"}, Copy: true}
	routes, e := sc.Preview()
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, tm := range routes {
		if seen[tm.Query.Provider] || tm.Credits > 0 {
			continue
		}
		seen[tm.Query.Provider] = true
		t.Run(tm.Query.Provider, func(t *testing.T) {
			for _, status := range []int{200, 301, 304, 403, 429, 500, 0} {
				b, clock, g := harness(t)
				b.Transport = round(func(r *http.Request) (*http.Response, error) {
					if status == 0 {
						return nil, context.DeadlineExceeded
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": []string{"2"}, "Location": []string{"https://example.org/ignored"}}, Body: io.NopCloser(strings.NewReader("<not-data/>"))}, nil
				})
				v := b.Call(t.Context(), grant(tm, g), tm)
				if v.Coverage.Status == "ok" || v.Coverage.Status == "empty" || v.Coverage.Attempts == 0 || v.Coverage.Checkpoint != "unchanged" || clock.now().Sub(g.Start) > time.Minute {
					t.Fatal(status, v.Coverage)
				}
				u, e := b.Ledger.Status()
				if e != nil || u.Used.Attempts+u.Used.Files != v.Coverage.Attempts || len(v.Receipts) != v.Coverage.Attempts || u.Used.Credits != 0 {
					t.Fatal("budget")
				}
				if status == 429 && (v.Coverage.Status != "throttled" || u.Hosts[tm.Host].Pause <= g.Start.UnixMilli()) {
					t.Fatal("retry window")
				}
				if status == 304 && v.Coverage.Status != "partial" {
					t.Fatal("unusable cached response")
				}
			}
		})
	}
}

func simulator(t *testing.T, sources []string) (*library.Store, *policy.Ledger, *fakeTime, library.Question) {
	t.Helper()
	b, c, _ := harness(t)
	dir := t.TempDir()
	if os.Chmod(dir, 0700) != nil {
		t.Fatal("temp")
	}
	st, e := library.Open(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(st.Close)
	st.Now = c.now
	q, e := st.Save(library.Question{Original: "synthetic study", Query: "shade", Language: "en", Sources: sources})
	if e != nil {
		t.Fatal(e)
	}
	return st, b.Ledger, c, q
}
func TestInterruptedSecondPage(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref", "hn_search", "trt"}, TwoPages: true, PageGap: "crossref"}
	st, l, c, q := simulator(t, sc.Sources)
	a, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || a.Status != "partial" || a.Sources[0].Next != "continued" || a.Sources[1].HTTP != 429 {
		t.Fatal(e, a.Status)
	}
	var n int
	if e := st.DB.QueryRow("select count(*) from checkpoint where instr(content,'crossref')").Scan(&n); e != nil || n != 0 {
		t.Fatal("advanced checkpoint", n)
	}
	before, _ := l.Status()
	c.t = c.t.Add(121 * time.Second)
	sc.Resume = true
	sc.Base = a.ID
	sc.PageGap = ""
	b, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !b.Complete {
		t.Fatal("recovery", e, b.Status)
	}
	after, _ := l.Status()
	if after.Used.Attempts-before.Used.Attempts != 1 || len(b.Hits) != len(a.Hits)+1 {
		t.Fatal("repeated work", before.Used, after.Used, len(a.Hits), len(b.Hits))
	}
	if b.Sources[1].Page != 2 || b.Sources[1].HTTP != 200 || b.Sources[0].Attempts != 0 {
		t.Fatal("page order")
	}
	sc.Sources = []string{"crossref"}
	if _, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance); e == nil {
		t.Fatal("changed continuation")
	}
}

type timedFixture struct {
	fixture Fixture
	advance func(context.Context, time.Duration) error
	delay   time.Duration
}

func (f timedFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if e := f.advance(r.Context(), f.delay); e != nil {
		return nil, e
	}
	return f.fixture.RoundTrip(r)
}

func TestThirtyTimedTrials(t *testing.T) {
	if os.Getenv("LITE_TIMING") != "1" {
		t.Skip("set LITE_TIMING=1 for the simulated 30-run matrix")
	}
	var first, total, finalization []time.Duration
	var attempts, decoded int
	for i := range 30 {
		sc := Scenario{Sources: []string{"openalex", "crossref", "hn_search", "hn_official", "mit", "trt", "nasa", "datacite", "pmc_cloud", "pmc_id", "pmc"}, TwoPages: true, Copy: true, Bilingual: true}
		st, l, c, q := simulator(t, sc.Sources)
		sc.wrapFixture = func(f Fixture) http.RoundTripper { return timedFixture{f, c.advance, 200 * time.Millisecond} }
		start := c.t
		real := time.Now()
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		finalization = append(finalization, time.Since(real))
		if e != nil || !r.Complete {
			t.Fatalf("trial %d %v %s", i, e, r.Status)
		}
		t0, _ := time.Parse(time.RFC3339Nano, r.Sources[0].Finished)
		first = append(first, t0.Sub(start))
		total = append(total, c.t.Sub(start))
		u, _ := l.Status()
		attempts += u.Used.Attempts
		decoded += u.Used.Bytes
		if u.Used.Attempts > 48 || u.Used.Bytes > 12*library.MiB || u.Used.Files != 1 {
			t.Fatal("budget")
		}
	}
	for _, v := range []struct {
		name  string
		d     []time.Duration
		limit time.Duration
	}{
		{"first page", first, 3 * time.Second}, {"snapshot", total, 30 * time.Second}, {"local wall", finalization, 2 * time.Second},
	} {
		slices.Sort(v.d)
		t.Logf("%s p50=%v p95=%v max=%v", v.name, v.d[14], v.d[28], v.d[29])
		if v.d[28] > v.limit {
			t.Fatal(v.name)
		}
	}
	t.Log(fmt.Sprintf("30 trials, %d metadata starts, %d decoded metadata bytes, 30 confirmed files in separate installations", attempts, decoded))
}

func TestVersionedCloudArtifact(t *testing.T) {
	if os.Getenv("LITE_CELLS") != "1" {
		t.Skip("run scripts/cells.sh for the contained cloud scenario")
	}
	sc := Scenario{Sources: []string{"pmc_id", "crossref", "pmc_cloud"}, CloudCopy: true}
	st, l, c, q := simulator(t, sc.Sources)
	first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !first.Complete {
		t.Fatal("cloud", e, first.Sources)
	}
	var pdf library.Edition
	for _, h := range first.Hits {
		if h.Source == "pmc_cloud" {
			pdf, e = st.Edition(h.Edition)
		}
	}
	if e != nil || pdf.Media != "application/pdf" || pdf.Original != library.Hash(examplePDF(false)) || pdf.Hash == pdf.Original {
		t.Fatal("original")
	}
	text, e := st.Read(pdf.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	a := strings.Index(string(text), "−2")
	cell, e := st.Passage(pdf.ID, "Results", a, a+len("−2"))
	if e != nil || cell.Locator.Page != 4 || cell.Locator.Printed != "3" {
		t.Fatal("page", e)
	}
	check, e := st.Record(library.Event{Kind: "evidence", Run: first.ID, Edition: pdf.ID, Reviewer: "fixture", Hash: pdf.Hash, Original: pdf.Original, Quote: cell.Quote, QuoteHash: cell.QuoteHash, Locator: &cell.Locator, Confirm: true})
	if e != nil {
		t.Fatal("confirmation", e)
	}
	sc.Base = first.ID
	reused, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !reused.Complete {
		t.Fatal("reuse", e)
	}
	u, _ := l.Status()
	if u.Used.Files != 1 {
		t.Fatal("redownload")
	}
	sc.Base = reused.ID
	sc.ChangedPDF = true
	fresh, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !fresh.Complete {
		t.Fatal("change", e)
	}
	var changed library.Edition
	for _, h := range fresh.Hits {
		if h.Source == "pmc_cloud" {
			changed, e = st.Edition(h.Edition)
		}
	}
	if e != nil || changed.ID == pdf.ID || changed.Original != library.Hash(examplePDF(true)) || changed.Status != "changed" {
		t.Fatal("version lost")
	}
	check.Edition = changed.ID
	if st.CheckQuote(check) == nil {
		t.Fatal("anchor transfer")
	}
	original, _ := st.Edition(pdf.ID)
	if original.Status != "changed" {
		t.Fatal("earlier edition lacks a warning")
	}
	u, _ = l.Status()
	if u.Used.Files != 2 {
		t.Fatal("file slots", u.Used.Files)
	}
	t.Log("confirmed initial Cloud file and changed bytes, identical digest reused without transfer")
}
func TestRequiredIdentifierAndAccess(t *testing.T) {
	for _, id := range []string{"pmc_id", "pmc_cloud"} {
		sc := Scenario{Sources: []string{"pmc_id", "pmc_cloud"}, CloudCopy: true, Offline: []string{id}}
		st, l, c, q := simulator(t, sc.Sources)
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		u, _ := l.Status()
		if e != nil || r.Complete || u.Used.Files != 0 {
			t.Fatal("failed prerequisite", id, e)
		}
	}
}

func TestRefreshChangesNoticeNotEdition(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref", "nasa", "trt", "mit", "hn_search", "hn_official"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	first, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !first.Complete {
		t.Fatal(err)
	}
	var id string
	for _, h := range first.Hits {
		if h.Native == "10.0000/plot-a" {
			id = h.Edition
		}
	}
	if id == "" {
		t.Fatal("missing DOI")
	}
	sc.Base = first.ID
	next, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || next.Complete {
		t.Fatal(err)
	}
	for _, source := range []string{"trt", "nasa", "mit"} {
		if !slices.ContainsFunc(next.Sources, func(v library.Coverage) bool {
			return v.Source == source && v.Status == "partial" && v.Attempts == 0 && strings.Contains(v.Reason, "spacing beyond deadline")
		}) {
			t.Fatalf("early feed request or no explanation: %s", source)
		}
	}
	delta, err := st.Compare(first, next)
	if err != nil {
		t.Fatal(err)
	}
	corrections := 0
	for _, v := range delta {
		if v.Family == "sim-A" {
			if v.Kind != "corrected" || v.Edition != id {
				t.Fatal("identity drift", v)
			}
			corrections++
		}
	}
	if corrections != 1 {
		t.Fatal("missing correction", delta)
	}
	events, err := st.Events(next.ID, st.Revision())
	if err != nil || len(events) != 1 || events[0].Action != "corrected" {
		t.Fatal("review history", err, len(events))
	}
	c.t = c.t.Add(7 * time.Hour)
	sc.Base = next.ID
	fresh, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !fresh.Complete {
		t.Fatal(err)
	}
	changed, err := st.Compare(next, fresh)
	if err != nil || len(changed) != 5 {
		t.Fatal("two publisher changes and three feed recoveries required", changed, err)
	}
	for _, source := range []string{"nasa", "mit", "trt"} {
		if !slices.ContainsFunc(changed, func(v library.Change) bool {
			return v.Kind == "coverage recovered" && v.Family == source && v.From == "partial" && v.To == "ok"
		}) {
			t.Fatal("missing feed", source)
		}
	}
	for native, kind := range map[string]string{"release-13": "news item", "haber-31": "feed entry updated"} {
		if !slices.ContainsFunc(fresh.Hits, func(h library.Hit) bool {
			return h.Native == native && slices.ContainsFunc(changed, func(v library.Change) bool { return v.Kind == kind && v.Edition == h.Edition && v.Family == h.Family })
		}) {
			t.Fatal("unattributed feed change", native)
		}
	}
	// A second interruption with unchanged data must report recovery
	// alone, without repeating the NASA lead, the edit or the DOI notice.
	sc.Base = fresh.ID
	delayed, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || delayed.Complete {
		t.Fatal("feed cooldown", err)
	}
	c.t = c.t.Add(7 * time.Hour)
	sc.Base = delayed.ID
	unchanged, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !unchanged.Complete {
		t.Fatal("steady refresh", err)
	}
	changes, err := st.Compare(delayed, unchanged)
	if err != nil || len(changes) != 3 {
		t.Fatal(changes, err)
	}
	for _, v := range changes {
		if v.Kind != "coverage recovered" {
			t.Fatal(v)
		}
	}
	if st.Revision() != 1 {
		t.Fatal("repeat notice")
	}
	var count int
	if err := st.DB.QueryRow("select count(*) from edition where source='crossref' and native='10.0000/plot-a'").Scan(&count); err != nil || count != 1 {
		t.Fatal(err, count)
	}
}

func TestPMCIDNormalizesOnlyValidDOIWrappers(t *testing.T) {
	query := Query{Provider: "pmc_id", Op: "resolve", ID: "DOI: 10.0000/One"}
	tmpl, err := Translate(query)
	if err != nil || tmpl.Parameters.Get("ids") != "10.0000/one" {
		t.Fatal(err, tmpl.Parameters.Get("ids"))
	}
	for _, name := range []string{"pmc_id", "openalex", "crossref"} {
		query.Provider = name
		for _, bad := range []string{"10.0000/./t", "10.0000/%2e%2e/b", "10.0000/İ", "https://doi.org/doi:10.0000/f"} {
			query.ID = bad
			if _, err = Translate(query); err == nil {
				t.Fatal("unapproved identifier template", name)
			}
		}
	}
}

// One static feed can reuse the parser, ledger, circuit breaker and review
// mechanics without any new branch in the application or provider engine.
func TestFeedExtension(t *testing.T) {
	before := registry
	t.Cleanup(func() { registry = before })
	registry = strings.TrimSpace(before) + "\nbulletin\tbulletin.example.org\t/news.xml\tfeed\tanonymous\tlink\ttitle URL date\tpublished\t6 h\tnone\thttps://bulletin.example.org/terms\tSynthetic only\n"
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "bulletin", "feed")
	d, e := Describe("bulletin", c.t)
	if e != nil || d.Operations[0].Limits.Pool != "feeds" || tm.Cadence != 6*time.Hour {
		t.Fatal(d, e)
	}
	if _, e = Translate(Query{Provider: "bulletin", Op: "feed", Terms: "private"}); e == nil {
		t.Fatal("leaked a search term")
	}
	calls := 0
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://bulletin.example.org/news.xml" {
			t.Fatal("destination changed")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/rss+xml"}}, Body: io.NopCloser(strings.NewReader("<rss><channel><language>tr</language><item><guid>1</guid><title>Gölge</title><link>https://bulletin.example.org/post</link><pubDate>Wed, 09 Dec 2026 07:00:00 +0300</pubDate></item></channel></rss>"))}, nil
	})
	for _, id := range []string{"nasa", "mit", "trt"} {
		q := fixtureTemplate(t, id, "feed")
		v, e := b.Ledger.Reserve(policy.Request{Route: id, Run: g.Run, Start: g.Start, Host: q.Host, Max: g.Limits, Bytes: q.MaxBytes, RouteCap: 1, Interval: q.Cadence, Manual: true, Feed: true, Free: true})
		if e != nil {
			t.Fatal(e)
		}
		if e = b.Ledger.Settle(v.ID, policy.Result{Bytes: 1, Status: "ok", Final: true}); e != nil {
			t.Fatal(e)
		}
	}
	if result := b.Call(t.Context(), grant(tm, g), tm); calls != 0 || result.Coverage.Attempts != 0 || result.Coverage.Reason != "allocated pool" {
		t.Fatal(result.Coverage)
	}
	g.Run = "fresh"
	got := b.Call(t.Context(), grant(tm, g), tm)
	if calls != 1 || got.Coverage.Status != "ok" || len(got.Page.Items) != 1 {
		t.Fatal(got.Coverage)
	}
	item := got.Page.Items[0]
	if item.Title != "Gölge" || item.Language != "tr" || item.Date != "2026-12-09T04:00:00Z" {
		t.Fatal(item)
	}
	if err := b.Ledger.SetRoute("bulletin", true, 0); err != nil {
		t.Fatal(err)
	}
	g.Run = "blocked"
	if result := b.Call(t.Context(), grant(tm, g), tm); calls != 1 || result.Coverage.Attempts != 0 {
		t.Fatal(result.Coverage)
	}
}

func TestProviderJSONGuard(t *testing.T) {
	template := fixtureTemplate(t, "crossref", "search")
	for _, payload := range []string{
		`{"status":"ok","message":{"items":[{"DOI":"10.0000/field","title":["Sensor\ud800"]}]}}`,
		`{"status":"ok","message":{"total-results":0,"items":[],"\u017fource":"old","source":"new"}}`,
		`{"status":"ok","message":{"total-results":0,"items":[]},"extra":[` + strings.Repeat("0,", 2000000) + `0]}`,
	} {
		if _, e := parseJSON(template, []byte(payload)); e == nil {
			t.Error("ambiguous provider record accepted")
		}
	}
}
