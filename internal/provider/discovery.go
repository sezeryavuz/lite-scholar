package provider

import (
	"context"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"net/http"
	"strings"
	"time"
)

type Scenario struct {
	Sources []string `json:"sources,omitempty"`
	Offline []string `json:"outages,omitempty"`
	Copy    bool     `json:"copy,omitempty"`
	Base    string   `json:"base,omitempty"`
	Resume  bool     `json:"resume,omitempty"`
}

func (sc Scenario) Preview() ([]Template, error) {
	var out []Template
	seen := map[string]bool{}
	for _, id := range sc.Sources {
		if seen[id] {
			return nil, library.Invalid
		}
		seen[id] = true
		q := Query{Provider: id, Op: "search", Terms: "shade canopy temperature"}
		switch id {
		case "openalex":
			out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "W100"}))
			q.Terms = `(shade OR shading OR "shade net") AND ("canopy temperature" OR "leaf temperature")`
			q.From = "2024-01-01"
			q.To = "2026-12-10"
		case "crossref":
			q.From = "2024-01-01"
			q.To = "2026-12-10"
		case "datacite":
			q.Terms = "noon sensor"
		case "hn_search":
			q.Tag = "story"
			q.Terms = "shade canopy"
			q.From = "2026-12-04"
			q.To = "2026-12-10"
			out = append(out, mustTemplate(q))
			q.Terms = "sensor shielding"
			q.Tag = "comment"
		case "hn_official":
			q = Query{Provider: id, Op: "item", ID: "701"}
			out = append(out, mustTemplate(q))
			q.ID = "702"
		case "nasa", "mit", "trt":
			q = Query{Provider: id, Op: "feed"}
		case "pmc":
			if !sc.Copy {
				return nil, library.Denied
			}
			q = Query{Provider: id, Op: "jats", ID: "PMC100.2"}
		case "pmc_cloud":
			q = Query{Provider: id, Op: "locate", ID: "PMC100.2"}
		default:
			return nil, library.Denied
		}
		t, e := Translate(q)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	if len(out) == 0 || sc.Resume && sc.Base == "" {
		return nil, library.Invalid
	}
	return out, nil
}
func mustTemplate(q Query) Template {
	t, e := Translate(q)
	if e != nil {
		panic("invalid static template")
	}
	return t
}
func grant(t Template, g Grant) Grant { g.Plan = library.Digest(t); g.File = t.File; return g }
func (sc Scenario) Discover(ctx context.Context, st *library.Store, l *policy.Ledger, q library.Question, now func() time.Time, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	templates, e := sc.Preview()
	if e != nil {
		return library.Run{}, e
	}
	fail := map[string]int{}
	for _, id := range sc.Offline {
		p, ok := Lookup(id)
		if !ok {
			return library.Run{}, library.Invalid
		}
		fail[p.Host] = 429
	}
	b := Broker{Ledger: l, Now: now, Wait: sleep, Transport: Fixture{Failures: fail, Refresh: sc.Base != ""}, Authorize: func(g Grant, t Template, r *http.Request) bool {
		return g.Actor == "fixture" && g.Project == "synthetic" && g.Library == st.Library && g.Plan == library.Digest(t)
	}}
	run := library.Run{ID: library.ID("run"), Base: sc.Base, Created: now().UTC().Format(time.RFC3339), Mode: "simulation"}
	g := Grant{Actor: "fixture", Project: "synthetic", Library: st.Library, Generation: "anonymous", Run: run.ID, Start: now(), Expiry: now().Add(time.Minute), Limits: policy.Default(), Manual: true}
	lists := map[string][]library.Hit{}
	skip := map[string]bool{}
	if sc.Resume {
		prev, e := st.Run(sc.Base)
		if e != nil || prev.Question != q.ID || prev.Mode != "simulation" {
			return run, library.Invalid
		}
		for _, c := range prev.Sources {
			skip[c.Source] = true
		}
		for _, c := range prev.Sources {
			if c.Status != "ok" && c.Status != "empty" {
				skip[c.Source] = false
			}
		}
		for _, c := range prev.Sources {
			if skip[c.Source] {
				c.Reason = "preserved from " + prev.ID
				c.Attempts = 0
				c.Bytes = 0
				c.Credits = 0
				run.Sources = append(run.Sources, c)
			}
		}
		for _, h := range prev.Hits {
			if skip[h.Source] {
				lists[h.Source] = append(lists[h.Source], h)
			}
		}
		for _, o := range prev.Observations {
			if skip[o.Provider] {
				run.Observations = append(run.Observations, o)
			}
		}
	}
	for _, t := range templates {
		id := t.Query.Provider
		if skip[id] {
			continue
		}
		a := grant(t, g)
		if t.File {
			a.Run = library.ID("file")
			a.Start = now()
			a.Expiry = now().Add(time.Minute)
		}
		response := b.Call(ctx, a, t)
		c := response.Coverage
		if c.Status == "ok" || c.Status == "empty" {
			c.Checkpoint = "sample only"
			if c.Next != "" {
				c.Status = "partial"
				c.Checkpoint = "unchanged"
				c.Reason = "additional page available"
			}
		}
		run.Sources = append(run.Sources, c)
		if t.Query.Op == "resolve" && id == "openalex" {
			continue
		}
		for i, item := range response.Page.Items {
			if item.Status == "deleted" || item.Status == "absent" {
				continue
			}
			if item.Title == "" {
				item.Title = item.Type + " " + item.ID
			}
			if item.Type == "" {
				item.Type = "article"
			}
			if t.Query.Op == "feed" && !strings.Contains(strings.ToLower(item.Title), "shade") && !strings.Contains(strings.ToLower(item.Title), "gölge") {
				continue
			}
			if id == "hn_official" || id == "hn_search" {
				item.Link = "https://example.org/hn/" + item.ID
			}
			meta := library.Edition{Source: id, Native: item.ID, Title: item.Title, Date: item.Date, Kind: item.Type, Language: item.Language, Link: item.Link, DOI: item.DOI, Version: item.Version, Rights: library.ExampleRights(), Note: "Authored response · " + item.Status}
			if item.Status == "correction" {
				meta.Status = "corrected"
			}
			// Only these authored fixture relations have a reviewed family identity.
			switch item.ID {
			case "10.0000/plot-a", "W100", "PMC100":
				meta.Work = "sim-A"
				meta.Study = "trial-A"
			case "10.0000/plot-b":
				meta.Work = "sim-B"
				meta.Note = "Contrary title · text unavailable"
			case "701", "702":
				meta.Work = "sim-thread"
			}
			in := library.Input{Meta: meta, Text: response.Page.Text}
			if t.File {
				in.Meta.Tool = "JATS/1"
				in.Meta.Media = "application/xml"
			}
			saved, e := st.Import([]library.Input{in})
			if e != nil {
				return run, e
			}
			m := saved[0]
			route := id
			if id == "hn_official" {
				route = "hn_search"
			}
			lists[route] = append(lists[route], library.HitFor(m, "simulated "+t.Query.Op, "", now()))
			run.Observations = append(run.Observations, library.Observation{ID: library.ID("obs"), Edition: m.ID, Provider: id, Adapter: Version, Native: m.Native, Rank: i + 1, Captured: now().UTC().Format(time.RFC3339), Updated: item.Updated, Digest: library.Digest(item), Variant: t.Query.Tag, Fields: map[string]string{"title": m.Title, "parent": item.Parent, "license": item.License, "version": item.Version, "link": m.Link}})
		}
	}
	candidates := map[string]bool{}
	for _, list := range lists {
		for _, h := range list {
			candidates[h.Edition] = true
		}
	}
	local, e := st.Search(library.Question{Query: "shade canopy temperature", Mode: "ranked", Language: "en"}, 600)
	if e != nil {
		return run, e
	}
	for _, h := range local {
		if candidates[h.Edition] {
			lists["local"] = append(lists["local"], h)
		}
	}
	run.Hits = library.Fuse(lists)
	return st.Freeze(q, run)
}

