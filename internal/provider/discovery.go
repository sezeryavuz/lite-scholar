package provider

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Scenario uses only authored public terms. No caller-supplied question,
// URL or attachment can enter the fixture transport.
type Scenario struct {
	due          time.Time
	progress     func(string) (library.Progress, error)
	excluded     []string
	Sources      []string `json:"sources,omitempty"`
	Offline      []string `json:"outages,omitempty"`
	Copy         bool     `json:"copy,omitempty"`
	CloudCopy    bool     `json:"cloud_copy,omitempty"`
	ChangedPDF   bool     `json:"changed_pdf,omitempty"`
	Base         string   `json:"base,omitempty"`
	Resume       bool     `json:"resume,omitempty"`
	TwoPages     bool     `json:"two_pages,omitempty"`
	PageGap      string   `json:"page_gap,omitempty"`
	Bilingual    bool     `json:"bilingual,omitempty"`
	Scheduled    bool     `json:"-"`
	AttemptLimit int      `json:"-"`
	tick         *library.Tick
	allowed      func() bool
	delay        time.Duration
}

func (sc Scenario) Preview() ([]Template, error) {
	if sc.CloudCopy && (sc.Copy || !slices.Contains(sc.Sources, "pmc_cloud")) || sc.Copy && !slices.Contains(sc.Sources, "pmc") ||
		sc.ChangedPDF && !sc.CloudCopy || sc.Scheduled && (sc.CloudCopy || sc.Copy) || sc.Resume && sc.Base == "" {
		return nil, library.Invalid
	}
	if sc.PageGap != "" && (!sc.TwoPages || !slices.Contains(sc.Sources, sc.PageGap) || sc.PageGap != "crossref" && sc.PageGap != "hn_search") {
		return nil, library.Invalid
	}
	for _, off := range sc.Offline {
		if !slices.Contains(sc.Sources, off) {
			return nil, library.Invalid
		}
	}
	var out []Template
	seen := map[string]bool{}
	for _, id := range sc.Sources {
		if seen[id] {
			return nil, library.Invalid
		}
		seen[id] = true
		profile, ok := Lookup(id)
		if !ok {
			return nil, library.Invalid
		}
		q := Query{Provider: id, Op: "search", Terms: "shade canopy temperature", Language: "en"}
		switch id {
		case "openalex":
			out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "W100"}))
			q.Terms = `(shade OR shading OR "shade net") AND ("canopy temperature" OR "leaf temperature")`
			q.From, q.To = "2024-01-01", "2026-12-10"
		case "crossref":
			q.From, q.To = "2024-01-01", "2026-12-10"
			if sc.Base != "" && !sc.Resume {
				out = append(out, mustTemplate(Query{Provider: id, Op: "notices", ID: "10.0000/plot-a"}))
			}
		case "datacite":
			q.Terms = "noon sensor"
		case "hn_search":
			q.Tag, q.Terms = "story", "shade canopy"
			q.From, q.To = "2026-12-04", "2026-12-10"
			out = append(out, mustTemplate(q))
			q.Terms, q.Tag = "sensor shielding", "comment"
		case "hn_official":
			q = Query{Provider: id, Op: "item", ID: "701"}
			out = append(out, mustTemplate(q))
			q.ID = "702"
		case "pmc_id":
			q = Query{Provider: id, Op: "resolve", ID: "10.0000/plot-a"}
		case "pmc":
			if !sc.Copy {
				return nil, library.Denied
			}
			q = Query{Provider: id, Op: "jats", ID: "PMC100.2"}
		case "pmc_cloud":
			q = Query{Provider: id, Op: "locate", ID: "PMC100.2"}
		case "arxiv", "zenodo", "europepmc", "openaire", "openml", "stack":
		case "trdizin":
			q.Terms, q.Language = "gölge yaprak sıcaklığı", "tr"
		case "pubmed":
			out = append(out, mustTemplate(q))
			q = Query{Provider: id, Op: "resolve", ID: "31001"}
		case "unpaywall":
			q = Query{Provider: id, Op: "locate", ID: "10.0000/plot-a"}
		case "opencitations":
			q = Query{Provider: id, Op: "incoming", ID: "10.0000/plot-a"}
		case "doaj":
			q = Query{Provider: id, Op: "pages"}
		case "github":
			q = Query{Provider: id, Op: "repositories", Terms: "environmental-sensors"}
		default:
			if !profile.feed() {
				return nil, library.Denied
			}
			q = Query{Provider: id, Op: "feed"}
		}
		t, e := Translate(q)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
		if sc.Bilingual && q.Op == "search" && id != "hn_search" && id != "trdizin" {
			q.Language = "tr"
			q.Terms = "gölgeleme yaprak sıcaklığı"
			tr, e := Translate(q)
			if e != nil {
				return nil, e
			}
			out = append(out, tr)
		}
	}
	if sc.CloudCopy {
		out = append(out, mustTemplate(Query{Provider: "pmc_cloud", Op: "pdf", ID: "PMC100.2"}))
	}
	if len(out) == 0 {
		return nil, library.Invalid
	}
	return sc.rolling(out)
}
func mustTemplate(q Query) Template {
	t, e := Translate(q)
	if e != nil {
		panic("invalid static template")
	}
	return t
}
func grant(t Template, g Grant) Grant { g.Plan = library.Digest(t); g.File = t.File; return g }
func routeFor(id string) string {
	switch id {
	case "hn_official":
		return "hn_search"
	case "pmc_cloud":
		return "pmc"
	}
	return id
}

