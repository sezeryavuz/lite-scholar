package provider

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Scenario uses only authored public terms. No caller-supplied question,
// URL or attachment can enter the fixture transport.
type Scenario struct {
	Collection    string `json:"collection,omitempty"`
	Forum         string `json:"forum,omitempty"`
	Stack         string `json:"stack,omitempty"`
	Project       string `json:"project,omitempty"`
	Extended      bool   `json:"extended,omitempty"`
	Action        string `json:"window_action,omitempty"`
	depth         int
	older         bool
	resumeUpdated bool
	Cache         bool `json:"cache,omitempty"`
	kept          map[string]library.Coverage
	rechecks      map[string]bool
	limits        *policy.Limits
	arrival       func(library.Coverage, []string)
	locations     func(LocationReview)
	due           time.Time
	progress      func(string) (library.Progress, error)
	lastAttempt   map[string]string
	excluded      []string
	Sources       []string `json:"sources,omitempty"`
	Offline       []string `json:"outages,omitempty"`
	Copy          bool     `json:"copy,omitempty"`
	CloudCopy     bool     `json:"cloud_copy,omitempty"`
	ChangedPDF    bool     `json:"changed_pdf,omitempty"`
	Base          string   `json:"base,omitempty"`
	Resume        bool     `json:"resume,omitempty"`
	TwoPages      bool     `json:"two_pages,omitempty"`
	PageGap       string   `json:"page_gap,omitempty"`
	Bilingual     bool     `json:"bilingual,omitempty"`
	Scheduled     bool     `json:"-"`
	AttemptLimit  int      `json:"-"`
	tick          *library.Tick
	allowed       func() bool
	delay         time.Duration
}

