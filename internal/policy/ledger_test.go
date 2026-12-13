package policy

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }
func testLedger(t *testing.T) (*Ledger, *clock, Request) {
	l, c, a := openClock(t, t.TempDir())
	t.Cleanup(l.Close)
	return l, c, a
}
func openClock(t *testing.T, root string) (*Ledger, *clock, Request) {
	t.Helper()
	c := &clock{time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	l, e := Open(root, c.now)
	if e != nil {
		t.Fatal(e)
	}
	return l, c, Request{Host: "example.org", Route: "sample", Run: "run", Max: Default(), RouteCap: 48, Start: c.t, Bytes: MiB / 4, Interval: time.Second, Free: true}
}
func spend(t *testing.T, l *Ledger, a Request) {
	t.Helper()
	v, e := l.Reserve(a)
	if e != nil {
		t.Fatal(a, e)
	}
	if e = l.Settle(v.ID, Result{Status: "ok", Bytes: v.Bytes}); e != nil {
		t.Fatal(e)
	}
}
func TestReserve(t *testing.T) {
	l, c, a := testLedger(t)
	for i := 0; i < 3; i++ {
		a.Run = fmt.Sprint(i)
		a.Start = c.t
		if i == 2 {
			if _, e := l.Reserve(a); e == nil {
				t.Fatal("manual reserve")
			}
			a.Manual = true
		}
		for j := 0; j < 48; j++ {
			spend(t, l, a)
			c.t = c.t.Add(time.Second)
		}
		if _, e := l.Reserve(a); e == nil {
			t.Fatal("run limit")
		}
	}
	a.Run = "4"
	a.Start = c.t
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("day limit")
	}
	v, e := l.Status()
	if e != nil || v.Used.Auto != 96 || v.Used.AutoBytes != 24*MiB || v.Used.Bytes != 36*MiB || v.Used.Attempts != 144 {
		t.Fatal(v, e)
	}
	a.File = true
	a.Confirmed = true
	a.Bytes = 25 * MiB
	for i := 0; i < 2; i++ {
		a.Run = fmt.Sprint("file", i)
		a.Start = c.t
		spend(t, l, a)
		c.t = c.t.Add(time.Second)
	}
	a.Run = "third"
	a.Start = c.t
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("download slots")
	}
}
func TestPreferences(t *testing.T) {
	l, c, a := testLedger(t)
	a.Manual = true
	for i := 0; i < 40; i++ {
		spend(t, l, a)
		c.t = c.t.Add(time.Second)
	}
	p := Default()
	p.Attempts = 38
	l.Set(p)
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("lowered")
	}
	l.Set(Default())
	for i := 0; i < 8; i++ {
		spend(t, l, a)
		c.t = c.t.Add(time.Second)
	}
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("raised")
	}
	c.t = c.t.Add(-time.Minute)
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("rollback")
	}
}
func TestCredit(t *testing.T) {
	l, c, a := testLedger(t)
	a.Credits = 10
	if _, e := l.Reserve(a); e == nil {
		t.Fatal("unknown")
	}
	a.Credits = 0
	v, e := l.Reserve(a)
	if e != nil {
		t.Fatal(e)
	}
	n := 34
	l.Settle(v.ID, Result{Remaining: &n, Status: "ok"})
	for i := 0; i < 7; i++ {
		c.t = c.t.Add(time.Second)
		a.Credits = 10
		if i >= 3 {
			a.Credits = 1
		}
		spend(t, l, a)
	}
	c.t = c.t.Add(time.Second)
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("credits")
	}
}
func TestRace(t *testing.T) {
	for _, kind := range []string{"bytes", "slot", "download", "credit"} {
		l, _, a := testLedger(t)
		a.Manual = true
		p := Default()
		switch kind {
		case "bytes":
			p.DailyBytes = 1
			a.Bytes = 1
		case "slot":
			p.Daily = 1
		case "download":
			a.File = true
			a.Confirmed = true
			p.Downloads = 1
		case "credit":
			p.Credits = 1
			a.Credits = 1
			l.change(func(s *state, t time.Time) error {
				for i := 0; i < 20; i++ {
					v := 1
					s.Hosts[fmt.Sprint(i)] = Host{Remaining: &v}
				}
				return nil
			})
		}
		l.Set(p)
		var wg sync.WaitGroup
		var wins atomic.Int32
		for i := 0; i < 20; i++ {
			wg.Go(func() {
				b := a
				b.Host = fmt.Sprint(i)
				b.Run = b.Host
				if _, e := l.Reserve(b); e == nil {
					wins.Add(1)
				}
			})
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatal(kind, wins.Load())
		}
	}
}
func TestOfficialDeadline(t *testing.T) {
	for _, delay := range []int{0, 5, 12} {
		l, c, a := testLedger(t)
		a.Interval = 5 * time.Second
		a.RouteCap = 16
		c.t = c.t.Add(time.Duration(delay) * time.Second)
		count := 0
		for i := 0; i < 16; i++ {
			v, e := l.Reserve(a)
			if e != nil {
				break
			}
			count++
			l.Settle(v.ID, Result{Status: "ok"})
			c.t = c.t.Add(a.Interval)
		}
		if count != Fit(a.Start, a.Start.Add(time.Duration(delay)*time.Second), a.Start, a.Interval, 16) || count > 12 || delay == 5 && count-1 != 10 {
			t.Fatal(delay, count)
		}
	}
}
func TestCrash(t *testing.T) {
	c := &clock{time.Now().UTC().Truncate(time.Hour)}
	d := t.TempDir()
	l, e := Open(d, c.now)
	if e != nil {
		t.Fatal(e)
	}
	a := Request{Host: "test", Start: c.t, Max: Default(), Bytes: 123, Run: "r", Route: "x", RouteCap: 1, Free: true, Interval: time.Second}
	if _, e = l.Reserve(a); e != nil {
		t.Fatal(e)
	}
	l.Close()
	l, e = Open(d, c.now)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	v, e := l.Status()
	if e != nil || v.Used.Bytes != 123 || v.Used.Attempts != 1 {
		t.Fatal(v, e)
	}
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("replayed")
	}
}

