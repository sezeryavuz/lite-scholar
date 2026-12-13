// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// ForRecovery must run before both disclosure and execution. Only a failed
// refresh that already included a DOI status request can retry that operation.
// Never add a notice lookup when recovering an initial topic search.
func (sc Scenario) ForRecovery(s *library.Store) (Scenario, error) {
	sc.kept = nil
	if !sc.Resume {
		return sc, nil
	}
	previous, e := s.Run(sc.Base)
	if e != nil || previous.Mode != "simulation" || previous.Tick != nil || sc.Scheduled {
		return sc, library.Invalid
	}
	if slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Source == "rights" && c.Status == "denied" }) {
		return sc, library.Denied
	}
	q, e := s.Question(previous.Question)
	if e != nil || !slices.Equal(sc.Sources, q.Sources) {
		return sc, library.Conflict
	}
	sc.retryNotices = slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool {
		return c.Source == "crossref" && c.Operation == "notices"
	})
	plan, e := sc.Preview()
	if e != nil {
		return sc, e
	}
	for _, t := range plan {
		key := library.Digest(t)
		if !slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Fingerprint == key }) {
			return sc, library.Conflict
		}
	}
	sc.kept = preservedPages(previous.Sources, s.Now())
	return sc, nil
}

// Pending lists the first still-unread request on each route. Digest it at
// confirmation so an expired token cannot silently authorize a wider restart.
func (sc Scenario) Pending() ([]Template, int, error) {
	plan, e := sc.Preview()
	if e != nil || !sc.Resume {
		return plan, 0, e
	}
	if sc.kept == nil {
		return nil, 0, library.Invalid
	}
	pending := []Template{}
	used := 0
	for _, t := range plan {
		for {
			c, ok := sc.kept[library.Digest(t)]
			if !ok {
				pending = append(pending, t)
				break
			}
			used++
			if c.Next == "" {
				break
			}
			if !sc.TwoPages || t.Query.Page >= 1 {
				return nil, 0, library.Conflict
			}
			t, e = Follow(t, c.Next)
			if e != nil {
				return nil, 0, e
			}
		}
	}
	if used != len(sc.kept) {
		return nil, 0, library.Conflict
	}
	return pending, used, nil
}

// Decide reuse per translated route before copying any observations across.
// A consumed cursor does not expire a completed chain. Only the cursor
// leading into the first unread page matters on an incomplete chain.
func preservedPages(coverage []library.Coverage, now time.Time) map[string]library.Coverage {
	groups := map[string][]library.Coverage{}
	for _, c := range coverage {
		if c.Route != "" && c.Fingerprint != "" {
			groups[c.Route] = append(groups[c.Route], c)
		}
	}
	keep := map[string]library.Coverage{}
	for _, pages := range groups {
		n := 0
		for i, c := range pages {
			if c.Page != i+1 || c.Status != "ok" && c.Status != "empty" {
				break
			}
			n++
		}
		if n == 0 {
			continue
		}
		last := pages[n-1]
		if last.Next != "" {
			until, e := time.Parse(time.RFC3339, last.NextExpiry)
			if e != nil || !now.Before(until) {
				continue
			}
		}
		for _, c := range pages[:n] {
			keep[c.Fingerprint] = c
		}
	}
	return keep
}
