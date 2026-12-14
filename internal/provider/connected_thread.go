// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/http"
)

// Only the root can be specified by a caller. Subsequent item numbers
// come from the validated tree or the bounded official recent list.
func (e Execution) contextItems(ctx context.Context, x *simulationState, b *Broker, g Grant, t Template, old *library.ThreadState, limit int, q library.Question) error {
	a := t.Query
	recent := a.Op == "recent"
	var prev Thread
	if old != nil {
		if old.Root != a.ID || old.Mode != a.Op {
			return library.Conflict
		}
		prev = Thread{Routes: old.Routes, Starts: old.Starts, Parents: old.Parents, Excluded: old.Excluded, Removed: old.Removed, Filtered: old.Filtered, Visited: old.Visited, Pending: old.Pending, Omitted: old.Omitted}
		prev.Coverage.From, prev.Coverage.To = old.From, old.To
	} else if !recent {
		prev.Pending = []Node{{ID: a.ID}}
	}
	b.contextLimit = limit + 1
	b.Authorize = func(arg Grant, sub Template, r *http.Request) bool {
		return arg.Plan == library.Digest(sub) && sub.Host == t.Host && sub.Query.Provider == "hn_official" && (sub.Query.Op == "item" || recent && sub.Query.Op == "recent") && e.Connections.Allows("hn_official", sub.Query.Op, b.Now())
	}
	result := b.Context(ctx, g, prev, recent, q.Query)
	if e.Progress != nil {
		e.Progress()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c := result.Coverage
	c.Operation, c.Route, c.Fingerprint = a.Op, "hn_official/"+a.Op, library.Digest(t)
	if recent {
		c.Status = "partial"
	}
	c.Checkpoint = "saved"
	x.run.Context = &library.ThreadState{Routes: result.Routes, Starts: result.Starts, Parents: result.Parents, Excluded: result.Excluded, Removed: result.Removed, Filtered: result.Filtered, Root: a.ID, Mode: a.Op, Pending: result.Pending, Visited: result.Visited, Omitted: result.Omitted, From: c.From, To: c.To}
	for _, item := range result.Items {
		ti := mustTemplate(Query{Provider: "hn_official", Op: "item", ID: item.ID})
		resp := Response{Page: Page{Items: []Record{item}}}
		if err := e.Guard(func() error { return x.keepPublic(q, ti, &resp) }); err != nil {
			return err
		}
		if resp.Coverage.Skipped > 0 {
			c.Skipped++
			c.Status = "partial"
			c.Reason += " · omitted outside permitted projection"
		}
	}
	x.run.Sources = append(x.run.Sources, c)
	return nil
}
