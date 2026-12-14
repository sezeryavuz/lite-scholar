// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type Node = library.ThreadNode
type Thread struct {
	Starts, Omitted, Filtered int
	Removed, Excluded, Routes []string
	Coverage                  library.Coverage
	Items                     []Record
	Pending                   []Node
	Visited                   map[string]bool
	Parents                   map[string]string
}

func threadLimit(recent bool) int {
	if recent {
		return 13 // one list plus at most twelve item requests
	}
	return 16
}

func (x *Thread) skip(id string) {
	if slices.Contains(x.Excluded, id) {
		return
	}
	if len(x.Excluded) >= 256 {
		x.Omitted++
		return
	}
	x.Excluded = append(x.Excluded, id)
}
func (x *Thread) enqueue(n Node) {
	if x.Visited[n.ID] || slices.Contains(x.Excluded, n.ID) {
		return
	}
	for _, old := range x.Pending {
		if old.ID == n.ID {
			return
		}
	}
	if n.Depth > 4 || len(x.Pending) >= 256 {
		x.skip(n.ID)
		return
	}
	x.Pending = append(x.Pending, n)
}

// Validate a returned edge in both directions. A bad pointer cannot turn
// one topic into a new request for an unrelated branch.
func (x Thread) agrees(n Node, r Record) bool {
	if r.ID != n.ID || n.Parent != "" && r.Parent != n.Parent || n.Child != "" && !slices.Contains(r.Kids, n.Child) {
		return false
	}
	id := r.Parent
	for i := 0; id != ""; i++ {
		if i >= 16 || id == r.ID {
			return false
		}
		id = x.Parents[id]
	}
	for _, child := range r.Kids {
		if known, seen := x.Parents[child]; seen && known != r.ID {
			return false
		}
		for _, queued := range x.Pending {
			if queued.ID == child && queued.Parent != "" && queued.Parent != r.ID {
				return false
			}
		}
	}
	return true
}