type simulationState struct {
	store     *library.Store
	run       library.Run
	lists     map[string][]library.Hit
	prior     map[string]library.Coverage
	originals map[string]library.Edition
	checked   map[string]bool
	now       func() time.Time
}

func (x *simulationState) restore(previous library.Run, resume bool) {
	for _, h := range previous.Hits {
		if h.Source == "pmc" || h.Source == "pmc_cloud" {
			if m, e := x.store.Edition(h.Edition); e == nil && m.Original != "" {
				x.originals[h.Source] = m
			}
		}
	}
	if !resume {
		return
	}
	for _, c := range previous.Sources {
		if c.Status == "ok" || c.Status == "empty" {
			x.prior[c.Fingerprint] = c
		}
	}
	// Retain successful observations in original source order.
	byID := map[string]library.Hit{}
	for _, h := range previous.Hits {
		byID[h.Edition] = h
	}
	for _, o := range previous.Observations {
		h, ok := byID[o.Edition]
		if !ok {
			continue
		}
		x.run.Observations = append(x.run.Observations, o)
		route := routeFor(o.Provider)
		x.lists[route] = append(x.lists[route], h)
	}
}
func (x *simulationState) keep(t Template, reply Response) error {
	q, id := t.Query, t.Query.Provider
	profile, _ := Lookup(id)
	if q.Op == "resolve" && id == "openalex" {
		return nil
	}
	if id == "pmc_id" && len(reply.Page.Items) == 1 {
		x.checked["pmc_id"] = reply.Page.Items[0].Version == "PMC100.2" && !reply.Page.Items[0].Manuscript
		return nil
	}
	if id == "pmc_cloud" && q.Op == "locate" {
		if len(reply.Page.Items) == 1 {
			m := reply.Page.Items[0]
			x.checked["pmc_cloud"] = m.License == "CC0" && !m.Manuscript && m.ID+"."+m.Version == q.ID
		}
		return nil
	}
	if q.Op == "notices" {
		return x.applyNotices(reply.Page.Items)
	}
	if q.Op == "pdf" && len(reply.Original) > 0 {
		d, e := document.Read(context.Background(), document.Binary(), reply.Original, 0)
		if e != nil {
			return e
		}
		reply.Page.Text = d.Text
		reply.Page.Items = []Record{{ID: "PMC100", Version: "2", Title: "Shade and canopy temperature in plot A", License: "CC0", Language: "en", Type: "article"}}
	}
	var batch []library.Input
	var items []Record
	var ranks []int
	full := false
	for rank, item := range reply.Page.Items {
		if len(x.run.Observations)+len(batch) >= 600 {
			full = true
			break
		}
		if item.Status == "deleted" || item.Status == "absent" {
			continue
		}
		if item.Type == "" {
			item.Type = "article"
		}
		if item.Title == "" {
			item.Title = item.Type + " " + item.ID
		}
		if q.Op == "feed" && !strings.Contains(strings.ToLower(item.Title), "shade") && !strings.Contains(strings.ToLower(item.Title), "gölge") {
			continue
		}
		if id == "hn_official" || id == "hn_search" {
			item.Link = "https://example.org/hn/" + item.ID
		}
		if id == "tubitak" {
			item.Type = "article"
		}
		meta := library.Edition{Source: id, Native: item.ID, Title: item.Title, Date: item.Date, Basis: profile.Clock, Kind: item.Type, Language: item.Language, Link: item.Link, DOI: item.DOI, Version: item.Version, Rights: library.ExampleRights(), Note: "Authored response · " + item.Status}
		// Notice state is separate from the identity of a bibliographic
		// observation. Do not mint a fresh edition for a status-only update.
		if id == "crossref" {
			meta.Note = "Authored response · "
		} else {
			meta.Status = noticeAction(item.Status)
		}
		// Only these authored fixture relations have reviewed family links.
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
		if item.Parent == "701" {
			meta.Work = "sim-thread"
		}
		in := library.Input{Meta: meta, Text: reply.Page.Text, Original: reply.Original}
		if q.Op == "jats" {
			in.Meta.Tool = "JATS/1"
			in.Meta.Media = "application/xml"
		}
		if q.Op == "pdf" {
			in.Meta.Tool = "PDFium 8206 · glyph map/1"
			in.Meta.Media = "application/pdf"
		}
		if old, ok := x.originals[id]; ok && t.File && old.Original != library.Hash(reply.Original) {
			in.Meta.Status = "changed"
			in.Meta.Note = "Different bytes at the same location · compare this artifact with " + old.ID
			_, e := x.store.Record(library.Event{Edition: old.ID, Kind: "notice", Action: "changed", Reviewer: "fixture", Reporter: "artifact hash comparison"})
			if e != nil {
				return e
			}
		}
		batch = append(batch, in)
		items = append(items, item)
		ranks = append(ranks, rank)
	}
	if len(batch) == 0 {
		if full {
			return library.Capacity
		}
		return nil
	}
	saved, e := x.store.Import(batch)
	if e != nil {
		return e
	}
	for i, m := range saved {
		item, rank := items[i], ranks[i]
		if id == "crossref" {
			if action := noticeAction(item.Status); action != "" && action != m.Status {
				if _, e = x.store.Record(library.Event{Edition: m.ID, Kind: "notice", Action: action, Reviewer: "fixture", Reporter: "Crossref simulation", Note: strings.Join(item.References, ", ")}); e != nil {
					return e
				}
				if m, e = x.store.Edition(m.ID); e != nil {
					return e
				}
			}
		}
		route := routeFor(id)
		x.lists[route] = append(x.lists[route], library.HitFor(m, "simulated "+q.Op, "", x.now()))
		obs := observation(t, m, item, rank, x.now())
		x.run.Observations = append(x.run.Observations, obs)
	}
	if full {
		return library.Capacity
	}
	return nil
}
func noticeAction(status string) string {
	switch status {
	case "correction":
		return "corrected"
	case "retraction":
		return "retracted"
	case "expression-of-concern":
		return "concern"
	}
	return ""
}

