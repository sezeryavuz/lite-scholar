package library

import (
	"slices"
	"strings"
	"time"
)

func losses(v []Coverage) map[string]Coverage {
	out := map[string]Coverage{}
	for _, c := range v {
		if prev, ok := out[c.Source]; ok && !one(prev.Status, "ok", "empty") {
			continue
		}
		out[c.Source] = c
	}
	return out
}
func coverageChanges(a, b Run) []Change {
	old, next := losses(a.Sources), losses(b.Sources)
	var names []string
	for name := range next {
		names = append(names, name)
	}
	slices.Sort(names)
	var result []Change
	for _, name := range names {
		c := next[name]
		before := old[name]
		if !one(c.Status, "ok", "empty") {
			if c.Status != before.Status || c.Reason != before.Reason {
				result = append(result, Change{Family: name, Kind: "coverage gap", From: before.Status, To: strings.TrimSpace(c.Status + " " + c.Reason)})
			}
		} else if before.Status != "" && !one(before.Status, "ok", "empty") {
			result = append(result, Change{Family: name, Kind: "coverage recovered", From: before.Status, To: c.Status})
		}
	}
	return result
}

// Compare shows the coverage transition between the selected snapshots. For
// immediate refreshes, compare observations after an outage against the last
// successful snapshot of the affected source in this lineage.
func (s *Store) Compare(a, b Run) ([]Change, error) {
	if a.ID == "" || a.ID != b.Base || a.Lineage != b.Lineage {
		return Diff(a, b), nil
	}
	previous := losses(a.Sources)
	current := losses(b.Sources)
	need := map[string]bool{}
	for name, c := range previous {
		if !one(c.Status, "ok", "empty") && one(current[name].Status, "ok", "empty") {
			need[name] = true
		}
	}
	next := a.Base
	earlier := map[string]Run{}
	for depth := 0; depth < 100 && next != "" && len(need) > 0; depth++ {
		prior, err := s.Run(next)
		if err != nil {
			return nil, err
		}
		if prior.Lineage != b.Lineage {
			break
		}
		for name, c := range losses(prior.Sources) {
			if need[name] && one(c.Status, "ok", "empty") {
				earlier[name] = prior
				delete(need, name)
			}
		}
		next = prior.Base
	}
	if len(earlier) == 0 {
		return Diff(a, b), nil
	}
	old := map[string]Hit{}
	for _, h := range a.Hits {
		old[h.Edition] = h
	}
	cutoffs := map[string]string{}
	for name, r := range earlier {
		if name == "github" || name == "stack" || current[name].Clock == "latest" {
			a.Observations = includeMissingFacts(a, r, name)
		}
		cutoffs[name] = r.Created
		if r.Tick != nil {
			cutoffs[name] = r.Tick.At.UTC().Format(time.RFC3339)
		}
		for _, h := range r.Hits {
			if h.Source == name {
				old[h.Edition] = h
			}
		}
	}
	a.Hits = nil
	for _, h := range old {
		a.Hits = append(a.Hits, h)
	}
	slices.SortFunc(a.Hits, func(x, y Hit) int { return strings.Compare(x.Edition, y.Edition) })
	return changesSince(a, b, cutoffs), nil
}