func (b *Broker) Context(ctx context.Context, g Grant, prior Thread, recent bool, terms string) Thread {
	x := prior
	x.Routes = slices.Clone(prior.Routes)
	x.Visited, x.Parents = maps.Clone(prior.Visited), maps.Clone(prior.Parents)
	x.Items, x.Pending = slices.Clone(prior.Items), slices.Clone(prior.Pending)
	x.Removed, x.Excluded = slices.Clone(prior.Removed), slices.Clone(prior.Excluded)
	if x.Visited == nil {
		x.Visited = map[string]bool{}
	}
	if x.Parents == nil {
		x.Parents = map[string]string{}
	}
	cap := threadLimit(recent)
	if b.contextLimit > 0 {
		cap = min(cap, b.contextLimit)
	}
	c := library.Coverage{Source: "hn_official", Status: "ok", From: prior.Coverage.From, To: prior.Coverage.To}
	reason := ""
	if recent {
		reason = "recent sample only · no historic comments"
	}
	if x.Starts < 0 || x.Starts > cap || x.Starts < len(x.Visited) || recent && len(x.Pending) > 12 {
		c.Status, c.Reason = "denied", "invalid context checkpoint"
		x.Coverage = c
		return x
	}
	// The ledger controls the minute, host, retries, bytes and remaining
	// day. This independent limit lasts across explicitly resumed minutes.
	// Connected plans may have spent attempts on other routes already.
	// Keep the run ceiling intact and enforce the smaller thread limit here.
	if b.contextLimit == 0 {
		g.Limits.Attempts = min(g.Limits.Attempts, cap-x.Starts)
	}
	take := func(t Template) Response {
		route := b
		if d, ok := b.Transport.(dispatch); ok {
			d.t = t
			route = &Broker{Ledger: b.Ledger, Now: b.Now, Wait: b.Wait, Authorize: b.Authorize, Transport: d}
		}
		v := route.Call(ctx, grant(t, g), t)
		c.Receipts = append(c.Receipts, v.Receipts...)
		c.Shared = c.Shared || v.Coverage.Shared
		c.Attempts += v.Coverage.Attempts
		c.Bytes += v.Coverage.Bytes
		starts := v.Coverage.Attempts
		if v.Coverage.Shared && starts == 0 {
			// Joined traffic has its own ledger receipt. It still used one of
			// the bounded item's slots in this view.
			starts = 1
			g.Limits.Attempts--
		}
		x.Starts += starts
		for range starts {
			x.Routes = append(x.Routes, t.URL())
		}
		return v
	}
	if recent && x.Starts < cap && len(x.Visited) == 0 && len(x.Pending) == 0 {
		if g.Limits.Attempts <= 0 {
			c.Status, c.Reason = "partial", "no starts available for recent sample"
			x.Coverage = c
			return x
		}
		v := take(mustTemplate(Query{Provider: "hn_official", Op: "recent"}))
		if v.Coverage.Status != "ok" {
			c.Status = "partial"
			c.Reason = reason + " · " + v.Coverage.Reason
			x.Coverage = c
			return x
		}
		for i, item := range v.Page.Items {
			if i < 12 {
				x.enqueue(Node{ID: item.ID})
			} else {
				x.Omitted++
			}
		}
	}
	for len(x.Pending) > 0 {
		n := x.Pending[0]
		if x.Visited[n.ID] {
			x.Pending = x.Pending[1:]
			continue
		}
		if n.Depth < 0 || n.Depth > 4 || x.Starts >= cap {
			x.skip(n.ID)
			x.Pending = x.Pending[1:]
			continue
		}
		if c.Attempts >= g.Limits.Attempts {
			reason += " · approved starts exhausted for this minute"
			break
		}
		t, e := Translate(Query{Provider: "hn_official", Op: "item", ID: n.ID})
		if e != nil {
			reason += " · invalid item reference"
			x.skip(n.ID)
			x.Pending = x.Pending[1:]
			continue
		}
		v := take(t)
		if len(v.Page.Items) != 1 {
			c.Status = "partial"
			reason += " · " + v.Coverage.Reason
			break
		}
		item := v.Page.Items[0]
		x.Visited[n.ID] = true
		x.Pending = x.Pending[1:]
		if item.Status == "deleted" || item.Status == "absent" {
			x.Removed = append(x.Removed, n.ID)
			continue
		}
		if v.Coverage.Status != "ok" || !x.agrees(n, item) || recent && item.Type != "story" {
			x.skip(n.ID)
			reason += " · unconfirmed item or parent"
			continue
		}
		x.Parents[item.ID] = item.Parent
		if c.From == "" || item.Date < c.From {
			c.From = item.Date
		}
		if item.Date > c.To {
			c.To = item.Date
		}
		if !recent || strings.Contains(strings.ToLower(item.Title+" "+item.External), strings.ToLower(terms)) {
			x.Items = append(x.Items, item)
		} else {
			x.Filtered++
		}
		if !recent {
			if item.Parent != "" {
				x.enqueue(Node{ID: item.Parent, Depth: n.Depth + 1, Child: item.ID})
			}
			for i, child := range item.Kids {
				if i >= 100 {
					x.skip(child)
					continue
				}
				x.enqueue(Node{ID: child, Depth: n.Depth + 1, Parent: item.ID})
			}
		}
	}
	if x.Starts >= cap && len(x.Pending) > 0 {
		for _, n := range x.Pending {
			if !x.Visited[n.ID] {
				x.skip(n.ID)
			}
		}
		x.Pending = nil
	}
	for _, n := range x.Pending {
		if !x.Visited[n.ID] {
			c.Frontier = append(c.Frontier, n.ID)
		}
	}
	c.Frontier = append(c.Frontier, x.Excluded...)
	if len(x.Removed) > 0 {
		c.Status = "partial"
		reason += " · removed or absent item"
	}
	if len(c.Frontier) > 0 || x.Omitted > 0 {
		c.Status = "partial"
		if x.Starts >= cap {
			reason += " · structural limit reached"
		}
		reason += fmt.Sprintf(" · %d unvisited or unverified", len(c.Frontier)+x.Omitted)
	}
	c.Observed = len(x.Items) - len(prior.Items)
	c.Reason = strings.TrimPrefix(reason, " · ")
	x.Coverage = c
	return x
}
