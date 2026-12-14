// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// WithLimits prevents relaxing an installation preference during the run
// from silently broadening an earlier confirmation.
func (sc Scenario) WithLimits(v policy.Limits) Scenario { sc.limits = &v; return sc }

// OnPage observes the synchronous discovery attempt. Only edition keys go
// to the coordinator. It rechecks rights before returning any title.
func (sc Scenario) OnPage(fn func(library.Coverage, []string)) Scenario {
	sc.arrival = fn
	return sc
}

type searchPass struct {
	validUntil   time.Time
	current      Template
	order, added int
	route, clock string
	observed     map[string]bool
	coverage     []library.Coverage
}

// Run a first pass in the approved order. Give the next opportunity to an
// unrepresented query language, then the routes yielding new families.
// Always retain the lower-yield routes until a real stop condition is met.
func priority(a, b *searchPass, represented map[string]bool) int {
	if d := cmp.Compare(a.current.Query.Page, b.current.Query.Page); d != 0 {
		return d
	}
	if a.current.Query.Page > 0 {
		key := func(p *searchPass) string { return p.current.Query.Language + "/" + p.current.Query.Tag }
		if represented[key(a)] != represented[key(b)] {
			if represented[key(a)] {
				return 1
			}
			return -1
		}
		if d := cmp.Compare(b.added, a.added); d != 0 {
			return d
		}
	}
	return cmp.Compare(a.order, b.order)
}

func (x *simulationState) passes(ctx context.Context, sc Scenario, b *Broker, g Grant, templates []Template) {
	var routes []*searchPass
	for i, t := range templates {
		key, clock := routeKey(t)
		routes = append(routes, &searchPass{current: t, order: i, route: key, clock: clock, observed: map[string]bool{}})
	}
	queue := slices.Clone(routes)
	represented := map[string]bool{}
	families := map[string]bool{}
	for len(queue) > 0 {
		slices.SortStableFunc(queue, func(a, b *searchPass) int { return priority(a, b, represented) })
		p := queue[0]
		queue = queue[1:]
		t := p.current
		q := t.Query
		c := x.page(ctx, sc, b, g, p)
		c.Route, c.Clock = p.route, p.clock
		c.Source, c.Operation, c.Page = q.Provider, q.Op, q.Page+1
		key := library.Digest(t)
		c.Fingerprint = key
		if q.Provider == "oai_demo" && instituteControl(q.Op) && c.Status == "ok" && c.HTTP == 200 && c.Observed == 1 {
			x.checked["oai_demo/"+q.Op] = true
		}
		if q.Provider == "pubmed" && q.Op == "search" {
			x.selectPMIDs(t, c)
		}
		p.added = 0
		var ids []string
		for _, o := range x.run.Observations {
			if o.Route != key {
				continue
			}
			m, e := x.store.Edition(o.Edition)
			if e != nil {
				continue
			}
			p.observed[o.Native] = true
			ids = append(ids, m.ID)
			if m.Language != "" {
				represented[m.Language+"/"+q.Tag] = true
			}
			if !families[m.Work] {
				families[m.Work] = true
				p.added++
			}
		}
		if c.Next != "" {
			c.Checkpoint = "unchanged"
			switch c.Status {
			case "ok":
				next, err := Follow(t, c.Next)
				switch {
				case q.Page >= 3:
					c.Status, c.Reason = "partial", pageStop
				case err != nil:
					c.Status, c.Reason = "partial", "page cap or invalid continuation"
				case q.Page+1 >= sc.pageLimit(q):
					c.Status, c.Reason = "partial", rangeStop
				default:
					// Replaying a chain that already closed needs no new cursor grant.
					if _, saved := x.prior[library.Digest(next)]; saved {
						p.current = next
						queue = append(queue, p)
						break
					}
					until, e := time.Parse(time.RFC3339, c.NextExpiry)
					if e != nil || !until.After(x.now()) {
						c.Status, c.Reason = "partial", "continuation expired · restart the date window"
						break
					}
					p.validUntil = until
					p.current = next
					queue = append(queue, p)
				}
			case "empty":
				c.Status, c.Reason = "partial", "missing page"
			}
		}
		if c.Status != "ok" && c.Status != "empty" {
			c.Checkpoint = "unchanged"
		}
		p.coverage = append(p.coverage, c)
		if sc.arrival != nil {
			sc.arrival(c, ids)
		}
	}
	// The report groups adjacent pages under their original route. Individual
	// start and finish times preserve actual dispatch order.
	for _, p := range routes {
		x.run.Sources = append(x.run.Sources, p.coverage...)
	}
}

