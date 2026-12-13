package provider

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTime struct{ t time.Time }

func (c *fakeTime) now() time.Time { return c.t }
func (c *fakeTime) advance(ctx context.Context, d time.Duration) error {
	if d > 0 {
		c.t = c.t.Add(d)
	}
	return ctx.Err()
}
func harness(t *testing.T) (*Broker, *fakeTime, Grant) {
	c := &fakeTime{time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	l, e := policy.Open(t.TempDir(), c.now)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(l.Close)
	b := &Broker{Ledger: l, Now: c.now, Wait: c.advance, Transport: Fixture{}, Authorize: func(g Grant, t Template, r *http.Request) bool { return true }}
	return b, c, Grant{Actor: "a", Project: "p", Library: "l", Run: "r", Generation: "fake", Start: c.t, Expiry: c.t.Add(time.Minute), Limits: policy.Default(), Manual: true}
}
func TestRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Profiles() {
		if seen[p.ID] || p.Live || p.Attribution == "" || p.Evidence == "" || p.Retention == "" || p.Fallback == "" || p.Ceiling == "" {
			t.Fatal(p)
		}
		seen[p.ID] = true
		if _, e := Translate(Query{Provider: p.ID, Op: "execute"}); e == nil {
			t.Fatal(p.ID)
		}
	}
	if len(seen) < 40 {
		t.Fatal(len(seen))
	}
	for _, id := range []string{"w3c", "trt", "mit", "nasa"} {
		if _, e := Translate(Query{Provider: id, Op: "incoming"}); e == nil {
			t.Fatal("feed expansion")
		}
	}
}
func TestDiscoveryAndRecovery(t *testing.T) {
	sources := []string{"openalex", "crossref", "pmc", "hn_search", "hn_official", "nasa", "mit", "trt", "datacite", "pmc_cloud"}
	for _, off := range append(sources, "none", "all") {
		t.Run(off, func(t *testing.T) {
			b, c, _ := harness(t)
			root := t.TempDir()
			os.Chmod(root, 0700)
			st, e := library.Open(root, false)
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			st.Now = c.now
			q, e := st.Save(library.Question{Original: "local confidential", Query: "shade", Sources: sources})
			if e != nil {
				t.Fatal(e)
			}
			sc := Scenario{Sources: sources, Copy: true}
			if off == "all" {
				sc.Offline = sources
			} else if off != "none" {
				sc.Offline = []string{off}
			}
			r, e := sc.Discover(t.Context(), st, b.Ledger, q, c.now, c.advance)
			if e != nil {
				t.Fatal(e)
			}
			if off == "none" && !r.Complete || off == "all" && r.Status != "failed" || off != "none" && off != "all" && r.Status != "partial" {
				t.Fatal(r.Status, r.Sources)
			}
			for _, v := range r.Sources {
				if strings.Contains(v.Request, "confidential") {
					t.Fatal("disclosure")
				}
			}
			if off != "pmc" && off != "all" {
				found := false
				for _, h := range r.Hits {
					if h.Source == "pmc" {
						if h.Hash != library.Hash([]byte(library.Text)) {
							t.Fatal(h)
						}
						found = true
					}
				}
				if !found {
					t.Fatal("no JATS", r.Sources)
				}
			}
			if r.Status == "partial" {
				c.t = c.t.Add(7 * time.Hour)
				sc.Resume = true
				sc.Base = r.ID
				sc.Offline = nil
				next, e := sc.Discover(t.Context(), st, b.Ledger, q, c.now, c.advance)
				if e != nil || !next.Complete {
					t.Fatal(e, next.Sources)
				}
				for _, v := range next.Sources {
					if v.Source != off && v.Attempts != 0 {
						t.Fatal("repeated", v)
					}
				}
			}
		})
	}
}
func TestThreadFrontier(t *testing.T) {
	for _, delay := range []int{0, 5} {
		b, c, g := harness(t)
		c.t = c.t.Add(time.Duration(delay) * time.Second)
		recent := b.Context(t.Context(), g, Thread{}, true, "shade")
		if recent.Coverage.Attempts != 12-delay/5 || len(recent.Pending) != 1+delay/5 || !strings.Contains(recent.Coverage.Reason, "recent sample only") {
			t.Fatal(recent)
		}
	}
	b, c, g := harness(t)
	x := b.Context(t.Context(), g, Thread{Pending: []Node{{ID: "701", Depth: 0}}}, false, "")
	if x.Coverage.Attempts != 12 || len(x.Visited) != 12 || x.Coverage.Status != "partial" {
		t.Fatal(x)
	}
	c.t = c.t.Add(5 * time.Second)
	g.Run = "continued"
	g.Start = c.t
	g.Expiry = c.t.Add(time.Minute)
	x = b.Context(t.Context(), g, x, false, "")
	if len(x.Visited) != 16 || len(x.Pending) != 0 || x.Coverage.Attempts != 4 {
		t.Fatal(x)
	}
}

type round func(*http.Request) (*http.Response, error)

