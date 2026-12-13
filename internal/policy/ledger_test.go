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
	c := &clock{time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	l, e := Open(t.TempDir(), c.now)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(l.Close)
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