func (sc Scenario) Preview() ([]Template, error) {
	if sc.Collection != "" && !slices.Contains(sc.Sources, "oai_demo") || sc.Forum != "" && !slices.Contains(sc.Sources, "discourse_demo") || sc.Project != "" && !slices.Contains(sc.Sources, "github") || sc.Stack != "" && !slices.Contains(sc.Sources, "stack") {
		return nil, library.Invalid
	}
	if sc.Extended && (!slices.Contains(sc.Sources, "crossref") || sc.Scheduled) || sc.Action != "" && (!sc.Resume || sc.Scheduled || sc.depth == 0 || sc.Action != "continue" && sc.Action != "older") {
		return nil, library.Invalid
	}
	if sc.Cache && (sc.Scheduled || !slices.Contains(sc.Sources, "openalex") && !slices.Contains(sc.Sources, "crossref")) {
		return nil, library.Invalid
	}
	if sc.CloudCopy && (sc.Copy || !slices.Contains(sc.Sources, "pmc_cloud")) || sc.Copy && !slices.Contains(sc.Sources, "pmc") ||
		sc.ChangedPDF && !sc.CloudCopy || sc.Scheduled && (sc.CloudCopy || sc.Copy) || sc.Resume && sc.Base == "" {
		return nil, library.Invalid
	}
	if sc.PageGap != "" && (!sc.TwoPages || !slices.Contains(sc.Sources, sc.PageGap) || sc.PageGap != "crossref" && sc.PageGap != "hn_search" && sc.PageGap != "doaj" && sc.PageGap != "oai_demo") {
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
			if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) {
				out = append(out, mustTemplate(Query{Provider: id, Op: "notices", ID: "10.0000/plot-a"}))
			}
		case "datacite", "zenodo":
			out = append(out, sc.depositPlan(id)...)
			continue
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
		case "arxiv":
			// A bounded re-read sorted by last change overlaps the previous
			// sample. Revisit the exact authored version as a separate lookup.
			if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) {
				out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "2601.00001v2"}))
			}
			q.Terms = `(ti:shade OR abs:"shaded canopy") AND cat:cs.LG`
		case "openml":
			if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) && !sc.Scheduled {
				out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "12"}))
			}
			// A dataset name and tag stay identical across query languages.
			out = append(out, mustTemplate(Query{Provider: id, Op: "search", Terms: "Canopy-demo", Tag: "canopy"}))
			continue
		case "openaire":
			if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) && !sc.Scheduled {
				out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "10.0000/outdoor-16"}))
			}
			q.From, q.To = "2024-01-01", "2026-12-10"
		case "stack":
			templates, e := stackTemplates(sc)
			if e != nil {
				return nil, e
			}
			out = append(out, templates...)
			continue
		case "europepmc":
			out = append(out, literaturePlan(sc.Bilingual, sc.Base != "" && (!sc.Resume || sc.rechecks[id]))...)
			continue
		case "trdizin":
			if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) {
				out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: "10.0000/kent"}))
			}
			q.From, q.To = "2024-01-01", "2026-12-31"
			q.Terms, q.Language = "gölge yaprak sıcaklığı", "tr"
			if sc.Bilingual {
				out = append(out, mustTemplate(q))
				q.Terms, q.Language = "shade leaf temperature", "en"
			}
		case "pubmed":
			out = append(out, biomedicalPlan(sc.Bilingual)...)
			continue
		case "unpaywall":
			q = Query{Provider: id, Op: "locate", ID: "10.0000/plot-a"}
		case "opencitations":
			q = Query{Provider: id, Op: "incoming", ID: "10.0000/plot-a"}
		case "oai_demo":
			templates, e := instituteTemplates(sc)
			if e != nil {
				return nil, e
			}
			out = append(out, templates...)
			continue
		case "doaj":
			q = Query{Provider: id, Op: "pages", Clock: "datestamp", From: "2026-11-01", To: "2026-11-11", Terms: "shade OR gölge"}
		case "github":
			templates, e := projectTemplates(sc)
			if e != nil {
				return nil, e
			}
			out = append(out, templates...)
			continue
		default:
			if !profile.feed() {
				return nil, library.Denied
			}
			q = Query{Provider: id, Op: "feed"}
			if id == "discourse_demo" {
				q.ID = sc.Forum
			}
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
	if sc.older {
		for _, t := range slices.Clone(out) {
			q := t.Query
			if q.Op != "search" || q.Provider != "openalex" && q.Provider != "crossref" {
				continue
			}
			q.From, q.To, q.Clock = "2023-01-01", "2023-12-31", "older"
			older, e := Translate(q)
			if e != nil {
				return nil, e
			}
			out = append(out, older)
		}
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
	feeds     map[string]feedSample
	release   releaseCheck
	pubmed    map[string]summaryPlan
	store     *library.Store
	run       library.Run
	lists     map[string][]library.Hit
	prior     map[string]library.Coverage
	originals map[string]library.Edition
	checked   map[string]bool
	now       func() time.Time
}

