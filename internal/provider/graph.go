package provider

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

type Expansion struct {
	Run      string   `json:"run,omitempty"`
	Provider string   `json:"provider,omitempty"`
	Seeds    []string `json:"seeds,omitempty"`
	Hops     int      `json:"hops,omitempty"`
	Outage   bool     `json:"outage,omitempty"`
}
type ExpansionPreview struct {
	Expansion
	Identities []string `json:"identifiers,omitempty"`
	Host       string   `json:"host,omitempty"`
	Operations []string `json:"operations,omitempty"`
	Max        int      `json:"max_attempts"`
	Deadline   int      `json:"deadline_seconds,omitempty"`
}

func (x Expansion) Preview(st *library.Store, l *policy.Ledger) (ExpansionPreview, error) {
	var v ExpansionPreview
	base, e := st.Run(x.Run)
	if e != nil || base.Mode != "simulation" || len(x.Seeds) < 1 || len(x.Seeds) > 3 || x.Hops < 1 || x.Hops > 2 {
		return v, library.Invalid
	}
	if x.Provider != "openalex" && x.Provider != "opencitations" {
		return v, library.Denied
	}
	v.Expansion = x
	profile, _ := Lookup(x.Provider)
	v.Host = profile.Host
	v.Deadline = 60
	v.Operations = []string{"outgoing", "incoming"}
	if x.Provider == "openalex" {
		v.Operations = append(v.Operations, "related", "resolve")
	}
	for _, id := range x.Seeds {
		m, e := st.Edition(id)
		if e != nil || !slices.ContainsFunc(base.Hits, func(h library.Hit) bool { return h.Edition == id && h.Lane == "research" }) || !m.Rights.Discover {
			return v, library.Denied
		}
		key := library.DOI(m.DOI)
		if x.Provider == "openalex" {
			if m.Source != "openalex" || !work.MatchString(m.Native) {
				return v, library.Denied
			}
			key = m.Native
		} else if (m.Source != "openalex" && m.Source != "crossref") || !strings.HasPrefix(key, "10.0000/") {
			return v, library.Denied
		}
		if !slices.Contains(v.Identities, key) {
			v.Identities = append(v.Identities, key)
		}
	}
	state, e := l.Status()
	if e != nil {
		return v, e
	}
	rule := state.Operator.Routes[x.Provider]
	cap := 8
	if x.Provider == "opencitations" {
		cap = 4
	}
	if rule.PerRun > 0 {
		cap = min(cap, rule.PerRun)
	}
	if rule.Daily > 0 {
		cap = min(cap, rule.Daily-state.Providers[x.Provider].Attempts)
	}
	v.Max = max(0, min(20, cap, state.Remaining.Daily, state.Limits.Attempts))
	if state.Preferences[x.Provider].Disabled || rule.Disabled || state.Hold > st.Now().UnixMilli() || state.Hosts[v.Host].Blocked || state.Remaining.DailyBytes < library.MiB {
		v.Max = 0
	}
	return v, nil
}