func (f round) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCoalesce(t *testing.T) {
	b, _, g := harness(t)
	a := mustTemplate(Query{Provider: "crossref", Op: "search", Terms: "example"})
	var count atomic.Int32
	var wg sync.WaitGroup
	gate := make(chan struct{})
	start := make(chan struct{}, 20)
	b.Transport = round(func(r *http.Request) (*http.Response, error) { count.Add(1); <-gate; return Fixture{}.RoundTrip(r) })
	var ids [20]string
	for i := range ids {
		wg.Go(func() {
			start <- struct{}{}
			v := b.Call(t.Context(), grant(a, g), a)
			if len(v.Receipts) != 1 {
				t.Error("receipt")
				return
			}
			ids[i] = v.Receipts[0]
		})
	}
	for range 20 {
		<-start
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	for _, v := range ids {
		if v != ids[0] {
			t.Fatal("not coalesced")
		}
	}
	st, _ := b.Ledger.Status()
	if count.Load() != 1 || st.Used.Attempts != 1 {
		t.Fatal(count.Load(), st)
	}
}
func TestFaults(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "crossref", "pmc", "pmc_cloud", "hn_search", "hn_official", "trt", "mit", "nasa", "datacite"}, Copy: true}
	routes, _ := sc.Preview()
	for _, a := range routes {
		if a.Credits > 0 {
			continue
		}
		for _, code := range []int{200, 301, 304, 401, 403, 429, 500, 0} {
			t.Run(fmt.Sprintf("%s-%s-%d", a.Query.Provider, a.Query.Op, code), func(t *testing.T) {
				b, _, g := harness(t)
				b.Transport = round(func(r *http.Request) (*http.Response, error) {
					if code == 0 {
						return nil, context.DeadlineExceeded
					}
					return &http.Response{StatusCode: code, Header: http.Header{"Location": []string{"http://127.0.0.1"}}, Body: io.NopCloser(strings.NewReader("<html>failure</html>"))}, nil
				})
				v := b.Call(t.Context(), grant(a, g), a)
				n := 1
				if (code == 500 || code == 0) && !a.File && a.Cadence < time.Minute {
					n = min(3, a.Cap)
				}
				if v.Coverage.Attempts != n || v.Coverage.Status == "empty" || v.Coverage.Status == "ok" || v.Coverage.Checkpoint != "unchanged" {
					t.Fatal(v.Coverage)
				}
			})
		}
	}
}
func TestAdverse(t *testing.T) {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write(bytes.Repeat([]byte("a"), 100000))
	w.Close()
	if _, e := bounded(&http.Response{Header: http.Header{"Content-Encoding": []string{"gzip"}}, Body: io.NopCloser(&z)}, 1000); e == nil {
		t.Fatal("compressed overflow")
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, s := range []string{"60", now.Add(time.Minute).Format(http.TimeFormat), "bad"} {
		if retryAfter(now, s).Before(now.Add(time.Minute)) {
			t.Fatal(s)
		}
	}
	a := mustTemplate(Query{Provider: "w3c", Op: "feed"})
	for _, body := range []string{`<!DOCTYPE rss><rss/>`, `<html/>`, `<rss><channel><item><title>x</title><pubDate>bad</pubDate></item></channel></rss>`} {
		if _, e := Parse(a, []byte(body)); e == nil {
			t.Fatal(body)
		}
	}
	b, _, g := harness(t)
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if b.Call(ctx, grant(a, g), a).Coverage.Attempts > 0 {
		t.Fatal("cancelled")
	}
	a.Host = "127.0.0.1"
	if b.Call(t.Context(), grant(a, g), a).Coverage.Attempts > 0 {
		t.Fatal("forged host")
	}
}

func TestEachProfileHasAWorkingStop(t *testing.T) {
	b, c, _ := harness(t)
	for i, p := range Profiles() {
		if err := b.Ledger.SetRoute(p.ID, true, 0); err != nil {
			t.Fatal(p.ID, err)
		}
		for _, op := range p.Ops {
			a := policy.Request{Host: p.Host, Route: p.ID, Interval: time.Second, Start: c.now(), Run: fmt.Sprint(i), Max: policy.Default(), Bytes: 1, RouteCap: 1, Free: true, Manual: true}
			if _, e := b.Ledger.Reserve(a); e == nil || e.Error() != "source disabled" {
				t.Fatal(p.ID, op, e)
			}
		}
	}
	if state, e := b.Ledger.Status(); e != nil || state.Used.Attempts != 0 || state.Used.Files != 0 {
		t.Fatal("blocked traffic", e)
	}
}
func TestRecheckConsentBeforeRetry(t *testing.T) {
	b, c, g := harness(t)
	tm := mustTemplate(Query{Provider: "crossref", Op: "search", Terms: "fixture"})
	attempts := 0
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		attempts++
		return Fixture{Failures: map[string]int{tm.Host: 503}}.RoundTrip(r)
	})
	b.Wait = func(ctx context.Context, d time.Duration) error {
		if e := b.Ledger.SetRoute("crossref", true, 0); e != nil {
			return e
		}
		return c.advance(ctx, d)
	}
	reply := b.Call(t.Context(), grant(tm, g), tm)
	if attempts != 1 || reply.Coverage.Reason != "source disabled" {
		t.Fatal(attempts, reply.Coverage)
	}
}