func (x *simulationState) applyNotices(records []Record) error {
	for _, m := range records {
		action := noticeAction(m.Status)
		if action == "" {
			continue
		}
		matches, e := x.store.Search(library.Question{Query: "crossref:" + m.ID, Mode: "identifier"}, 100)
		if e != nil {
			return e
		}
		for _, h := range matches {
			if h.Status == action {
				continue
			}
			_, e = x.store.Record(library.Event{Edition: h.Edition, Kind: "notice", Action: action, Reviewer: "fixture", Reporter: "Crossref simulation", Note: strings.Join(m.References, ", ")})
			if e != nil {
				return e
			}
		}
	}
	return nil
}

func observation(t Template, m library.Edition, item Record, i int, now time.Time) library.Observation {
	q := t.Query
	p, _ := Lookup(q.Provider)
	precision := map[int]string{0: "unknown", 4: "year", 7: "month", 10: "day"}[len(item.Date)]
	if precision == "" {
		precision = "timestamp"
	}
	variant := q.Language
	if q.Tag != "" {
		variant += "/" + q.Tag
	}
	o := library.Observation{ID: library.ID("obs"), Edition: m.ID, Provider: q.Provider, Adapter: Version, Native: m.Native, Rank: q.Page*pageSize(q) + i + 1, Captured: now.UTC().Format(time.RFC3339Nano), Updated: item.Updated, Digest: library.Digest(item), Variant: variant, Fields: map[string]string{"title": m.Title, "parent": item.Parent, "license": item.License, "version": item.Version, "link": m.Link, "language": m.Language, "date": m.Date, "external": item.External, "status": item.Status, "references": strings.Join(item.References, ","), "related": strings.Join(item.Related, ",")}, Route: library.Digest(t), Rights: p.ID + "/authored-CC0", Basis: p.Clock, Kind: m.Kind, Precision: precision, Assertions: map[string]library.Assertion{}}
	if q.Op != "search" && q.Op != "newest" && q.Op != "feed" {
		o.Rank = 0
		o.Reason = q.Op + " lookup"
	}
	titlePath := map[string]string{"crossref": "/message/items/title/0", "openalex": "/results/display_name", "pmc": "article/front/article-meta/title-group/article-title", "datacite": "/data/attributes/titles/0/title", "hn_search": "/hits/title", "hn_official": "/title", "trdizin": "/items/title", "pubmed": "/result/uid/title", "europepmc": "/resultList/result/title", "zenodo": "/hits/hits/metadata/title"}[p.ID]
	if q.Op == "feed" {
		titlePath = "channel/item/title"
	}
	for k, v := range o.Fields {
		path := "record/" + k
		if k == "title" && titlePath != "" {
			path = titlePath
		}
		a := library.Assertion{Raw: v, Normal: strings.TrimSpace(v), Origin: o.ID, Path: path, Transform: mapper(p.ID), Confidence: "parsed fixture"}
		if v == "" {
			a.Omission = "absent or outside permitted fields"
		}
		o.Assertions[k] = a
	}
	return o
}

