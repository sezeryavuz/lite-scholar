package library

import (
	"errors"
	"slices"
	"time"
)

// Schedule is evaluated only when a caller supplies an authorized synthetic clock.
type Schedule struct {
	ID, Owner, Library, Lineage, Zone, Period, Grant string
	Next, Expires                                    time.Time
	Attempts                                         int
	Paused                                           bool
}

func (s *Schedule) Due(now time.Time, actor, lib, grant string, headroom int) (int, error) {
	if s.Paused || s.Owner != actor || s.Library != lib || grant == "" || s.Grant != grant || s.Lineage == "" || s.Next.IsZero() || !now.Before(s.Expires) || s.Period != "daily" && s.Period != "weekly" {
		return 0, Denied
	}
	loc, e := time.LoadLocation(s.Zone)
	if e != nil {
		return 0, Invalid
	}
	if s.Next.After(now) {
		return 0, nil
	}
	if headroom <= 0 || s.Attempts <= 0 {
		return 0, errors.New("manual reserve")
	}
	// Exactly one catch-up. Keep the wall clock through zone transitions.
	d := 1
	if s.Period == "weekly" {
		d = 7
	}
	next := s.Next.In(loc)
	if now.Sub(next) > 31*24*time.Hour {
		return 0, Denied
	}
	for !next.After(now) {
		next = next.AddDate(0, 0, d)
	}
	s.Next = next
	return min(48, headroom, s.Attempts), nil
}

type Window struct {
	Source, Query, High, Cursor, ETag, Modified string
	Ties, IDs, Gaps                             []string
	Checked, Until, CursorExpiry                time.Time
}

func (w Window) Resume(now time.Time, clock string) (from time.Time, cursor string) {
	if w.CursorExpiry.After(now) {
		cursor = w.Cursor
	}
	switch clock {
	case "entry", "updated", "index", "datestamp":
		if !w.Until.IsZero() {
			from = w.Until.Add(-48 * time.Hour)
		}
	case "publication":
		from = now.AddDate(0, 0, -30)
	}
	return
}
func (w *Window) Commit(next Window, status string, feed bool) bool {
	if next.Source != w.Source || next.Query != w.Query || next.Until.Before(w.Until) || next.Checked.Before(w.Checked) {
		return false
	}
	if !one(status, "ok", "empty") || next.Cursor != "" {
		w.Gaps = append(w.Gaps, status)
		if status == "partial" && next.Cursor != "" && next.Cursor != w.Cursor {
			w.Cursor = next.Cursor
			w.CursorExpiry = next.CursorExpiry
		}
		return false
	}
	if feed && len(w.IDs) > 0 {
		common := false
		for _, id := range next.IDs {
			if slices.Contains(w.IDs, id) {
				common = true
				break
			}
		}
		if !common {
			w.Gaps = append(w.Gaps, "feed rollover")
			w.Checked = next.Checked
			return false
		}
	}
	*w = next
	return true
}

type Theme struct {
	Previous, Current, Eligible int
	State                       string
}

func Attention(previous, current []string, eligible int, comparable bool) Theme {
	distinct := func(xs []string) int {
		s := map[string]bool{}
		for _, x := range xs {
			if x != "" {
				s[x] = true
			}
		}
		return len(s)
	}
	t := Theme{distinct(previous), distinct(current), eligible, "insufficient"}
	switch {
	case !comparable:
		t.State = "comparison suppressed"
	case t.Current >= 3 && t.Previous == 0:
		t.State = "first observed"
	case t.Current >= 3 && t.Current >= 2*t.Previous:
		t.State = "increasing"
	case t.Current >= 2:
		t.State = "recurring"
	}
	return t
}

type Edge struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Relation string `json:"relation"`
	Via      string `json:"via"`
}
type Neighbor struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Date  string `json:"date,omitempty"`
	Terms int    `json:"matching_terms"`
	Why   string `json:"reason"`
}

type Graph struct {
	Edges      []Edge     `json:"edges"`
	Frontier   []string   `json:"frontier,omitempty"`
	Requests   int        `json:"lookups"`
	Visited    []string   `json:"visited"`
	Nodes      []string   `json:"nodes"`
	Seeds      []string   `json:"seeds"`
	Identities []string   `json:"seed_identifiers"`
	Pool       []Neighbor `json:"pool"`
	Hops       int        `json:"hops"`
	Provider   string     `json:"provider"`
	Attempts   int        `json:"attempts"`
}
type Neighbors func(string, string) ([]string, error)

// Expand keeps incoming, outgoing and similar edges distinct. A connector must
// also reserve the request in the shared broker before returning neighbors.
func Expand(seeds []string, hops int, aliases map[string]string, remaining int, now func() time.Time, lookup Neighbors) (Graph, error) {
	var graph Graph
	if len(seeds) > 3 || len(seeds) == 0 || hops < 1 || hops > 2 {
		return graph, Invalid
	}
	type node struct {
		id    string
		depth int
	}
	canon := func(s string) string {
		if a := aliases[s]; a != "" {
			return a
		}
		return s
	}
	cutoff := now().Add(time.Minute)
	var queue []node
	seen := map[string]bool{}
	visited := map[string]bool{}
	edges := map[Edge]bool{}
	for _, seed := range seeds {
		id := canon(seed)
		if id == "" {
			return graph, Invalid
		}
		if !seen[id] {
			queue = append(queue, node{id, 0})
			seen[id] = true
		}
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, direction := range []string{"outgoing", "incoming", "related"} {
			key := direction + "/" + n.id
			if visited[key] {
				continue
			}
			if graph.Requests >= min(20, remaining) || !now().Before(cutoff) || len(graph.Edges) >= 100 {
				graph.Frontier = append(graph.Frontier, key)
				continue
			}
			visited[key] = true
			graph.Visited = append(graph.Visited, key)
			graph.Requests++
			list, e := lookup(n.id, direction)
			if e != nil {
				graph.Frontier = append(graph.Frontier, key)
				continue
			}
			cap := 10
			if direction == "related" {
				cap = 5
			}
			for i, raw := range list {
				target := canon(raw)
				if target == n.id {
					continue
				}
				if target == "" || i >= cap || len(graph.Edges) >= 100 || !seen[target] && len(graph.Nodes) >= 50 {
					graph.Frontier = append(graph.Frontier, key+"/"+target)
					continue
				}
				edge := Edge{n.id, target, "cites", direction}
				if direction == "incoming" {
					edge.Source, edge.Target = target, n.id
				}
				if direction == "related" {
					edge.Relation = "similar"
				}
				if !edges[edge] {
					graph.Edges = append(graph.Edges, edge)
					edges[edge] = true
				}
				if !seen[target] {
					seen[target] = true
					graph.Nodes = append(graph.Nodes, target)
					if n.depth+1 < hops {
						queue = append(queue, node{target, n.depth + 1})
					}
				}
			}
		}
	}
	return graph, nil
}
