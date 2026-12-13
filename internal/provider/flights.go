// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Flights contains only work currently in progress. No request, reply or
// principal is retained after the sender leaves the broker.
type Flights struct {
	mu     sync.Mutex
	active map[flightKey]*flight
}
type flightKey struct {
	ledger    *policy.Ledger
	partition string
}
type flight struct {
	done     chan struct{}
	sender   string
	waiting  int
	response Response
}
type sharedScope struct {
	flights     *Flights
	owner       string
	coordinator sync.Locker
}
type sharedKey struct{}

// Attach supplies the authenticated principal in addition to fixture identity.
// The coordinator lock must be held during Call. Release it while a joined
// caller waits, so the sender and any revocation can make progress.
func (f *Flights) Attach(ctx context.Context, owner string, coordinator sync.Locker) context.Context {
	return context.WithValue(ctx, sharedKey{}, sharedScope{f, owner, coordinator})
}
func (b *Broker) selectFlight(ctx context.Context, g Grant, t Template) (sharedScope, flightKey) {
	local := sharedScope{flights: &b.local, owner: g.Actor}
	var scenario string
	// Independent, mutable or unknown transports do not share a pool.
	if group, ok := ctx.Value(sharedKey{}).(sharedScope); ok && group.owner != "" && group.flights != nil {
		if fixture, known := b.Transport.(Fixture); known && !g.Probe {
			local = group
			scenario = library.Digest(fixture)
		}
	}
	access := library.Digest([]any{Version, ScopeDigest([]string{t.Query.Provider}, b.Now()), local.owner, g.Actor, g.Project, g.Library, g.Generation, g.Rights, g.Freshness, g.releaseModified, g.feed, g.Manual, g.File, g.expectedHash, g.ReviewedContact, g.Plan, scenario})
	if g.Probe {
		access = library.Digest(g)
	}
	return local, flightKey{b.Ledger, access}
}

func (b *Broker) request(ctx context.Context, g Grant, t Template, fail Response) Response {
	now := b.Now()
	expiry := g.Start.Add(time.Minute)
	if g.Expiry.Before(expiry) {
		expiry = g.Expiry
	}
	if g.Run == "" || g.Start.After(now) || !g.Limits.Valid() || b.Ledger == nil || !b.authorized(ctx, g, t, nil) {
		return fail
	}
	plan := planCache(ctx, g, t, now)
	if plan.mode == "reuse" && plan.valid(now) && b.Ledger.CachedView(t.Admission(g), plan.bytes) == nil && b.authorized(ctx, g, t, nil) && b.Now().Before(expiry) && plan.valid(b.Now()) {
		return plan.hit(t, b.Now())
	}
	scope, key := b.selectFlight(ctx, g, t)
	if plan.cache != nil {
		key.partition = library.Digest([]any{key.partition, plan.key, plan.mode, plan.validator, plan.epoch})
	}
	f := scope.flights
	f.mu.Lock()
	if f.active == nil {
		f.active = map[flightKey]*flight{}
	}
	if pending := f.active[key]; pending != nil {
		pending.waiting++
		f.mu.Unlock()
		if !awaitResponse(ctx, pending.done, scope.coordinator, expiry.Sub(b.Now())) || !b.Now().Before(expiry) || !b.authorized(ctx, g, t, nil) {
			fail.Coverage.Reason = "joined request expired or permission withdrawn"
			return fail
		}
		v := pending.response
		if !g.Probe && len(v.Receipts) > 0 {
			if err := b.Ledger.Share(t.Admission(g), pending.sender, v.Receipts); err != nil {
				fail.Coverage.Status = "partial"
				fail.Coverage.Reason = "shared response outside current allowance"
				return fail
			}
		}
		if !b.Now().Before(expiry) || !b.authorized(ctx, g, t, nil) {
			return fail
		}
		result := v.clone()
		result.Coverage.Shared = len(result.Receipts) > 0
		return result
	}
	one := &flight{done: make(chan struct{}), sender: g.Run, response: fail}
	f.active[key] = one
	f.mu.Unlock()
	var v Response
	defer func() {
		f.mu.Lock()
		if one.waiting > 0 && v.Coverage.Status != "" {
			one.response = v.clone()
		}
		delete(f.active, key)
		close(one.done)
		f.mu.Unlock()
	}()
	v = b.perform(ctx, g, t, plan)
	return v
}

func awaitResponse(ctx context.Context, done <-chan struct{}, locker sync.Locker, d time.Duration) bool {
	if d <= 0 {
		return false
	}
	if locker != nil {
		locker.Unlock()
		defer locker.Lock()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	case <-done:
		return true
	}
}

func copyValue[T any](v *T) *T {
	if v == nil {
		return nil
	}
	value := *v
	return &value
}

// Slices and counters must not be mutable across screens or runs.
func (r Response) clone() Response {
	r.Original = slices.Clone(r.Original)
	r.Receipts = slices.Clone(r.Receipts)
	r.Coverage.Receipts = slices.Clone(r.Coverage.Receipts)
	r.Coverage.Frontier = slices.Clone(r.Coverage.Frontier)
	r.Coverage.Selection = slices.Clone(r.Coverage.Selection)
	r.Coverage.PMC = copyValue(r.Coverage.PMC)
	r.Coverage.Feed = copyValue(r.Coverage.Feed)
	r.Coverage.FeedKeys = slices.Clone(r.Coverage.FeedKeys)
	r.Coverage.CatalogRecords = slices.Clone(r.Coverage.CatalogRecords)
	r.Coverage.Total = copyValue(r.Coverage.Total)
	r.Page.Total = copyValue(r.Page.Total)
	r.Page.Locations = copyValue(r.Page.Locations)
	if r.Page.Locations != nil {
		r.Page.Locations.Locations = slices.Clone(r.Page.Locations.Locations)
	}
	r.Page.Text = slices.Clone(r.Page.Text)
	r.Page.Items = slices.Clone(r.Page.Items)
	for i := range r.Page.Items {
		x := &r.Page.Items[i]
		x.Archive = copyValue(x.Archive)
		x.Dataset = copyValue(x.Dataset)
		if x.Dataset != nil {
			x.Dataset.Tags = slices.Clone(x.Dataset.Tags)
		}
		x.Work = x.Work.clone()
		x.Crossref = x.Crossref.clone()
		x.HN = copyValue(x.HN)
		x.Feed = copyValue(x.Feed)
		x.Repository = copyValue(x.Repository)
		x.Post = copyValue(x.Post)
		x.Project = copyValue(x.Project)
		x.Product = x.Product.clone()
		x.Deposit = x.Deposit.clone()
		x.Life = copyValue(x.Life)
		x.Index = copyValue(x.Index)
		x.Citation = copyValue(x.Citation)
		if c := x.Citation; c != nil {
			c.Authors = slices.Clone(c.Authors)
			c.Types = slices.Clone(c.Types)
			c.Languages = slices.Clone(c.Languages)
		}
		x.Preprint = copyValue(x.Preprint)
		if p := x.Preprint; p != nil {
			p.Authors = slices.Clone(p.Authors)
			p.Categories = slices.Clone(p.Categories)
		}
		x.Serials = slices.Clone(x.Serials)
		x.OtherTitles = slices.Clone(x.OtherTitles)
		x.Kids = slices.Clone(x.Kids)
		x.References = slices.Clone(x.References)
		x.Related = slices.Clone(x.Related)
	}
	return r
}