func (sc Scenario) Discover(ctx context.Context, st *library.Store, l *policy.Ledger, q library.Question, now func() time.Time, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	templates, e := sc.Preview()
	if e != nil {
		return library.Run{}, e
	}
	fail := map[string]int{}
	for _, id := range sc.Offline {
		p, _ := Lookup(id)
		fail[p.Host] = 429
	}
	gap, _ := Lookup(sc.PageGap)
	fixture := Fixture{Failures: fail, Refresh: sc.Base != "" && !sc.Resume, TwoPages: sc.TwoPages, Gap: gap.Host, ChangedPDF: sc.ChangedPDF}
	b := Broker{Ledger: l, Now: now, Wait: sleep, Transport: fixture, Authorize: func(g Grant, t Template, r *http.Request) bool {
		return (sc.allowed == nil || sc.allowed()) && g.Actor == "fixture" && g.Project == "synthetic" && g.Library == st.Library && g.Plan == library.Digest(t)
	}}
	if sc.delay > 0 && sleep != nil {
		b.Transport = timedFixture{fixture, sleep, sc.delay}
	}
	x := simulationState{store: st, now: now, lists: map[string][]library.Hit{}, prior: map[string]library.Coverage{}, originals: map[string]library.Edition{}, checked: map[string]bool{}, run: library.Run{Tick: sc.tick, ID: library.ID("run"), Base: sc.Base, Created: now().UTC().Format(time.RFC3339), Mode: "simulation"}}
	g := Grant{Actor: "fixture", Project: "synthetic", Library: st.Library, Generation: "anonymous", Run: x.run.ID, Start: now(), Expiry: now().Add(time.Minute), Limits: policy.Default(), Manual: !sc.Scheduled}
	if sc.AttemptLimit > 0 {
		g.Limits.Attempts = min(g.Limits.Attempts, sc.AttemptLimit)
	}
	if sc.Base != "" {
		prev, e := st.Run(sc.Base)
		if e != nil || prev.Mode != "simulation" || sc.Resume && (prev.Question != q.ID || !slices.Equal(q.Sources, sc.Sources)) {
			return x.run, library.Invalid
		}
		x.restore(prev, sc.Resume)
	}
	for _, first := range templates {
		route, clock := routeKey(first)
		t := first
		seen := map[string]bool{}
		for {
			id := t.Query.Provider
			key := library.Digest(t)
			if prev, ok := x.prior[key]; ok {
				if prev.Next == "" || now().UTC().Format(time.RFC3339) < prev.NextExpiry {
					prev.Attempts, prev.Bytes, prev.Credits = 0, 0, 0
					prev.Reason = "preserved from " + sc.Base
					prev.Receipts = nil
					x.run.Sources = append(x.run.Sources, prev)
					if id == "pmc_id" || id == "pmc_cloud" {
						x.checked[id] = true
					}
					if prev.Next == "" {
						break
					}
					var err error
					t, err = Follow(t, prev.Next)
					if err != nil {
						return x.run, err
					}
					continue
				}
			}
			denied := ""
			if t.File {
				if slices.Contains(sc.Sources, "pmc_id") && !x.checked["pmc_id"] {
					denied = "unresolved version"
				}
				if id == "pmc_cloud" && (!x.checked["pmc_cloud"] || !document.Available()) {
					denied = "location rights or isolated reader missing"
				}
				if old, ok := x.originals[id]; ok && !sc.ChangedPDF && denied == "" {
					if _, err := st.Read(old.ID, true); err == nil {
						route := routeFor(id)
						x.lists[route] = append(x.lists[route], library.HitFor(old, "authorized stored file", "", now()))
						x.run.Sources = append(x.run.Sources, library.Coverage{Source: id, Operation: t.Query.Op, Status: "ok", Reason: "authorized matching digest, no download", Fingerprint: key, Observed: 1})
						x.run.Observations = append(x.run.Observations, observation(t, old, Record{ID: old.Native, Version: old.Version, Type: old.Kind, Title: old.Title}, 0, now()))
						break
					}
					denied = "stored digest failed"
				}
			}
			if len(x.run.Observations) >= 600 {
				denied = "observation cap"
			}
			if denied != "" {
				x.run.Sources = append(x.run.Sources, library.Coverage{Source: id, Operation: t.Query.Op, Status: "denied", Reason: denied, Checkpoint: "unchanged"})
				break
			}
			a := grant(t, g)
			var release func()
			if t.File {
				release, e = st.Reserve(library.Growth{Staging: 25 * library.MiB, Saved: 49 * library.MiB, Journal: 32 * library.MiB, Scratch: 128 * library.MiB})
				if e != nil {
					x.run.Sources = append(x.run.Sources, library.Coverage{Source: id, Status: "denied", Reason: "insufficient capacity", Checkpoint: "unchanged"})
					break
				}
				a.Run = library.ID("file")
				a.Start = now()
				a.Expiry = now().Add(time.Minute)
			}
			reply := b.Call(ctx, a, t)
			if release != nil {
				release()
			}
			c := reply.Coverage
			c.Route = route
			c.Clock = clock
			if c.Status == "ok" || c.Status == "empty" {
				c.Checkpoint = "sample only"
				for _, item := range reply.Page.Items {
					if seen[item.ID] {
						c.Status = "partial"
						c.Reason = "repeated item or shifting page"
						break
					}
					seen[item.ID] = true
				}
			}
			if c.Status == "ok" || c.Status == "empty" || c.Status == "partial" || c.Status == "truncated" {
				if err := x.keep(t, reply); err != nil {
					c.Status = "partial"
					c.Reason = "local import, rights or reader failure"
					if err == library.Capacity {
						c.Reason = "capacity or observation cap"
					}
				}
			}
			advance := c.Next != "" && c.Status == "ok"
			if c.Next != "" || c.Status != "ok" && c.Status != "empty" {
				c.Checkpoint = "unchanged"
			}
			if advance {
				next, err := Follow(t, c.Next)
				if err != nil {
					c.Status = "partial"
					c.Reason = "page cap or invalid continuation"
					advance = false
				} else {
					t = next
				}
			} else if c.Next != "" && c.Status == "empty" {
				c.Status = "partial"
				c.Reason = "missing page"
			}
			x.run.Sources = append(x.run.Sources, c)
			if !advance {
				break
			}
		}
	}
	for _, reason := range sc.excluded {
		id, _, _ := strings.Cut(reason, " · ")
		x.run.Sources = append(x.run.Sources, library.Coverage{Source: id, Status: "disabled", Reason: reason, Checkpoint: "unchanged"})
	}
	return x.finish(q)
}