func (x *simulationState) restore(previous library.Run, prior map[string]library.Coverage) {
	for _, h := range previous.Hits {
		if h.Source == "pmc" || h.Source == "pmc_cloud" {
			if m, e := x.store.Edition(h.Edition); e == nil && m.Original != "" {
				x.originals[h.Source] = m
			}
		}
	}
	if prior == nil {
		return
	}
	x.prior = prior
	// Retain successful observations in original source order.
	byID := map[string]library.Hit{}
	for _, h := range previous.Hits {
		byID[h.Edition] = h
	}
	for _, o := range previous.Observations {
		if _, ok := x.prior[o.Route]; !ok {
			continue
		}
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
	if id == "oai_demo" && instituteControl(q.Op) {
		return nil
	}
	if id == "github" && q.Op == "tag" {
		return x.bindTag(t, reply.Page)
	}
	profile, _ := Lookup(id)
	if profile.Retention == "transient" || profile.Retention == "blocked" {
		return library.Denied
	}
	if id == "pubmed" && q.Op == "search" {
		return nil
	}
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
		titles := strings.ToLower(item.Title + " " + strings.Join(item.OtherTitles, " "))
		if q.Op == "feed" && (item.Feed == nil || item.Feed.Match == "") {
			continue
		}
		if id == "oai_demo" && (item.Repository == nil || item.Repository.Match == "") {
			continue
		}
		if id == "doaj" && !strings.Contains(titles, "shade") && !strings.Contains(titles, "gölge") {
			continue
		}
		if id == "hn_official" || id == "hn_search" {
			item.Link = "https://example.org/hn/" + item.ID
		}
		meta := library.Edition{Source: id, Native: item.ID, Title: item.Title, Date: item.Date, Basis: profile.Clock, Kind: item.Type, Language: item.Language, Link: item.Link, DOI: item.DOI, Version: item.Version, Rights: library.ExampleRights(), Note: "Authored response · " + item.Status}
		if item.Feed != nil {
			keepFeed(&meta, t, item)
		}
		if item.Repository != nil {
			keepInstitution(&meta, item)
		}
		if item.Post != nil {
			keepStack(&meta, item)
		}
		if item.Project != nil {
			keepProject(&meta, item)
		}
		if item.Product != nil {
			keepProduct(&meta, item)
		}
		if item.Dataset != nil {
			keepDataset(&meta, item)
		}
		if item.Deposit != nil {
			keepDeposit(&meta, item)
		}
		if id == "europepmc" && item.Life != nil {
			keepLifeIndex(&meta, item)
		}
		if id == "trdizin" && item.Index != nil {
			meta.Work = "trdizin:" + item.ID
			meta.Link = "https://example.org/tr/" + item.ID
			meta.Basis = "publication year"
			meta.Note = "TR Dizin · " + item.ID + " · " + strings.Join(item.OtherTitles, " · ")
		}
		if id == "pubmed" && item.Citation != nil {
			keepCitation(&meta, item)
		}
		if id == "arxiv" && item.Preprint != nil {
			keepPreprint(&meta, item)
		}
		if id == "doaj" {
			meta.Basis = "publication"
			meta.Note = "Directory activity · " + item.Updated + " · open feed may lag by 30 days"
		}
		// Notice state is separate from the identity of a bibliographic
		// observation. Do not mint a fresh edition for a status-only update.
		if id == "crossref" {
			meta.Note = "Authored response · "
		} else if id != "pubmed" && id != "trdizin" && id != "openml" {
			meta.Status = noticeAction(item.Status)
		}
		// Only these authored fixture relations have reviewed family links.
		switch id + ":" + item.ID {
		case "crossref:10.0000/plot-a", "openalex:W100", "pmc:PMC100", "pmc_cloud:PMC100":
			meta.Work = "sim-A"
			meta.Study = "trial-A"
		case "crossref:10.0000/orchard", "openalex:W105":
			meta.Work = "sim-orchard"
		case "crossref:10.0000/plot-b":
			meta.Work = "sim-B"
			meta.Note = "Contrary title · text unavailable"
		case "hn_official:701", "hn_official:702", "hn_search:701", "hn_search:702":
			meta.Work = "sim-thread"
		}
		if (id == "hn_official" || id == "hn_search") && item.Parent == "701" {
			meta.Work = "sim-thread"
		}
		in := library.Input{Meta: meta, Text: reply.Page.Text, Original: reply.Original}
		if q.Op == "jats" {
			in.Meta.Tool = "JATS/1"
			in.Meta.Media = "application/xml"
		}
		if q.Op == "pdf" {
			in.Meta.Tool = document.PDFTool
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
		if id == "crossref" || id == "pubmed" || id == "trdizin" || id == "openml" {
			if action := noticeAction(item.Status); action != "" && action != m.Status {
				reporter, note := "Crossref simulation", strings.Join(item.References, ", ")
				if id == "pubmed" {
					reporter, note = "PubMed simulation", "PMID "+item.ID+" · Retracted Publication"
				}
				if id == "openml" {
					reporter, note = "OpenML simulation", "Dataset "+item.ID+" · version "+item.Version+" deactivated"
				}
				if id == "trdizin" {
					reporter, note = "TR Dizin simulation", "Publication "+item.ID+" · RETRACTED"
				}
				if _, e = x.store.Record(library.Event{Edition: m.ID, Kind: "notice", Action: action, Reviewer: "fixture", Reporter: reporter, Note: note}); e != nil {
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
		if item.Feed != nil {
			first, err := x.store.FirstSeen(m)
			if err != nil {
				return err
			}
			feedFields(&obs, t, item, m, first)
		}
		if item.Repository != nil {
			institutionFields(&obs, t, m, item)
		}
		if parent, ok := x.pubmed[q.Language]; id == "pubmed" && ok && parent.search != "" && q.Op == "resolve" {
			obs.Rank = parent.offset + rank + 1
			obs.Reason = "ESearch order · ESummary citation"
			obs.Fields["selection_fingerprint"] = parent.search
			obs.Assertions["selection_fingerprint"] = library.Assertion{Raw: parent.search, Normal: parent.search, Origin: obs.ID, Path: "/esearchresult/idlist/" + strconv.Itoa(rank), Transform: mapper(id), Confidence: "matched approved batch"}
		}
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
	case "deactivated":
		return "changed"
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
	if item.Product != nil {
		productFields(&o, item)
	}
	if item.Deposit != nil {
		depositFields(&o, q, item)
	}
	if p.ID == "europepmc" && item.Life != nil {
		literatureFields(&o, item)
		if q.Clock != "" {
			o.Variant += "/" + q.Clock
		}
	}
	if p.ID == "trdizin" && item.Index != nil {
		nationalObservation(&o, item)
	}
	if p.ID == "pubmed" && item.Citation != nil {
		citationAssertions(&o, item)
	}
	if p.ID == "arxiv" && item.Preprint != nil {
		preprintAssertions(&o, item)
	}
	if p.ID == "doaj" {
		o.Fields["journal"] = item.Journal
		o.Fields["issn"] = strings.Join(item.Serials, ",")
		o.Fields["other_titles"] = strings.Join(item.OtherTitles, " · ")
		o.Fields["datestamp"] = item.Updated
		o.Fields["doi"] = item.DOI
	}
	if q.Op != "search" && q.Op != "newest" && q.Op != "feed" {
		o.Rank = 0
		o.Reason = q.Op + " lookup"
	}
	if item.Post != nil {
		stackFields(&o, q, item, i)
	}
	if item.Project != nil {
		projectFields(&o, q, item, i)
	}
	if item.Dataset != nil {
		mlObservation(&o, q, item)
	}
	titlePath := map[string]string{"crossref": "/message/items/title/0", "openalex": "/results/display_name", "pmc": "article/front/article-meta/title-group/article-title", "datacite": "/data/attributes/titles/0/title", "hn_search": "/hits/title", "hn_official": "/title", "trdizin": "/items/title", "europepmc": "/resultList/result/title", "zenodo": "/hits/hits/metadata/title"}[p.ID]
	if q.Op == "feed" {
		titlePath = "channel/item/title"
	}
	for k, v := range o.Fields {
		path := "record/" + k
		if p.ID == "pubmed" {
			path = citationPath(item, k)
		}
		if p.ID == "arxiv" {
			path = preprintPath(k)
		}
		if p.ID == "doaj" {
			switch k {
			case "title", "other_titles":
				path = "ListRecords/record/metadata/oai_dc:dc/dc:title"
			case "journal", "issn":
				path = "ListRecords/record/metadata/oai_dc:dc/dc:source"
			case "datestamp":
				path = "ListRecords/record/header/datestamp"
			case "doi", "link":
				path = "ListRecords/record/metadata/oai_dc:dc/dc:identifier"
			case "date", "language":
				path = "ListRecords/record/metadata/oai_dc:dc/dc:" + k
			}
		}
		if k == "title" && titlePath != "" {
			path = titlePath
		}
		a := library.Assertion{Raw: v, Normal: strings.TrimSpace(v), Origin: o.ID, Path: path, Transform: mapper(p.ID), Confidence: "parsed fixture"}
		if p.ID == "europepmc" && item.Life != nil {
			literatureAssertion(&a, k, item)
		}
		if item.Deposit != nil {
			depositAssertion(&a, k, q, item)
		}
		if item.Post != nil {
			stackAssertion(&a, k, item)
		}
		if item.Project != nil {
			projectAssertion(&a, k, q, item)
		}
		if item.Product != nil {
			productAssertion(&a, k, item)
		}
		if item.Dataset != nil {
			mlAssertion(&a, k, q, item)
		}
		if p.ID == "trdizin" && item.Index != nil {
			nationalAssertion(&a, k, q, item)
		}
		if p.ID == "arxiv" {
			switch k {
			case "link":
				a.Raw = item.ID
				a.Transform = mapper(p.ID) + " · synthetic link"
			case "version", "base_id":
				a.Raw = item.ID
			}
		}
		if p.ID == "pubmed" && item.Citation != nil {
			switch k {
			case "date":
				a.Raw = item.Citation.Publication
			case "link":
				a.Raw = item.ID
				a.Transform = mapper(p.ID) + " · synthetic link"
			case "status":
				a.Raw = strings.Join(item.Citation.Types, " · ")
			case "language":
				if len(item.Citation.Languages) > 0 {
					a.Raw = item.Citation.Languages[0]
				}
			}
		}
		if v == "" {
			a.Omission = "absent or outside permitted fields"
		}
		o.Assertions[k] = a
	}
	return o
}

func (sc Scenario) Discover(ctx context.Context, st *library.Store, l *policy.Ledger, q library.Question, now func() time.Time, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	if sc.Resume && sc.kept == nil {
		bound, e := sc.ForRecovery(st)
		if e != nil {
			return library.Run{}, e
		}
		sc = bound
	}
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
	fixture := Fixture{Extended: sc.Extended, Failures: fail, Refresh: sc.Base != "" && (!sc.Resume || sc.resumeUpdated), TwoPages: sc.TwoPages, Gap: gap.Host, ChangedPDF: sc.ChangedPDF}
	b := Broker{Ledger: l, Now: now, Wait: sleep, Transport: fixture, Authorize: func(g Grant, t Template, r *http.Request) bool {
		return (sc.allowed == nil || sc.allowed()) && g.Actor == "fixture" && g.Project == "synthetic" && g.Library == st.Library && g.Plan == library.Digest(t)
	}}
	if sc.delay > 0 && sleep != nil {
		b.Transport = timedFixture{fixture, sleep, sc.delay}
	}
	x := simulationState{store: st, now: now, lists: map[string][]library.Hit{}, prior: map[string]library.Coverage{}, originals: map[string]library.Edition{}, checked: map[string]bool{}, run: library.Run{Tick: sc.tick, ID: library.ID("run"), Base: sc.Base, Created: now().UTC().Format(time.RFC3339), Mode: "simulation"}}
	x.run.FixturePhase = "initial"
	if fixture.Refresh {
		x.run.FixturePhase = "refresh"
	}
	g := Grant{Actor: "fixture", Project: "synthetic", Library: st.Library, Generation: "anonymous", Run: x.run.ID, Start: now(), Expiry: now().Add(time.Minute), Limits: policy.Default(), Manual: !sc.Scheduled}
	if sc.limits != nil {
		g.Limits = g.Limits.Clamp(*sc.limits)
	}
	if sc.AttemptLimit > 0 {
		g.Limits.Attempts = min(g.Limits.Attempts, sc.AttemptLimit)
	}
	if sc.Base != "" {
		prev, e := st.Run(sc.Base)
		if e != nil || prev.Mode != "simulation" || sc.Resume && (prev.Question != q.ID || !slices.Equal(q.Sources, sc.Sources)) {
			return x.run, library.Invalid
		}
		x.restore(prev, sc.kept)
		if !sc.Resume && prev.Question == q.ID && prev.Lineage == library.Digest(q) {
			x.feeds = map[string]feedSample{}
			for _, t := range templates {
				if t.Query.Op == "feed" {
					x.feeds[t.Query.Provider] = feedHistory(t, prev)
				}
				if t.Query.Provider == "github" && t.Query.Op == "releases" {
					x.release = releaseTime(t, prev)
				}
			}
		}
	}
	if sc.Extended || sc.older {
		x.run.Manual = &library.ManualWindow{Depth: sc.Depth(), Extended: sc.Extended, Older: sc.older, Action: sc.Action}
	}
	x.passes(ctx, sc, &b, g, templates)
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
		c.Shared = c.Shared || v.Coverage.Shared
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
