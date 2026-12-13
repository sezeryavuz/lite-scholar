package policy

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOperatorAndPreferenceLayers(t *testing.T) {
	l, c, a := testLedger(t)
	a.Route = "crossref"
	a.Host = "api.crossref.org"
	a.Manual = true
	a.Interval = time.Second
	a.Bytes = 1024
	b := Bound{Routes: map[string]Rule{a.Route: {Bytes: 512, SpacingMS: 1200, Daily: 2}}}
	if l.SetOperator(b) != nil || l.SetRoute(a.Route, false, 334) != nil {
		t.Fatal("policy")
	}
	lease, e := l.Reserve(a)
	if e != nil || lease.Bytes != 512 {
		t.Fatal(e)
	}
	if e = l.Settle(lease.ID, Result{Bytes: 20, Status: "ok"}); e != nil {
		t.Fatal(e)
	}
	c.t = c.t.Add(time.Second)
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("stricter cadence lost")
	}
	if l.SetRoute(a.Route, false, 5000) != nil {
		t.Fatal("user pace")
	}
	c.t = c.t.Add(2 * time.Second)
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("mid-run pace increase ignored")
	}
	if l.SetRoute(a.Route, true, 0) != nil {
		t.Fatal("disable")
	}
	c.t = c.t.Add(3 * time.Second)
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("disabled")
	}
	if l.ResetPreferences() != nil {
		t.Fatal("defaults")
	}
	spend(t, l, a)
	c.t = c.t.Add(2 * time.Second)
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("route daily cap")
	}
	status, e := l.Status()
	if e != nil || status.Used.Attempts != 2 || status.Providers[a.Route].Bytes != 532 || status.Used.Bytes != 532 {
		t.Fatal(status, e)
	}
	if e = l.SetOperator(Bound{Routes: map[string]Rule{a.Route: {Disabled: true}}}); e != nil {
		t.Fatal(e)
	}
	l.ResetPreferences()
	if _, e = l.Reserve(a); e == nil {
		t.Fatal("operator restriction removed")
	}
}

func TestMissingLedgerState(t *testing.T) {
	for _, body := range []string{"", "unrecognized"} {
		dir := t.TempDir()
		file := filepath.Join(dir, "admission.sqlite")
		if e := os.WriteFile(file, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		if l, e := Open(dir, time.Now); e == nil {
			l.Close()
			t.Fatal("new allowance")
		}
		got, _ := os.ReadFile(file)
		if string(got) != body {
			t.Fatal("overwritten")
		}
	}
}
func TestCombinedRunPools(t *testing.T) {
	for _, p := range []struct {
		list []string
		n    int
	}{
		{[]string{"crossref", "crossref_polite"}, 8},
		{[]string{"mit", "trt", "nasa", "w3c"}, 3},
		{[]string{"pubmed", "pmc_id", "datacite", "zenodo"}, 9},
	} {
		l, c, a := testLedger(t)
		a.Manual = true
		for i := 0; i < p.n; i++ {
			a.Route = p.list[i%len(p.list)]
			spend(t, l, a)
			c.t = c.t.Add(time.Second)
		}
		a.Route = p.list[p.n%len(p.list)]
		if _, e := l.Reserve(a); e == nil {
			t.Fatal("pool overrun", p.list)
		}
	}
}
