// SPDX-License-Identifier: Apache-2.0
package policy

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"testing"
	"time"
)

func TestForecastUsesRealAdmission(t *testing.T) {
	l, c, a := testLedger(t)
	a.Route = "hn_official"
	a.RouteCap = 16
	a.Interval = 5 * time.Second
	a.Bytes = MiB
	a.Manual = true
	check := func(starts int, reason string) Forecast {
		t.Helper()
		before, e := l.Status()
		if e != nil {
			t.Fatal(e)
		}
		var receipts int
		if l.db.QueryRow("select count(*) from receipts").Scan(&receipts) != nil {
			t.Fatal("receipts")
		}
		status, estimates, e := l.Quote([]Request{a, a})
		after, err := l.Status()
		var n int
		if e != nil || err != nil || library.Digest(before) != library.Digest(after) || library.Digest(status) != library.Digest(before) || l.db.QueryRow("select count(*) from receipts").Scan(&n) != nil || n != receipts {
			t.Fatal("quote spent capacity", e, err)
		}
		if len(estimates) != 2 || estimates[0] != estimates[1] || estimates[0].Starts != starts || estimates[0].Stop != reason {
			t.Fatal(starts, reason, estimates)
		}
		return estimates[0]
	}
	f := check(12, "deadline")
	if f.Last != c.now().Add(55*time.Second).Format(time.RFC3339) || f.Earliest != c.now().Format(time.RFC3339) {
		t.Fatal("boundary", f)
	}
	spend(t, l, a)
	f = check(11, "deadline")
	if f.Earliest != c.now().Add(5*time.Second).Format(time.RFC3339) {
		t.Fatal("early start")
	}
	if l.SetRoute(a.Route, false, 8000) != nil {
		t.Fatal("spacing")
	}
	f = check(6, "deadline")
	if f.Spacing != 8000 {
		t.Fatal("effective rate")
	}
	if l.SetOperator(Bound{Routes: map[string]Rule{a.Route: {Daily: 4, Bytes: 32 << 10}}}) != nil {
		t.Fatal("rule")
	}
	f = check(3, "provider day")
	if f.Bytes != 32<<10 {
		t.Fatal("effective byte cap")
	}
	if l.SetRoute(a.Route, true, 0) != nil {
		t.Fatal("disable")
	}
	check(0, "source disabled")
	if l.SetRoute(a.Route, false, 0) != nil || l.SetOperator(Bound{}) != nil {
		t.Fatal("restore")
	}
	a.Credits = 10
	check(0, "included balance")
	a.Credits = 0
	c.t = time.Date(2026, 12, 10, 23, 59, 49, 0, time.UTC)
	check(2, "deadline")
	c.t = c.t.Add(8 * time.Second)
	check(0, "deadline")
}

func TestForecastPreservesManualCapacity(t *testing.T) {
	l, _, a := testLedger(t)
	p := Default()
	p.Daily = 50
	if l.Set(p) != nil {
		t.Fatal("lower limit")
	}
	auto := a
	manual := a
	manual.Manual = true
	file := manual
	file.File = true
	file.Confirmed = true
	file.Bytes = 25 * MiB
	probe := auto
	probe.Probe = true
	_, v, e := l.Quote([]Request{auto, manual, file, probe})
	if e != nil || len(v) != 4 || v[0].Starts != 2 || v[1].Starts != 48 || v[2].Starts != 1 || v[3].Starts != 1 {
		t.Fatal(v, e)
	}
	file.Bytes++
	_, v, e = l.Quote([]Request{file})
	if e != nil || v[0].Starts != 0 || v[0].Stop != "file limit" {
		t.Fatal("oversized file", v, e)
	}
}
