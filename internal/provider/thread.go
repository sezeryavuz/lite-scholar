package provider

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Topic reads and context have separate, explicit, bounded authorizations.
type ThreadRequest struct {
	Run      string `json:"run,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Root     string `json:"root,omitempty"`
	Continue bool   `json:"resume,omitempty"`
	Outage   bool   `json:"outage,omitempty"`
}
type ThreadPreview struct {
	Left      int    `json:"remaining_attempts"`
	LeftBytes int    `json:"remaining_bytes"`
	Reset     string `json:"reset"`
	Earliest  string `json:"earliest,omitempty"`
	Reason    string `json:"stop"`
	ThreadRequest
	Host     string `json:"host,omitempty"`
	Path     string `json:"path,omitempty"`
	Ceiling  int    `json:"structural_limit,omitempty"`
	Starts   int    `json:"starts"`
	Depth    int    `json:"max_depth,omitempty"`
	Interval int    `json:"spacing_ms,omitempty"`
	Bytes    int    `json:"bytes_per_attempt,omitempty"`
	Pending  int    `json:"pending,omitempty"`
	Used     int    `json:"starts_used,omitempty"`
	Message  string `json:"message,omitempty"`
}

func (req ThreadRequest) Preview(s *library.Store, l *policy.Ledger, now time.Time) (ThreadPreview, error) {
	p := ThreadPreview{ThreadRequest: req, Ceiling: 16, Depth: 4, Interval: 5000, Bytes: library.MiB, Message: "Selected item and bounded context. Ranked children are not chronological."}
	prev, err := s.Run(req.Run)
	if err != nil || prev.Mode != "simulation" && prev.Mode != "context" {
		return p, library.Denied
	}
	q := Query{Provider: "hn_official", Op: "item", ID: req.Root}
	prior := prev.Context
	if req.Continue {
		if prior == nil || prior.Mode != req.Mode || prior.Root != req.Root || len(prior.Pending) == 0 {
			return p, library.Invalid
		}
		p.Pending = len(prior.Pending)
		p.Used = prior.Starts
		if p.Used != len(prior.Routes) || p.Used < 0 || p.Used < len(prior.Visited) || p.Used >= threadLimit(req.Mode == "recent") || req.Mode == "recent" && (p.Used == 0 || len(prior.Pending) > 12) {
			return p, library.Denied
		}
		q.ID = prior.Pending[0].ID
	}
	switch req.Mode {
	case "recent":
		if req.Root != "" {
			return p, library.Invalid
		}
		allowed := false
		for _, c := range prev.Sources {
			if c.Source == "hn_search" || c.Source == "hn_official" {
				allowed = true
			}
		}
		if !allowed {
			return p, library.Denied
		}
		if !req.Continue {
			q.Op = "recent"
		}
		p.Message = "Recent sample only · one list, up to 12 story IDs and no historic comment search."
		p.Ceiling = 13
		p.Depth = 0
	case "thread":
		allowed := false
		for _, h := range prev.Hits {
			if h.Lane == "discussion" && h.Native == req.Root && (h.Source == "hn_search" || h.Source == "hn_official") {
				allowed = true
			}
		}
		if !allowed {
			return p, library.Denied
		}
	default:
		return p, library.Invalid
	}
	t, e := Translate(q)
	if e != nil {
		return p, e
	}
	p.Host = t.Host
	p.Path = t.Path
	state, estimates, e := l.Quote([]policy.Request{t.Admission(Grant{Limits: policy.Default(), Manual: true})})
	if e != nil {
		return p, e
	}
	window := estimates[0]
	p.Left = state.Remaining.Daily
	p.LeftBytes = state.Remaining.DailyBytes
	p.Reset = state.Reset
	p.Earliest = window.Earliest
	p.Reason = window.Stop
	p.Interval = window.Spacing
	p.Bytes = window.Bytes
	p.Starts = min(window.Starts, p.Ceiling-p.Used)
	if req.Continue && req.Mode == "recent" {
		p.Starts = min(p.Starts, p.Pending)
	}
	if p.Starts < window.Starts {
		p.Reason = "remaining context limit"
	}
	return p, nil
}

func (req ThreadRequest) Read(ctx context.Context, st *library.Store, l *policy.Ledger, plan ThreadPreview, now func() time.Time, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	if plan.ThreadRequest != req || plan.Starts < 1 || plan.Starts > 12 {
		return library.Run{}, library.Denied
	}
	again, e := req.Preview(st, l, now())
	if e != nil || again.Host != plan.Host || again.Path != plan.Path || again.Starts < 1 {
		return library.Run{}, library.Denied
	}
	prev, e := st.Run(req.Run)
	if e != nil {
		return library.Run{}, e
	}
	question, e := st.Question(prev.Question)
	if e != nil {
		return library.Run{}, e
	}
	var prior Thread
	if req.Continue {
		c := prev.Context
		prior.Routes = c.Routes
		prior.Starts = c.Starts
		prior.Parents = c.Parents
		prior.Excluded = c.Excluded
		prior.Removed = c.Removed
		prior.Filtered = c.Filtered
		prior.Visited = c.Visited
		prior.Pending = c.Pending
		prior.Omitted = c.Omitted
		prior.Coverage.From = c.From
		prior.Coverage.To = c.To
	} else if req.Mode == "thread" {
		prior.Pending = []Node{{ID: req.Root, Depth: 0}}
	}
	transport := Fixture{}
	if req.Outage {
		transport.Failures = map[string]int{plan.Host: 429}
	}
	b := Broker{Ledger: l, Now: now, Wait: sleep, Transport: transport, Authorize: func(g Grant, t Template, r *http.Request) bool {
		return g.Library == st.Library && g.Actor == "fixture" && g.Plan == library.Digest(t) && t.Query.Provider == "hn_official" && t.Host == plan.Host
	}}
	start := now()
	limits := policy.Default()
	limits.Attempts = min(again.Starts, plan.Starts)
	g := Grant{Actor: "fixture", Project: "synthetic", Library: st.Library, Generation: "anonymous", Run: library.ID("run"), Start: start, Expiry: start.Add(time.Minute), Limits: limits, Manual: true}
	result := b.Context(ctx, g, prior, req.Mode == "recent", "shade")
	state := &library.ThreadState{Routes: result.Routes, Starts: result.Starts, Parents: result.Parents, Excluded: result.Excluded, Removed: result.Removed, Filtered: result.Filtered, Root: req.Root, Mode: req.Mode, Pending: result.Pending, Visited: result.Visited, Omitted: result.Omitted, From: result.Coverage.From, To: result.Coverage.To}
	x := simulationState{store: st, now: now, lists: map[string][]library.Hit{}, run: library.Run{Base: prev.ID, ID: g.Run, Created: start.UTC().Format(time.RFC3339), Mode: "context", Context: state}}
	for _, c := range prev.Sources {
		if c.Operation == "context" {
			continue
		}
		c.Receipts = nil
		c.Attempts, c.Bytes, c.Credits = 0, 0, 0
		if c.Reason == "" {
			c.Reason = "carried from " + prev.ID
		}
		x.run.Sources = append(x.run.Sources, c)
	}
	x.run.Observations = slices.Clone(prev.Observations)
	for _, h := range prev.Hits {
		if slices.Contains(result.Removed, h.Native) && (h.Source == "hn_search" || h.Source == "hn_official") {
			continue
		}
		route := routeFor(h.Source)
		x.lists[route] = append(x.lists[route], h)
	}
	for _, item := range result.Items {
		t := mustTemplate(Query{Provider: "hn_official", Op: "item", ID: item.ID})
		if err := x.keep(t, Response{Page: Page{Items: []Record{item}}}); err != nil {
			result.Coverage.Status = "partial"
			result.Coverage.Reason = "local record cap"
			break
		}
	}
	c := result.Coverage
	c.Operation = "context"
	c.Connector = Version
	c.Fingerprint = library.Digest(plan)
	c.Request = plan.Path
	c.Skipped = len(result.Pending) + len(result.Excluded) + result.Omitted
	c.Started = start.UTC().Format(time.RFC3339Nano)
	c.Finished = now().UTC().Format(time.RFC3339Nano)
	if req.Mode == "recent" {
		c.Status = "partial"
		sample := slices.Clone(result.Items)
		if req.Continue {
			seen := map[string]bool{}
			for _, o := range prev.Observations {
				if o.Provider == "hn_official" && o.Kind == "story" && prev.Context.Visited[o.Native] && !seen[o.Native] {
					seen[o.Native] = true
					sample = append(sample, Record{ID: o.Native, Date: o.Fields["date"], Title: o.Fields["title"], Type: o.Kind})
				}
			}
		}
		c.Reason += fmt.Sprintf(" · %d omitted · %d filtered locally · %s", c.Skipped, result.Filtered, hnLag(prev, sample))
	}
	x.run.Sources = append(x.run.Sources, c)
	return x.finish(question)
}
