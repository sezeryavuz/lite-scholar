// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func queued(t *testing.T, f *Flights, n int) {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for {
		f.mu.Lock()
		joined := 0
		for _, v := range f.active {
			joined += v.waiting
		}
		f.mu.Unlock()
		if joined == n {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("expected %d waiting, got %d", n, joined)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSeparateRunsOneInstallationDebit(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "search")
	g = grant(tm, g)
	g.Limits.Attempts = 1
	ready, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var starts atomic.Int32
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		if starts.Add(1) == 1 {
			close(ready)
			<-release
		}
		return Fixture{}.RoundTrip(r)
	})
	// Twenty independently bounded runs request one page.
	var all [20]Response
	var wg sync.WaitGroup
	for i := range all {
		v := g
		v.Run = fmt.Sprintf("consumer-%d", i)
		wg.Go(func() { all[i] = b.Call(t.Context(), v, tm) })
		if i == 0 {
			<-ready
		}
	}
	extras := make([]Response, 3)
	for i := range extras {
		v := g
		v.Run = fmt.Sprintf("smaller-%d", i)
		switch i {
		case 0:
			v.Limits.Attempts = 0
		case 1:
			v.Limits.Bytes = 1
		case 2:
			v.Limits.Daily = 0
		}
		wg.Go(func() { extras[i] = b.Call(t.Context(), v, tm) })
	}
	queued(t, &b.local, 22)
	close(release)
	wg.Wait()
	state, e := b.Ledger.Status()
	if e != nil || starts.Load() != 1 || state.Used.Attempts != 1 || state.Used.Bytes <= 1 {
		t.Fatal(state.Used, e)
	}
	for i, v := range all {
		if v.Coverage.Status != "ok" || len(v.Receipts) != 1 || v.Receipts[0] != all[0].Receipts[0] || v.Coverage.Shared != (i > 0) || len(v.Page.Items) < 1 {
			t.Fatal(i, v.Coverage.Status, v.Coverage.Reason)
		}
	}
	for i, v := range extras {
		if v.Coverage.Status != "partial" || len(v.Page.Items) != 0 || len(v.Original) != 0 || len(v.Receipts) != 0 {
			t.Fatal("bypassed view limit", i)
		}
	}
	all[0].Page.Items[0].Title = "modified"
	all[1].Receipts[0] = "changed"
	if all[1].Page.Items[0].Title == "modified" || all[0].Receipts[0] == "changed" || all[2].Receipts[0] == "changed" {
		t.Fatal("mutable reply shared")
	}
	c.t = c.t.Add(time.Second)
	for i := range all {
		v := g
		v.Run = fmt.Sprintf("consumer-%d", i)
		r := b.Call(t.Context(), v, tm)
		if r.Coverage.Status != "partial" || r.Coverage.Reason != "run limit" {
			t.Fatal("second dispatch", i, r.Coverage.Status, r.Coverage.Reason)
		}
	}
	if starts.Load() != 1 {
		t.Fatal("per-run allowance bypassed")
	}
}

func TestIndependentCoordinators(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "resolve")
	g = grant(tm, g)
	pool := &Flights{}
	var lock sync.Mutex
	ctx := pool.Attach(t.Context(), "one", &lock)
	g.Rights = "edition-permission"
	g.Freshness = "refresh"
	second := &Broker{Ledger: b.Ledger, Now: c.now, Wait: c.advance, Transport: Fixture{}, Authorize: b.Authorize}
	_, key := b.selectFlight(ctx, g, tm)
	alternate := g
	alternate.Start = c.t.Add(-time.Second)
	alternate.Run = "another"
	_, next := second.selectFlight(ctx, alternate, tm)
	if next != key {
		t.Fatal("independent run same authorization")
	}
	variants := []Grant{g, g, g, g, g, g, g}
	variants[0].Actor = "other"
	variants[1].Library = "other"
	variants[2].Project = "other"
	variants[3].Generation = "other"
	variants[4].Rights = "other"
	variants[5].Freshness = "other"
	variants[6].Manual = !g.Manual
	for i, x := range variants {
		if _, v := second.selectFlight(ctx, x, tm); v == key {
			t.Fatal("partition", i)
		}
	}
	if _, v := second.selectFlight(pool.Attach(t.Context(), "two", &lock), g, tm); v == key {
		t.Fatal("owner")
	}
	second.Transport = Fixture{Refresh: true}
	if _, v := second.selectFlight(ctx, g, tm); v == key {
		t.Fatal("fixture state")
	}
	second.Transport = Fixture{}
	ready, release := make(chan struct{}), make(chan struct{})
	b.Authorize = func(_ Grant, _ Template, r *http.Request) bool {
		if r != nil {
			lock.Unlock()
			close(ready)
			<-release
			lock.Lock()
		}
		return true
	}
	request := func(client *Broker, who Grant) <-chan Response {
		result := make(chan Response, 1)
		go func() { lock.Lock(); defer lock.Unlock(); result <- client.Call(ctx, who, tm) }()
		return result
	}
	one := request(b, g)
	<-ready
	other := request(second, alternate)
	queued(t, pool, 1)
	close(release)
	var id string
	for _, res := range []<-chan Response{one, other} {
		select {
		case v := <-res:
			if len(v.Receipts) != 1 || id != "" && v.Receipts[0] != id {
				t.Fatal("wrong shared response", v.Coverage.Reason)
			}
			id = v.Receipts[0]
		case <-time.After(2 * time.Second):
			t.Fatal("coordinator lock blocked dispatch")
		}
	}
}

