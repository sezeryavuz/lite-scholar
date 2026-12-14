// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func TestBalanceRepresentations(t *testing.T) {
	for _, tc := range []struct {
		usd, units, price, cost, prepaid string
		valid                            bool
		remaining, extra                 int
	}{
		{"", "34", "", "10", "", true, 34, 0},
		{"0.0034", "34", "0.0010", "10", "0.0", true, 34, 0},
		{"0.0034", "35", "0.0010", "10", "", false, 0, 0},
		{"0.0034", "34", "0.0010", "11", "", false, 0, 1},
		{"0.0034", "34", "0.0012", "12", "", false, 0, 2},
		{"0.0034", "-1", "", "", "", false, 0, 0},
		{"0.0034", "34", "", "0.0010", "", false, 0, 0},
		{"", "34", "", "10", "0.000001", false, 0, 0},
		{"", "34", "", "10", "unknown", false, 0, 0},
	} {
		h := http.Header{}
		for name, value := range map[string]string{"Remaining-USD": tc.usd, "Remaining": tc.units, "Cost-USD": tc.price, "Credits-Used": tc.cost, "Prepaid-Remaining-USD": tc.prepaid} {
			if value != "" {
				h.Set("X-RateLimit-"+name, value)
			}
		}
		var x policy.Result
		now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
		if openAlexUnits(h, 10, &x, now) != tc.valid || x.ClearBalance == tc.valid || x.ExtraCredits != tc.extra {
			t.Fatal("cost disagreement", tc)
		}
		if tc.valid && (x.Remaining == nil || *x.Remaining != tc.remaining || !x.Reset.Equal(now.Add(12*time.Hour))) {
			t.Fatal("incorrect capacity", tc)
		}
	}
	h := http.Header{}
	h.Add("X-RateLimit-Remaining", "1")
	h.Add("X-RateLimit-Remaining", "2")
	if openAlexUnits(h, 10, &policy.Result{}, time.Time{}) {
		t.Fatal("ambiguous balance")
	}
}

func TestGitHubRateWindows(t *testing.T) {
	for _, code := range []int{200, 403, 429} {
		b, c, g := harness(t)
		tm := fixtureTemplate(t, "github", "repositories")
		reset := c.t.Add(10 * time.Minute)
		n := 0
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			n++
			res, e := (Fixture{}).RoundTrip(r)
			res.StatusCode = code
			res.Header.Set("X-RateLimit-Remaining", "0")
			res.Header.Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
			res.Header.Set("Retry-After", "90")
			return res, e
		})
		v := b.Call(t.Context(), grant(tm, g), tm)
		if code == 200 && v.Coverage.Status != "ok" || code != 200 && v.Coverage.Status != "throttled" {
			t.Error("source outcome", code, v.Coverage.Status)
		}
		s, _ := b.Ledger.Status()
		h := s.Hosts[tm.Host]
		if n != 1 || h.RequestsLeft == nil || *h.RequestsLeft != 0 || h.Pause != reset.UnixMilli() || h.Blocked || h.Recovering != (code != 200) {
			t.Fatal("rate window not recorded")
		}
		c.t = reset.Add(-time.Second)
		g.Run = library.ID("later")
		g.Start = c.t
		g.Expiry = c.t.Add(time.Minute)
		for _, op := range []string{"repositories", "issues", "since", "releases", "tag"} {
			other := fixtureTemplate(t, "github", op)
			if result := b.Call(t.Context(), grant(other, g), other); result.Coverage.Attempts != 0 || n != 1 {
				t.Fatal("cross-operation bypass")
			}
		}
		c.t = reset
		b.Transport = Fixture{}
		if result := b.Call(t.Context(), grant(tm, g), tm); result.Coverage.Status != "ok" {
			t.Fatal("did not recover", result.Coverage)
		}
	}
}

func TestStackQuotaAndBackoff(t *testing.T) {
	for _, tc := range []struct {
		info, status string
		bound        time.Duration
	}{
		{`"backoff":310,"quota_remaining":9`, "empty", 310 * time.Second},
		{`"backoff":30,"quota_remaining":0`, "empty", 24 * time.Hour},
		{`"backoff":-1`, "invalid", 0},
		{`"quota_remaining":0.5`, "invalid", 0},
	} {
		b, c, g := harness(t)
		tm := fixtureTemplate(t, "stack", "search")
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			res, e := (Fixture{}).RoundTrip(r)
			res.Body.Close()
			data := `{"items":[],"has_more":false,` + tc.info + `}`
			res.Body = io.NopCloser(strings.NewReader(data))
			res.ContentLength = int64(len(data))
			return res, e
		})
		v := b.Call(t.Context(), grant(tm, g), tm)
		if v.Coverage.Status != tc.status || v.Coverage.Attempts != 1 {
			t.Fatal("status", v.Coverage)
		}
		s, _ := b.Ledger.Status()
		if tc.bound > 0 {
			if s.Hosts[tm.Host].Pause != c.t.Add(tc.bound).UnixMilli() {
				t.Fatal("incorrect backoff")
			}
			c.t = c.t.Add(tc.bound - time.Second)
			g.Run = library.ID("new")
			g.Start = c.t
			g.Expiry = c.t.Add(time.Minute)
			if v = b.Call(t.Context(), grant(tm, g), tm); v.Coverage.Attempts != 0 {
				t.Fatal("early retry")
			}
		} else if !s.Hosts[tm.Host].Blocked {
			t.Fatal("bad quota accepted")
		}
	}
}

