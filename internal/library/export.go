package library

import (
	"encoding/json"
	"time"
)

type Export struct {
	Run      string `json:"run,omitempty"`
	Audience string `json:"audience,omitempty"`
	Revision int    `json:"revision"`
	Cutoff   string `json:"cutoff,omitempty"`
}
type Bundle struct {
	Schema    string            `json:"schema,omitempty"`
	Request   Export            `json:"request,omitempty"`
	Payloads  map[string]any    `json:"payloads,omitempty"`
	Hashes    map[string]string `json:"hashes,omitempty"`
	Manifest  string            `json:"manifest,omitempty"`
	Omissions []string          `json:"omissions,omitempty"`
}

const omittedQuote = "quotation omitted by rights"

// A redacted locator retains only numerical coordinates. A section name,
// printed label or user note can itself reproduce restricted words.
func omittedLocator(l Locator) Locator {
	return Locator{Paragraph: l.Paragraph, Page: l.Page, Bytes: l.Bytes, Box: l.Box, Boxes: l.Boxes, Glyphs: l.Glyphs}
}

func (s *Store) Bundle(x Export) (Bundle, error) {
	var b Bundle
	if !one(x.Audience, "local", "share") || x.Revision < 0 || x.Revision > s.Revision() {
		return b, Invalid
	}
	r, e := s.Run(x.Run)
	if e != nil {
		return b, e
	}
	q, e := s.Question(r.Question)
	if e != nil {
		return b, e
	}
	events, e := s.Events(x.Run, x.Revision)
	if e != nil {
		return b, e
	}
	if x.Cutoff == "" {
		x.Cutoff = r.Created
		for _, v := range events {
			if v.At > x.Cutoff {
				x.Cutoff = v.At
			}
		}
	}
	at, e := time.Parse(time.RFC3339, x.Cutoff)
	if e != nil {
		return b, Invalid
	}
	b = Bundle{"evidence/1", x, map[string]any{}, map[string]string{}, "", nil}
	local := x.Audience == "local"
	if local {
		b.Payloads["strategy"] = q
	} else {
		b.Omissions = append(b.Omissions, handoffOmissions...)
	}
	original := r.Hits
	labels := grouping{works: map[string]string{}, studies: map[string]string{}}
	credits := map[string]string{}
	if !local {
		r = handoffRun(r)
	}
	allowed := map[string]Edition{}
	hits := []Hit{}
	bib := []any{}
	warnings := map[string]string{}
	for _, h := range original {
		m, er := s.Edition(h.Edition)
		if er != nil {
			return b, er
		}
		if !local && !m.Rights.Redistribute {
			r.Complete = false
			r.Status = "partial"
			continue
		}
		if m.Hash != "" {
			if _, er = s.Read(m.ID, false); er != nil {
				return b, er
			}
		}
		if m.Original != "" {
			if _, er = s.Read(m.ID, true); er != nil {
				return b, er
			}
		}
		warnings[m.ID] = m.Warning(at)
		allowed[m.ID] = m
		if !local {
			h = labels.hit(h, m)
			if m.Rights.Attribution != "" {
				credits[m.ID] = m.Rights.Attribution
			}
		}
		hits = append(hits, h)
		c := map[string]any{"id": m.ID, "title": m.Title, "type": m.Kind, "version": m.Version}
		if m.Kind == "article" {
			c["type"] = "article-journal"
		}
		if m.DOI != "" {
			c["DOI"] = m.DOI
		}
		link := m.Link
		if !local {
			link = h.Link
		}
		if link != "" {
			c["URL"] = link
		}
		if m.Date != "" {
			c["issued"] = map[string]string{"raw": m.Date}
		}
		if local && len(m.CSL) > 0 {
			if json.Unmarshal(m.CSL, &c) != nil {
				return b, Damaged
			}
		}
		bib = append(bib, c)
	}
	r.Hits = hits
	records := []Event{}
	for _, v := range events {
		m, ok := allowed[v.Edition]
		if !ok && v.Edition != "" {
			continue
		}
		if !local {
			if v.Kind != "evidence" && v.Kind != "notice" && v.Kind != "relation" {
				continue
			}
			if v.Target != "" {
				if _, ok = allowed[v.Target]; !ok {
					continue
				}
			}
			v = handoffEvent(v)
		}
		if v.Kind == "evidence" && !m.Rights.Quote {
			v.Quote = ""
			v.Confirm = false
			v.Scope, v.Note = "", ""
			if l := v.Locator; l != nil {
				ptr := omittedLocator(*l)
				v.Locator = &ptr
			}
			b.Omissions = append(b.Omissions, omittedQuote)
		}
		records = append(records, v)
	}
	b.Payloads["run"] = r
	b.Payloads["csl-json"] = bib
	b.Payloads["reviews"] = records
	b.Payloads["warnings"] = warnings
	b.Payloads["report"] = searchReport(r, q, records, x.Revision, local)
	b.Payloads["control"] = b.control()
	if local {
		meta := map[string]any{}
		for id, ed := range allowed {
			meta[id] = map[string]any{"source": ed.Source, "native": ed.Native, "kind": ed.Kind, "original_sha256": ed.Original, "sha256": ed.Hash, "extractor": ed.Tool, "version": ed.Version, "permission": ed.Rights, "observed": ed.Retrieved, "date_basis": ed.Basis, "attached_to": ed.AttachedTo}
			if ed.Announcement != nil {
				meta[id].(map[string]any)["announcement"] = ed.Announcement
			}
		}
		b.Payloads["provenance"] = meta
	} else {
		b.Payloads["disclosure"] = map[string]any{"schema": "handoff/1", "credits": credits}
	}
	for k, v := range b.Payloads {
		b.Hashes[k] = Digest(v)
	}
	b.Manifest = Digest(b.Hashes)
	return b, nil
}
func Verify(b Bundle, expected string) bool {
	if b.Request.Run == "" || b.Request.Revision < 0 || !one(b.Request.Audience, "local", "share") || b.Request.Cutoff == "" || Digest(b.Payloads["control"]) != Digest(b.control()) {
		return false
	}
	for _, name := range []string{"control", "report", "run", "warnings", "reviews", "csl-json"} {
		if _, ok := b.Payloads[name]; !ok {
			return false
		}
	}
	if b.Request.Audience == "local" && (b.Payloads["strategy"] == nil || b.Payloads["provenance"] == nil) {
		return false
	}
	if b.Request.Audience == "share" && (b.Payloads["strategy"] != nil || b.Payloads["provenance"] != nil) {
		return false
	}
	if b.Schema != "evidence/1" || len(b.Payloads) != len(b.Hashes) || b.Manifest != expected || Digest(b.Hashes) != expected {
		return false
	}
	for k, v := range b.Payloads {
		if Digest(v) != b.Hashes[k] {
			return false
		}
	}
	return true
}

