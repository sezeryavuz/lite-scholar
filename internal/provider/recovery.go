// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	rangeStop = "outside approved page range"
	pageStop  = "four-page limit · results remain"
)

func capped(c library.Coverage) bool {
	return c.Source == "crossref" && c.Operation == "search" && c.Clock == "publication" && c.Status == "partial" && c.Next != "" && (c.Reason == rangeStop || c.Reason == pageStop)
}

func (sc Scenario) Depth() int {
	if sc.depth > 0 {
		return sc.depth
	}
	if sc.TwoPages {
		return 2
	}
	return 1
}
func (sc Scenario) pageLimit(q Query) int {
	if q.Clock == "older" {
		return 1
	}
	if q.Provider == "crossref" && sc.Extended {
		return sc.Depth()
	}
	if sc.TwoPages {
		return 2
	}
	return 1
}

func (sc Scenario) Older() bool { return sc.older }

// ForRecovery must run before both disclosure and execution. Only a failed
// refresh that already included a DOI status request can retry that operation.
// Never add a notice lookup when recovering an initial topic search.
func (sc Scenario) ForRecovery(s *library.Store) (Scenario, error) {
	bound, err := sc.planRecovery(s)
	if err != nil || !bound.Copy && !bound.CloudCopy {
		return bound, err
	}
	bound.candidate = fileCandidate{}
	pending, _, err := bound.Pending()
	if err != nil {
		return bound, err
	}
	for _, t := range pending {
		if t.File {
			bound.candidate, _ = fileInLibrary(s, t, pmcFileApproval(t, bound.ChangedPDF))
		}
	}
	return bound, nil
}

func (sc Scenario) planRecovery(s *library.Store) (Scenario, error) {
	if sc.LinkedCopy() {
		return sc.selectCopy(s)
	}
	sc.kept = nil
	sc.resumeUpdated = false
	sc.depth = 0
	sc.older = false
	if !sc.Resume {
		return sc, nil
	}
	previous, e := s.Run(sc.Base)
	if e != nil || previous.Mode != "simulation" || previous.Tick != nil || sc.Scheduled {
		return sc, library.Invalid
	}
	switch previous.FixturePhase {
	case "initial":
	case "refresh":
		sc.resumeUpdated = true
	case "":
		// A legacy standalone search had no preceding sample. Otherwise
		// a parent could mean either a recovery or a fresh observation.
		if previous.Base != "" {
			return sc, library.Conflict
		}
	default:
		return sc, library.Damaged
	}
	if slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Source == "rights" && c.Status == "denied" }) {
		return sc, library.Denied
	}
	q, e := s.Question(previous.Question)
	if e != nil || !slices.Equal(sc.Sources, q.Sources) {
		return sc, library.Conflict
	}
	if sc.Extended != (previous.Manual != nil && previous.Manual.Extended) {
		return sc, library.Conflict
	}
	sc.depth = sc.Depth()
	if previous.Manual != nil {
		sc.depth = previous.Manual.Depth
		sc.older = previous.Manual.Older
		if sc.depth < 1 || sc.depth > 4 {
			return sc, library.Damaged
		}
	}
	if sc.Action != "" {
		if sc.Copy || sc.CloudCopy || sc.ChangedPDF || sc.Cache || sc.PageGap != "" || len(sc.Offline) > 0 {
			return sc, library.Denied
		}
		// Reconstruct prior file entries for immutable reuse only. New transfers
		// are rejected at both preview and execution, even if the plan is changed.
		sc.Copy = slices.Contains(sc.Sources, "pmc")
		sc.CloudCopy = slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Source == "pmc_cloud" && c.Operation == "pdf" })
		if slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Status != "ok" && c.Status != "empty" && !capped(c) }) {
			return sc, library.Conflict
		}
		switch sc.Action {
		case "continue":
			if !sc.Extended || sc.depth >= 4 || !slices.ContainsFunc(previous.Sources, capped) {
				return sc, library.Conflict
			}
			sc.depth++
		case "older":
			if sc.older || !slices.Contains(sc.Sources, "crossref") && !slices.Contains(sc.Sources, "openalex") {
				return sc, library.Conflict
			}
			sc.older = true
		default:
			return sc, library.Invalid
		}
	}
	sc.rechecks = map[string]bool{}
	for _, c := range previous.Sources {
		if c.Source == "europepmc" && c.Clock == "first_index" || c.Source == "crossref" && c.Operation == "notices" || slices.Contains([]string{"arxiv", "trdizin", "datacite", "zenodo", "openml", "openaire"}, c.Source) && c.Operation == "resolve" {
			sc.rechecks[c.Source] = true
		}
	}
	plan, e := sc.Preview()
	if e != nil {
		return sc, e
	}
	for _, t := range plan {
		if sc.Action == "older" && t.Query.Clock == "older" {
			continue
		}
		key := library.Digest(t)
		if !slices.ContainsFunc(previous.Sources, func(c library.Coverage) bool { return c.Fingerprint == key }) {
			return sc, library.Conflict
		}
	}
	sc.kept = preservedPages(previous.Sources, s.Now(), sc.Action == "continue")
	if sc.Action == "" {
		recheckPendingCopies(plan, sc.kept)
	}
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
				if t.File && sc.Action != "" {
					return nil, 0, library.Denied
				}
				pending = append(pending, t)
				break
			}
			used++
			if c.Next == "" || capped(c) {
				break
			}
			if t.Query.Page+1 >= sc.pageLimit(t.Query) {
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
func preservedPages(coverage []library.Coverage, now time.Time, extend bool) map[string]library.Coverage {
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
			if c.Page != i+1 || c.Status != "ok" && c.Status != "empty" && !capped(c) {
				break
			}
			n++
		}
		if n == 0 {
			continue
		}
		last := pages[n-1]
		if capped(last) && extend {
			last.Status, last.Reason = "ok", ""
			pages[n-1] = last
		}
		if last.Next != "" && !capped(last) {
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