func TestOneDispatchAfterThrottle(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "resolve")
	dir := t.TempDir()
	ledger, err := policy.Open(dir, c.now)
	if err != nil {
		t.Fatal(err)
	}
	b.Ledger = ledger
	b.Transport = Fixture{Failures: map[string]int{tm.Host: 429}}
	if v := b.Call(t.Context(), grant(tm, g), tm); v.Coverage.Status != "throttled" {
		t.Fatal("expected throttle")
	}
	ledger.Close()
	b.Ledger, err = policy.Open(dir, c.now)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Ledger.Close()
	calls := 0
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		calls++
		res, e := (Fixture{}).RoundTrip(r)
		res.StatusCode = 503
		return res, e
	})
	request := func(d time.Duration) library.Coverage {
		c.t = c.t.Add(d)
		g.Start = c.t
		g.Expiry = c.t.Add(time.Minute)
		g.Run = library.ID("next")
		return b.Call(t.Context(), grant(tm, g), tm).Coverage
	}
	if v := request(119 * time.Second); v.Attempts != 0 || calls != 0 {
		t.Fatal("early retry")
	}
	if v := request(time.Second); v.Attempts != 1 || calls != 1 || v.Status != "unavailable" {
		t.Fatal("amplified recovery", v)
	}
	failed := b.Transport
	b.Transport = Fixture{}
	if v := request(time.Second); v.Status != "ok" {
		t.Fatal("recovery failed", v)
	}
	b.Transport = failed
	if v := request(time.Second); v.Attempts != 3 || calls != 4 {
		t.Fatal("transient retry count", v)
	}
}

func TestLateThrottleAfterCancellation(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "resolve")
	ctx, cancel := context.WithCancel(t.Context())
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		res, e := (Fixture{Failures: map[string]int{tm.Host: 429}}).RoundTrip(r)
		cancel()
		return res, e
	})
	v := b.Call(ctx, grant(tm, g), tm)
	st, _ := b.Ledger.Status()
	if v.Coverage.Status != "cancelled" || !st.Hosts[tm.Host].Recovering || st.Hosts[tm.Host].Pause < c.t.Add(time.Minute).UnixMilli() {
		t.Fatal("lost late throttle")
	}
	times := map[time.Duration]bool{}
	for i := range 20 {
		now := c.t.Add(time.Duration(i) * time.Millisecond)
		delay := retryAfter(now, "").Sub(now)
		if delay <= time.Minute || delay > time.Minute+time.Second || retryAfter(now, "?").Sub(now) != delay {
			t.Fatal("local jitter")
		}
		times[delay] = true
	}
	if len(times) < 2 {
		t.Fatal("fixed retry delay")
	}
}

// A header can be stricter than a reviewed contact preference even when
// its window equals the ordinary one-second template interval.
func TestCrossrefContactWindow(t *testing.T) {
	for _, tc := range []struct {
		limit string
		wait  int
	}{
		{"1", 1000}, {"2", 500}, {"3", 334}, {"0", 60000}, {"unknown", 0},
	} {
		t.Run(tc.limit, func(t *testing.T) {
			b, c, g := harness(t)
			tm := fixtureTemplate(t, "crossref_polite", "resolve")
			if e := b.Ledger.SetRoute(tm.Query.Provider, false, 334); e != nil {
				t.Fatal(e)
			}
			g.Probe, g.Manual, g.ReviewedContact = true, false, true
			b.Authorize = func(_ Grant, _ Template, r *http.Request) bool {
				if r != nil {
					r.Header.Set("Agent", "fixture-contact@example.invalid")
				}
				return true
			}
			b.Transport = round(func(r *http.Request) (*http.Response, error) {
				res, e := (Fixture{}).RoundTrip(r)
				if e != nil {
					return nil, e
				}
				res.Header.Set("X-Rate-Limit-Interval", "1s")
				res.Header.Set("X-Rate-Limit-Limit", tc.limit)
				res.Header.Set("X-Concurrency-Limit", "1")
				return res, nil
			})
			v := b.Call(t.Context(), grant(tm, g), tm)
			saved, e := b.Ledger.Status()
			if e != nil || saved.Used.Attempts != 1 {
				t.Fatal(v.Coverage.Status, e)
			}
			if tc.wait == 0 {
				if v.Coverage.Status != "invalid" || !saved.Hosts[tm.Host].Blocked {
					t.Fatal("ambiguous rate accepted")
				}
				return
			}
			if v.Coverage.Status != "ok" {
				t.Fatal(v.Coverage.Status)
			}
			a := tm.Admission(g)
			a.Run = "next"
			c.t = c.t.Add(time.Duration(tc.wait-1) * time.Millisecond)
			a.Start = c.t
			if _, e = b.Ledger.Reserve(a); e == nil {
				t.Fatal("started before observed limit")
			}
			c.t = c.t.Add(time.Millisecond)
			if _, e = b.Ledger.Reserve(a); e != nil {
				t.Fatal("valid start rejected", e)
			}
		})
	}
}