type Node struct {
	ID    string
	Depth int
}
type Thread struct {
	Coverage library.Coverage
	Items    []Record
	Pending  []Node
	Visited  map[string]bool
}

func (b *Broker) Context(ctx context.Context, g Grant, prior Thread, recent bool, terms string) Thread {
	x := prior
	if x.Visited == nil {
		x.Visited = map[string]bool{}
	}
	c := library.Coverage{Source: "hn_official", Status: "ok"}
	if recent && len(x.Pending) == 0 {
		t := mustTemplate(Query{Provider: "hn_official", Op: "recent"})
		v := b.Call(ctx, grant(t, g), t)
		c = v.Coverage
		c.Reason = "recent sample only · no historic comments"
		if c.Status != "ok" {
			x.Coverage = c
			return x
		}
		for i, item := range v.Page.Items {
			if i < 12 {
				x.Pending = append(x.Pending, Node{item.ID, 0})
			} else {
				c.Frontier = append(c.Frontier, item.ID)
			}
		}
	}
	for len(x.Pending) > 0 {
		n := x.Pending[0]
		if x.Visited[n.ID] {
			x.Pending = x.Pending[1:]
			continue
		}
		if n.Depth > 4 {
			c.Frontier = append(c.Frontier, n.ID)
			x.Pending = x.Pending[1:]
			continue
		}
		t, e := Translate(Query{Provider: "hn_official", Op: "item", ID: n.ID})
		if e != nil {
			c.Status = "invalid"
			break
		}
		v := b.Call(ctx, grant(t, g), t)
		c.Attempts += v.Coverage.Attempts
		c.Bytes += v.Coverage.Bytes
		if len(v.Page.Items) != 1 {
			c.Status = "partial"
			c.Reason += " " + v.Coverage.Reason
			break
		}
		item := v.Page.Items[0]
		x.Visited[n.ID] = true
		x.Pending = x.Pending[1:]
		if item.Status == "deleted" || item.Status == "absent" {
			c.Status = "partial"
			c.Reason += " removed item"
			continue
		}
		if c.From == "" || item.Date < c.From {
			c.From = item.Date
		}
		if item.Date > c.To {
			c.To = item.Date
		}
		if !recent || strings.Contains(strings.ToLower(item.Title+" "+item.External), strings.ToLower(terms)) {
			x.Items = append(x.Items, item)
		}
		if !recent {
			if item.Parent != "" {
				x.Pending = append(x.Pending, Node{item.Parent, n.Depth + 1})
			}
			for _, child := range item.Kids {
				x.Pending = append(x.Pending, Node{child, n.Depth + 1})
			}
		}
	}
	for _, n := range x.Pending {
		if !x.Visited[n.ID] {
			c.Frontier = append(c.Frontier, n.ID)
		}
	}
	if len(c.Frontier) > 0 {
		c.Status = "partial"
		c.Reason += fmt.Sprintf(" · %d unvisited", len(c.Frontier))
	}
	c.Observed = len(x.Items)
	x.Coverage = c
	return x
}
