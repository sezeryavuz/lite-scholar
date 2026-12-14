// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestExpiredPolicyAndShorterGrant(t *testing.T) {
	tm := fixtureTemplate(t, "crossref", "resolve")
	t.Run("expired profile", func(t *testing.T) {
		b, c, g := harness(t)
		c.t = time.Date(2027, 3, 13, 0, 0, 0, 0, time.UTC)
		g.Start = c.t
		g.Expiry = c.t.Add(time.Minute)
		b.Transport = round(func(*http.Request) (*http.Response, error) { t.Error("expired dispatch"); return nil, context.Canceled })
		v := b.Call(t.Context(), grant(tm, g), tm)
		if v.Coverage.Status != "denied" || v.Coverage.Attempts != 0 || v.Coverage.Checkpoint != "unchanged" {
			t.Error("expired policy", v.Coverage)
		}
	})
	t.Run("last response beyond grant", func(t *testing.T) {
		b, c, g := harness(t)
		g.Expiry = c.t.Add(8 * time.Second)
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			c.t = c.t.Add(9 * time.Second)
			return (Fixture{}).RoundTrip(r)
		})
		v := b.Call(t.Context(), grant(tm, g), tm)
		if v.Coverage.Status != "cancelled" || len(v.Page.Items) > 0 {
			t.Error("expired metadata delivered")
		}
	})
	t.Run("short file grant", func(t *testing.T) {
		b, c, g := harness(t)
		file := fixtureTemplate(t, "pmc_cloud", "pdf")
		g.Expiry = c.t.Add(7 * time.Second)
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			if end, ok := r.Context().Deadline(); !ok || time.Until(end) > 7*time.Second {
				t.Error("response lease exceeds consent")
			}
			c.t = c.t.Add(8 * time.Second)
			return (Fixture{}).RoundTrip(r)
		})
		v := b.Call(t.Context(), grant(file, g), file)
		if v.Coverage.Status != "cancelled" || len(v.Original) > 0 {
			t.Error("expired file delivered")
		}
		st, _ := b.Ledger.Status()
		if st.Used.Files != 1 {
			t.Error("slot refunded")
		}
	})
}

func TestCreditHeaderSyntax(t *testing.T) {
	for _, s := range []string{".", "0.0010extra", "1.0000.1", "-0.01", "NaN", "1e9", " 0.1"} {
		if _, ok := credits(s); ok {
			t.Errorf("invalid balance accepted %q", s)
		}
	}
	for raw, want := range map[string]int{"0": 0, "0.0034": 34, "0.034": 340, "0.00349": 34, "0.0500": 500} {
		if v, ok := credits(raw); !ok || v != want {
			t.Fatal(raw, v, ok)
		}
	}
}

func TestPriceDriftAndFailedProbe(t *testing.T) {
	for _, header := range []struct {
		balance, cost string
		delta         int
	}{
		{"0.05", "0.0011", 11}, {"0.0000junk", "0.0010", 10}, {"0.01", "0.001001", 10},
	} {
		b, c, g := harness(t)
		tm := fixtureTemplate(t, "openalex", "search")
		pre := fixtureTemplate(t, "openalex", "resolve")
		if b.Call(t.Context(), grant(pre, g), pre).Coverage.Status != "ok" {
			t.Fatal("price discovery")
		}
		c.t = c.t.Add(time.Second)
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			res, err := (Fixture{}).RoundTrip(r)
			res.Header.Set("X-RateLimit-Remaining-USD", header.balance)
			res.Header.Set("X-RateLimit-Cost-USD", header.cost)
			return res, err
		})
		v := b.Call(t.Context(), grant(tm, g), tm)
		state, err := b.Ledger.Status()
		if err != nil || v.Coverage.Status != "invalid" || v.Coverage.Credits != header.delta || state.Used.Credits != header.delta || !state.Hosts[tm.Host].Blocked || state.Hosts[tm.Host].Remaining != nil || len(v.Page.Items) != 0 {
			t.Fatalf("drift admitted %#v", header)
		}
		c.t = c.t.Add(time.Second)
		g.Probe = true
		g.Run = "new-probe"
		b.Transport = Fixture{Failures: map[string]int{tm.Host: 304}}
		v = b.Call(t.Context(), grant(pre, g), pre)
		state, _ = b.Ledger.Status()
		if v.Coverage.Status != "partial" || !state.Hosts[tm.Host].Blocked {
			t.Fatal("stale response lifted pause")
		}
	}
}

func TestRateHintIntersections(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "resolve")
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		res, err := (Fixture{Failures: map[string]int{tm.Host: 429}}).RoundTrip(r)
		res.Header.Set("Retry-After", c.t.Add(45*time.Second).Format(http.TimeFormat))
		res.Header.Set("X-Rate-Limit-Interval", "140s")
		res.Header.Set("X-Rate-Limit-Limit", "0")
		res.Header.Set("X-RateLimit-Reset", "100")
		return res, err
	})
	v := b.Call(t.Context(), grant(tm, g), tm)
	state, _ := b.Ledger.Status()
	if v.Coverage.Attempts != 1 || v.Coverage.Status != "throttled" || state.Hosts[tm.Host].Pause != g.Start.Add(140*time.Second).UnixMilli() {
		t.Fatal(v.Coverage)
	}
	now := c.t
	if !retryAfter(now, now.Add(90*time.Second).Format(http.TimeFormat)).Equal(now.Add(90*time.Second)) || retryAfter(now, "unknown").Sub(now) < time.Minute {
		t.Fatal("date or fallback")
	}
}