type Change struct {
	Family  string `json:"family,omitempty"`
	Edition string `json:"edition,omitempty"`
	Kind    string `json:"kind,omitempty"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
}

func Diff(a, b Run) []Change { return changesSince(a, b, nil) }

// A family match alone cannot identify a new dataset version. Require
// one explicit, unambiguous version per edition in the observation log.
func reportedDataVersions(r Run) map[string]string {
	versions := map[string]string{}
	for _, o := range r.Observations {
		v := o.Fields["version"]
		if o.Kind != "dataset" || v == "" {
			continue
		}
		if prior, ok := versions[o.Edition]; ok && prior != v {
			v = ""
		}
		versions[o.Edition] = v
	}
	return versions
}

func changesSince(a, b Run, lastSuccess map[string]string) []Change {
	before, after := reportedDataVersions(a), reportedDataVersions(b)
	pastProjects, currentProjects := projectFacts(a), projectFacts(b)
	pastPosts, currentPosts := stackFacts(a), stackFacts(b)
	pastFeeds, currentFeeds := feedFacts(a), feedFacts(b)
	previous := map[[2]string]map[string]bool{}
	out := []Change{}
	old := map[string]Hit{}
	families := map[string]bool{}
	seen := map[string]bool{}
	for _, h := range a.Hits {
		old[h.Edition] = h
		if v := before[h.Edition]; h.Lane == "data" && h.Family != "" && v != "" {
			key := [2]string{h.Source, h.Family}
			if previous[key] == nil {
				previous[key] = map[string]bool{}
			}
			previous[key][v] = true
		}
		families[h.Family] = true
	}
	if a.Lineage != b.Lineage {
		out = append(out, Change{Kind: "strategy changed"})
	}
	for _, h := range b.Hits {
		seen[h.Edition] = true
		prior, ok := old[h.Edition]
		kind := ""
		if !ok && one(h.Source, "neurips", "research_blog") {
			kind = "manual announcement link"
		} else if !ok && h.SelectedFile {
			kind = "selected local file"
		} else if !ok && h.Source == "local" && h.Lane != "research" {
			kind = "local file match"
		} else if !ok {
			cutoff := a.Created
			if a.Tick != nil {
				cutoff = a.Tick.At.UTC().Format(time.RFC3339)
			}
			if at := lastSuccess[h.Source]; at != "" {
				cutoff = at
			}
			through := b.Created
			if b.Tick != nil {
				through = b.Tick.At.UTC().Format(time.RFC3339)
			}
			// A journal publication can belong to an already known study.
			// Keep the family for counting, but report its publication date.
			switch {
			case len(h.Date) >= 10 && len(through) >= 10 && h.Date[:10] > through[:10]:
				kind = "newly observed · future date"
			case len(h.Date) >= 10 && len(cutoff) >= 10 && h.Date[:10] > cutoff[:10]:
				kind = "new publication"
			case h.Family != "" && families[h.Family]:
				kind = "new edition"
			case h.Date == "":
				kind = "newly observed · undated"
			case len(h.Date) < 10:
				kind = "newly observed · coarse date"
			default:
				kind = "older newly found"
			}
			if h.Lane == "data" {
				kind = "dataset linked"
				versions := previous[[2]string{h.Source, h.Family}]
				if v := after[h.Edition]; v != "" && len(versions) > 0 && !versions[v] {
					kind = "new dataset version"
				}
			}
			if h.Lane == "news" {
				kind = "news item"
			}
			if h.Lane == "discussion" {
				kind = "thread activity"
			}
			if h.Source == "github" {
				kind = map[string]string{"data": "public repository", "discussion": "project issue", "news": "project release"}[h.Lane]
			}
		} else {
			if h.SelectedFile != prior.SelectedFile {
				what := "local file match"
				if h.SelectedFile {
					what = "selected local file"
				}
				out = append(out, Change{Family: h.Family, Edition: h.Edition, Kind: what})
			}
			out = append(out, projectChanges(h, pastProjects, currentProjects)...)
			out = append(out, stackChanges(h, pastPosts, currentPosts)...)
			out = append(out, feedChanges(h, pastFeeds, currentFeeds)...)
			if h.Status != prior.Status {
				kind = h.Status
				if kind == "" {
					kind = "notice unchecked"
				}
			}
			// A file change never suppresses a concurrent retraction. A
			// title correction alone says nothing about the author's claim.
			if h.Hash != prior.Hash {
				out = append(out, Change{h.Family, h.Edition, "changed source span · inspect", prior.Status, h.Status})
			}
			if h.Title != prior.Title || h.Date != prior.Date || h.Link != prior.Link || h.Language != prior.Language {
				out = append(out, Change{h.Family, h.Edition, "metadata changed", prior.Status, h.Status})
			}
		}
		if kind != "" {
			out = append(out, Change{h.Family, h.Edition, kind, prior.Status, h.Status})
		}
	}
	current := losses(b.Sources)
	removed := map[[2]string]string{}
	for _, source := range b.Sources {
		if source.Status != "ok" {
			continue
		}
		for _, header := range source.CatalogRecords {
			if header.Deleted {
				removed[[2]string{source.Source, header.Identifier}] = header.Datestamp
			}
		}
	}
	for _, h := range a.Hits {
		if h.SelectedFile && !seen[h.Edition] {
			out = append(out, Change{Family: h.Family, Edition: h.Edition, Kind: "local selection absent"})
			continue
		}
		if c, ok := current[h.Source]; ok && !one(c.Status, "ok", "empty") {
			continue
		}
		if !seen[h.Edition] {
			if day := removed[[2]string{h.Source, h.Native}]; day != "" {
				out = append(out, Change{h.Family, h.Edition, "catalog entry removed", "listed", "deleted record · " + day})
				continue
			}
			out = append(out, Change{h.Family, h.Edition, "not observed this run", h.Status, ""})
		}
	}
	return append(out, coverageChanges(a, b)...)
}