type timedFixture struct {
	fixture Fixture
	advance func(context.Context, time.Duration) error
	delay   time.Duration
}

func (f timedFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if e := f.advance(r.Context(), f.delay); e != nil {
		return nil, e
	}
	return f.fixture.RoundTrip(r)
}

func (x *simulationState) finish(q library.Question) (library.Run, error) {
	ids := []string{}
	candidates := map[string]library.Hit{}
	routes := make([]string, 0, len(x.lists))
	for route := range x.lists {
		routes = append(routes, route)
	}
	slices.Sort(routes)
	for _, route := range routes {
		for _, h := range x.lists[route] {
			if _, ok := candidates[h.Edition]; ok {
				continue
			}
			// A continuation can carry earlier results. Check rights and status
			// again, and use the original provider ranks rather than fused order.
			m, err := x.store.Edition(h.Edition)
			if err == library.Denied || err == library.Missing {
				x.run.Sources = append(x.run.Sources, library.Coverage{Source: h.Source, Status: "partial", Reason: "earlier edition no longer available"})
				continue
			}
			if err != nil {
				return x.run, err
			}
			ids = append(ids, h.Edition)
			candidates[h.Edition] = library.HitFor(m, "simulated "+h.Source, "", x.now())
		}
	}
	local, e := x.store.CandidateMatches(q, ids)
	if e == library.Capacity {
		x.run.Sources = append(x.run.Sources, library.Coverage{Source: "local", Operation: "ranking", Status: "partial", Reason: "candidate text budget exceeded · provider ranks only"})
	} else if e != nil {
		return x.run, e
	}
	rows := make([]library.RankedHit, 0, len(ids)+len(x.run.Observations))
	for id, h := range candidates {
		h.Local = local[id]
		rank := 0
		if h.Local != nil {
			rank = h.Local.Rank
		}
		candidates[id] = h
		rows = append(rows, library.RankedHit{Hit: h, Route: "local", Rank: rank})
	}
	retained := x.run.Observations[:0]
	for _, o := range x.run.Observations {
		h, ok := candidates[o.Edition]
		if !ok {
			continue
		}
		retained = append(retained, o)
		rows = append(rows, library.RankedHit{Hit: h, Route: routeFor(o.Provider), Rank: o.Rank})
	}
	x.run.Observations = retained
	x.run.Hits = library.FuseRanked(rows)
	x.run.Recipe = library.CandidateRecipe
	return x.store.Freeze(q, x.run)
}