func (v ExpansionPreview) Read(ctx context.Context, st *library.Store, l *policy.Ledger, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	var run library.Run
	check, err := v.Expansion.Preview(st, l)
	if err != nil || check.Max == 0 || library.Digest(v) != library.Digest(check) {
		return run, library.Conflict
	}
	base, err := st.Run(v.Run)
	if err != nil {
		return run, err
	}
	question, err := st.Question(base.Question)
	if err != nil {
		return run, err
	}
	now := st.Now
	start := now()
	run = library.Run{ID: library.ID("run"), Created: start.UTC().Format(time.RFC3339), Mode: "graph", Base: base.ID, Hits: base.Hits, Observations: base.Observations}
	for _, c := range base.Sources {
		c.Receipts = nil
		c.Attempts = 0
		c.Credits = 0
		c.Bytes = 0
		if c.Reason == "" {
			c.Reason = "from the seed snapshot"
		}
		run.Sources = append(run.Sources, c)
	}
	transport := Fixture{}
	if v.Outage {
		transport.Failures = map[string]int{v.Host: 429}
	}
	broker := Broker{Ledger: l, Now: now, Wait: sleep, Transport: transport, Authorize: func(g Grant, t Template, r *http.Request) bool {
		if g.Library != st.Library || g.Plan != library.Digest(t) || t.Host != v.Host || t.Query.Provider != v.Provider || !slices.Contains(v.Operations, t.Query.Op) {
			return false
		}
		for _, id := range v.Seeds {
			if _, e := st.Edition(id); e != nil {
				return false
			}
		}
		return true
	}}
	g := Grant{Actor: "fixture", Project: "synthetic", Library: st.Library, Generation: "anonymous", Run: run.ID, Start: start, Expiry: start.Add(time.Minute), Limits: policy.Default(), Manual: true}
	g.Limits.Attempts = v.Max
	details := map[string]Record{}
	known := map[string]bool{}
	for _, h := range base.Hits {
		if h.Source == "openalex" || h.Source == "crossref" {
			m, e := st.Edition(h.Edition)
			if e != nil {
				continue
			}
			id := m.Native
			if v.Provider == "opencitations" {
				id = library.DOI(m.DOI)
			}
			if id != "" {
				details[id] = Record{ID: id, Title: m.Title, Date: m.Date}
			}
		}
	}
	attempts := 0
	var missed []string
	call := func(id, op string) ([]Record, error) {
		if attempts >= v.Max {
			return nil, library.Capacity
		}
		t, e := Translate(Query{Provider: v.Provider, Op: op, ID: id})
		if e != nil {
			return nil, e
		}
		response := broker.Call(ctx, grant(t, g), t)
		c := response.Coverage
		attempts += c.Attempts
		if c.Next != "" {
			c.Status = "partial"
			c.Reason = "additional neighbor page"
			missed = append(missed, op+"/"+id+"/page")
		}
		run.Sources = append(run.Sources, c)
		if c.Status != "ok" && c.Status != "empty" && c.Status != "partial" {
			return nil, library.Denied
		}
		if c.Status == "partial" && len(response.Page.Items) == 0 {
			return nil, library.Capacity
		}
		if v.Provider == "openalex" {
			for _, m := range response.Page.Items {
				if op != "incoming" && m.ID != id {
					return nil, library.Conflict
				}
				details[m.ID] = m
			}
		}
		return response.Page.Items, nil
	}
	lookup := func(id, dir string) ([]string, error) {
		var ids []string
		if v.Provider == "opencitations" {
			if dir == "related" {
				return nil, nil
			}
			items, e := call(id, dir)
			if e != nil {
				return nil, e
			}
			for _, m := range items {
				if len(m.Related) != 1 {
					return nil, library.Invalid
				}
				a, b := library.DOI(m.Parent), library.DOI(m.Related[0])
				if a == "" || b == "" || dir == "incoming" && id != b || dir == "outgoing" && id != a {
					return nil, library.Conflict
				}
				if dir == "incoming" {
					ids = append(ids, a)
				} else {
					ids = append(ids, b)
				}
			}
			return ids, nil
		}
		if dir == "incoming" {
			items, e := call(id, dir)
			if e != nil {
				return nil, e
			}
			for _, m := range items {
				ids = append(ids, m.ID)
			}
			return ids, nil
		}
		if !known[id] {
			list, e := call(id, "outgoing")
			if e != nil || len(list) != 1 {
				return nil, library.Missing
			}
			known[id] = true
		}
		list := details[id].References
		if dir == "related" {
			list = details[id].Related
		}
		for _, s := range list {
			s = strings.TrimPrefix(s, "https://openalex.org/")
			if !work.MatchString(s) {
				missed = append(missed, dir+"/"+id+"/unknown")
				continue
			}
			ids = append(ids, s)
		}
		return ids, nil
	}
	graph, err := library.Expand(v.Identities, v.Hops, nil, 20, now, lookup)
	if err != nil {
		return run, err
	}
	graph.Provider = v.Provider
	graph.Seeds = v.Seeds
	graph.Identities = v.Identities
	graph.Hops = v.Hops
	for _, id := range graph.Nodes {
		if v.Provider == "openalex" && details[id].Title == "" {
			if items, e := call(id, "resolve"); e != nil || len(items) != 1 {
				missed = append(missed, "resolve/"+id)
			}
		}
	}
	graph.Pool = rankNeighbors(graph.Nodes, details)
	graph.Frontier = append(graph.Frontier, missed...)
	graph.Attempts = attempts
	if len(graph.Frontier) > 0 {
		run.Sources = append(run.Sources, library.Coverage{Source: v.Provider, Operation: "expansion", Status: "partial", Reason: "graph frontier", Skipped: len(graph.Frontier), Frontier: graph.Frontier})
	}
	run.Graph = &graph
	return st.Freeze(question, run)
}

// Alternate strongest literal overlap and latest date, falling back to a
// stable identifier. An unobserved title cannot earn a topical match.
func rankNeighbors(ids []string, metadata map[string]Record) []library.Neighbor {
	var rows, out []library.Neighbor
	for _, id := range ids {
		m := metadata[id]
		score := 0
		s := strings.ToLower(m.Title)
		for _, term := range []string{"shade", "canopy", "temperature"} {
			if strings.Contains(s, term) {
				score++
			}
		}
		rows = append(rows, library.Neighbor{ID: id, Title: m.Title, Date: m.Date, Terms: score})
	}
	for len(rows) > 0 {
		byTime := len(out)%2 == 1
		slices.SortFunc(rows, func(a, b library.Neighbor) int {
			if byTime && a.Date != b.Date {
				return strings.Compare(b.Date, a.Date)
			}
			if a.Terms != b.Terms {
				return b.Terms - a.Terms
			}
			return strings.Compare(a.ID, b.ID)
		})
		best := rows[0]
		best.Why = "topic overlap"
		if byTime {
			best.Why = "recency"
		}
		if best.Title == "" {
			best.Why = "identifier only · metadata unavailable"
		}
		out = append(out, best)
		rows = rows[1:]
	}
	return out
}