func TestUpstreamCountersDoNotRefill(t *testing.T) {
	root := t.TempDir()
	l, c, a := openClock(t, root)
	defer func() {
		if l != nil {
			l.Close()
		}
	}()
	a.Manual = true
	v, e := l.Reserve(a)
	if e != nil {
		t.Fatal(e)
	}
	end := c.t.Add(2 * time.Minute)
	left := 1
	if e = l.Settle(v.ID, Result{Status: "ok", Bytes: 1, RequestsLeft: &left, RequestsReset: end}); e != nil {
		t.Fatal(e)
	}
	c.t = c.t.Add(2 * time.Second)
	snap, estimates, e := l.Quote([]Request{a})
	if e != nil || estimates[0].Starts != 1 || snap.Used.Attempts != 1 {
		t.Fatal("forecast")
	}
	var won atomic.Int32
	var jobs sync.WaitGroup
	for i := range 20 {
		jobs.Add(1)
		go func() {
			defer jobs.Done()
			next := a
			next.Run = fmt.Sprint("other", i)
			if ticket, err := l.Reserve(next); err == nil {
				won.Add(1)
				late := 500
				if err = l.Settle(ticket.ID, Result{Status: "ok", Bytes: 1, RequestsLeft: &late, RequestsReset: end.Add(-time.Minute)}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	jobs.Wait()
	if won.Load() != 1 {
		t.Fatal("remaining request reused")
	}
	l.Close()
	l, e = Open(root, c.now)
	if e != nil {
		t.Fatal(e)
	}
	c.t = end.Add(-time.Second)
	a.Run = "restart"
	a.Start = c.t
	if _, e = l.Reserve(a); e == nil || e.Error() != "upstream requests exhausted" {
		t.Fatal("lost restriction", e)
	}
	st, e := l.Status()
	if e != nil || st.Used.Attempts != 2 || *st.Hosts[a.Host].RequestsLeft != 0 || st.Hosts[a.Host].RequestsReset != end.UnixMilli() {
		t.Fatal("balance drift")
	}
	c.t = end
	spend(t, l, a)
	st, e = l.Status()
	if e != nil || st.Used.Attempts != 3 || st.Hosts[a.Host].RequestsLeft != nil {
		t.Fatal("window rollover")
	}
}

func TestUpstreamLeaseBoundary(t *testing.T) {
	l, c, a := testLedger(t)
	v, e := l.Reserve(a)
	if e != nil {
		t.Fatal(e)
	}
	left := 20
	if e = l.Settle(v.ID, Result{Status: "ok", Bytes: 1, RequestsLeft: &left, RequestsReset: c.t.Add(5 * time.Second)}); e != nil {
		t.Fatal(e)
	}
	c.t = c.t.Add(time.Second)
	if _, e = l.Reserve(a); e == nil || e.Error() != "upstream window boundary" {
		t.Fatal("cross-window lease")
	}
	st, _ := l.Status()
	if st.Used.Attempts != 1 || *st.Hosts[a.Host].RequestsLeft != 20 {
		t.Fatal("debit on rejection")
	}
}