func TestJoinExpiryAndFileConsent(t *testing.T) {
	b, c, g := harness(t)
	var elapsed atomic.Int64
	current := func() time.Time { return g.Start.Add(time.Duration(elapsed.Load())) }
	b.Now = current
	b.Ledger.Now = current
	tm := fixtureTemplate(t, "pmc", "jats")
	g = grant(tm, g)
	ready, release := make(chan struct{}), make(chan struct{})
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		close(ready)
		<-release
		return Fixture{}.RoundTrip(r)
	})
	start := func(ctx context.Context, id string, adjust func(*Grant)) <-chan Response {
		v := g
		v.Run = id
		if adjust != nil {
			adjust(&v)
		}
		results := make(chan Response, 1)
		go func() { results <- b.Call(ctx, v, tm) }()
		return results
	}
	ctx := t.Context()
	one := start(ctx, "first", nil)
	<-ready
	failed := <-start(ctx, "unsigned", func(v *Grant) { v.File = false })
	if failed.Coverage.Status != "denied" || len(failed.Original) != 0 {
		t.Fatal("unconfirmed download")
	}
	other := start(ctx, "second", nil)
	expired := start(ctx, "expired", func(v *Grant) { v.Expiry = c.t.Add(3 * time.Second) })
	small := start(ctx, "smaller", func(v *Grant) { v.Limits.FileBytes = 1 })
	cancelCtx, cancel := context.WithCancel(ctx)
	stop := start(cancelCtx, "cancelled", nil)
	queued(t, &b.local, 4)
	cancel()
	if v := <-stop; len(v.Original) != 0 || v.Coverage.Status != "denied" {
		t.Fatal("revoked file")
	}
	elapsed.Store(int64(4 * time.Second))
	close(release)
	leader, joined := <-one, <-other
	if len(leader.Original) == 0 || len(joined.Original) != len(leader.Original) || !joined.Coverage.Shared {
		t.Fatal("missing download", leader.Coverage.Status, joined.Coverage.Status)
	}
	if len((<-expired).Original) != 0 || len((<-small).Original) != 0 {
		t.Fatal("deadline or allowance ignored")
	}
	leader.Original[0] ^= 1
	if leader.Original[0] == joined.Original[0] {
		t.Fatal("shared mutable attachment")
	}
	state, e := b.Ledger.Status()
	if e != nil || state.Used.Files != 1 || state.Used.FileBytes != len(leader.Original) || state.Used.Attempts != 0 {
		t.Fatal(state.Used, e)
	}
}

func TestJoinReferencesEveryRetry(t *testing.T) {
	b, c, g := harness(t)
	tm := fixtureTemplate(t, "crossref", "resolve")
	g = grant(tm, g)
	var starts int
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		starts++
		if starts < 3 {
			return nil, context.DeadlineExceeded
		}
		return Fixture{}.RoundTrip(r)
	})
	v := b.Call(t.Context(), g, tm)
	if len(v.Receipts) != 3 || v.Coverage.Status != "ok" {
		t.Fatal(v.Coverage)
	}
	other := g
	other.Run = "joined"
	other.Limits.Attempts = 2
	if e := b.Ledger.Share(tm.Admission(other), g.Run, v.Receipts); e == nil {
		t.Fatal("missing retry debit")
	}
	other.Limits.Attempts = 3
	for range 2 {
		if e := b.Ledger.Share(tm.Admission(other), g.Run, v.Receipts); e != nil {
			t.Fatal("non-atomic join", e)
		}
	}
	if b.Ledger.Share(tm.Admission(other), g.Run, []string{"missing"}) == nil {
		t.Fatal("unknown receipt")
	}
	a := tm.Admission(other)
	a.Route = "crossref_polite"
	if b.Ledger.Share(a, g.Run, v.Receipts) == nil {
		t.Fatal("wrong route")
	}
	c.t = c.t.Add(time.Second)
	if _, e := b.Ledger.Reserve(tm.Admission(other)); e == nil {
		t.Fatal("join allowance restored")
	}
	if s, e := b.Ledger.Status(); e != nil || s.Used.Attempts != 3 || s.Used.Bytes != v.Coverage.Bytes {
		t.Fatal(s.Used, e)
	}
	if b.Ledger.SetOperator(policy.Bound{Routes: map[string]policy.Rule{tm.Query.Provider: {Disabled: true}}}) != nil || b.Ledger.Share(tm.Admission(other), g.Run, v.Receipts) == nil {
		t.Fatal("disabled source")
	}
}