type Node = library.ThreadNode
type Thread struct {
	Omitted  int
	Removed  []string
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
	c := library.Coverage{Source: "hn_official", Status: "ok", From: prior.Coverage.From, To: prior.Coverage.To}
	if recent {
		c.Reason = "recent sample only · no historic comments"
	}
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
				x.Pending = append(x.Pending, Node{ID: item.ID, Depth: 0})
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
		c.Receipts = append(c.Receipts, v.Receipts...)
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
			x.Removed = append(x.Removed, item.ID)
			c.Reason += " removed item"
			continue
		}
		if c.From == "" || item.Date < c.From {
			c.From = item.Date
		}
		if item.Date > c.To {
			c.To = item.Date
		}
		if !recent || item.Type == "story" && strings.Contains(strings.ToLower(item.Title+" "+item.External), strings.ToLower(terms)) {
			x.Items = append(x.Items, item)
		}
		if !recent {
			if item.Parent != "" {
				x.Pending = append(x.Pending, Node{ID: item.Parent, Depth: n.Depth + 1})
			}
			for i, child := range item.Kids {
				if i >= 100 || len(x.Pending) >= 256 {
					x.Omitted += len(item.Kids) - i
					break
				}
				x.Pending = append(x.Pending, Node{ID: child, Depth: n.Depth + 1})
			}
		}
	}
	for _, n := range x.Pending {
		if !x.Visited[n.ID] {
			c.Frontier = append(c.Frontier, n.ID)
		}
	}
	if len(c.Frontier) > 0 || x.Omitted > 0 {
		c.Status = "partial"
		c.Reason += fmt.Sprintf(" · %d unvisited", len(c.Frontier)+x.Omitted)
	}
	c.Observed = len(x.Items)
	x.Coverage = c
	return x
}