func (x *simulationState) page(ctx context.Context, sc Scenario, b *Broker, g Grant, p *searchPass) library.Coverage {
	t := p.current
	id := t.Query.Provider
	now := x.now
	key := library.Digest(t)
	if id == "oai_demo" && !instituteReady(x.checked, t.Query.Op) {
		return library.Coverage{Status: "denied", Reason: "repository identity, policy or collection unconfirmed"}
	}
	if id == "pubmed" && t.Query.Op == "resolve" {
		approved, stop := x.summaryAllowed(t)
		if stop.Status != "" {
			return stop
		}
		t = approved
	}
	if prev, ok := x.prior[key]; ok {
		prev.Attempts, prev.Bytes, prev.Credits = 0, 0, 0
		prev.Preserved = true
		if prev.Status != "partial" {
			prev.Reason = "preserved from " + sc.Base
		}
		prev.Receipts = nil
		return prev
	}
	stop := func(reason string) library.Coverage { return library.Coverage{Status: "denied", Reason: reason} }
	if len(x.run.Observations) >= 600 {
		return stop("observation cap")
	}
	if id == "github" && t.Query.Op == "tag" {
		if _, err := x.selectedRelease(t.Query); err != nil {
			return stop("selected public release unavailable")
		}
	}
	a := grant(t, g)
	if t.Query.Op == "feed" {
		a.feed = x.feedCheck(t)
	}
	if id == "github" && t.Query.Op == "releases" {
		a.releaseModified = x.checkRelease(t)
	}
	if !p.validUntil.IsZero() && p.validUntil.Before(a.Expiry) {
		a.Expiry = p.validUntil
	}
	if t.File {
		if sc.Action != "" {
			return stop("manual expansion cannot transfer files")
		}
		if slices.Contains(sc.Sources, "pmc_id") && !x.checked["pmc_id"] {
			return stop("unresolved version")
		}
		if id == "pmc_cloud" && (!x.checked["pmc_cloud"] || !document.Available()) {
			return stop("location rights or isolated reader missing")
		}
		a.expectedHash = pmcFileApproval(t, sc.ChangedPDF)
		if !a.allowsFile(t) {
			return stop("file outside approved selection")
		}
		x.expectedHash = a.expectedHash
		defer func() { x.expectedHash = "" }()
		if ctx.Err() != nil || !eligible(t, now()) || sc.allowed != nil && !sc.allowed() || sc.LinkedCopy() && !sc.sameSource(x.store) {
			return stop("copy selection expired or changed")
		}
		match, old := fileInLibrary(x.store, t, a.expectedHash)
		if match.action == "withhold" {
			return stop("stored selection withdrawn, conflicting or unavailable")
		}
		if sc.candidate.action != "" && match != sc.candidate {
			return stop("copy selection changed · review again")
		}
		if match.action == "reuse" {
			status, err := b.Ledger.Status()
			if err != nil || status.Operator.Routes[id].Disabled || status.Preferences[id].Disabled {
				return stop("copy operation disabled")
			}
			r, err := x.storedPMC(ctx, t, old, a.expectedHash)
			if err != nil {
				return stop("stored digest failed")
			}
			route := routeFor(id)
			x.lists[route] = append(x.lists[route], library.HitFor(old, "authorized stored file", "", now()))
			x.run.Observations = append(x.run.Observations, observation(t, old, r, 0, now()))
			return library.Coverage{Status: "ok", Reason: "authorized matching digest, no download", Observed: 1}
		}
		release, e := x.store.Reserve(library.Growth{Staging: 25 * library.MiB, Saved: 49 * library.MiB, Journal: 32 * library.MiB, Scratch: 128 * library.MiB})
		if e != nil {
			return stop("insufficient capacity")
		}
		defer release()
		a.Run = library.ID("file")
		a.Start = now()
		a.Expiry = a.Start.Add(time.Minute)
	}
	reply := b.Call(ctx, a, t)
	c := reply.Coverage
	if id == "pmc_id" || id == "pmc_cloud" && t.Query.Op == "locate" {
		return x.archiveReceipt(t, reply, sc.ChangedPDF)
	}
	if id == "hn_official" && t.Query.Op == "item" {
		c.Selection = []string{t.Query.ID}
		x.hnOutage(&c, t)
	}
	if t.Query.Op == "feed" && c.HTTP == 304 {
		return x.reuseFeed(t, c)
	}
	if id == "github" && t.Query.Op == "releases" && c.HTTP == 304 {
		return x.reuseRelease(t, c)
	}
	if id == "oai_demo" && t.Query.Op == "pages" {
		instituteSequence(p.coverage, &c, reply.Page.Items)
	}
	if id == "unpaywall" {
		c.Validator = ""
		if c.Status == "ok" && reply.Page.Locations != nil {
			c.Reason = "location check discarded · no paper or permissions saved"
			if sc.locations != nil && !sc.Scheduled {
				sc.locations(*reply.Page.Locations)
			}
		}
		return c
	}
	if c.Status == "ok" || c.Status == "empty" {
		c.Checkpoint = "sample only"
		for _, item := range reply.Page.Items {
			if p.observed[item.ID] {
				c.Status, c.Reason = "partial", "repeated item or shifting page"
				break
			}
			p.observed[item.ID] = true
		}
	}
	if c.Status == "ok" || c.Status == "empty" || c.Status == "partial" || c.Status == "truncated" {
		if err := x.keepContext(ctx, t, reply); err != nil {
			c.Status, c.Reason = "partial", "local import, rights or reader failure"
			if err == library.Capacity {
				c.Reason = "capacity or observation cap"
			}
		}
	}
	if t.Query.Op == "feed" {
		sealFeed(t, &c, x.run.Observations)
	}
	return c
}
