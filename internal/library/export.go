package library

import (
	"encoding/json"
	"strings"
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
		b.Omissions = []string{"private strategy, accounts, personal fields and notes", "unapproved records, text and route parameters"}
		r.Observations = nil
		r.Context = nil
		r.Tick = nil
		r.Question = ""
		r.Lineage = ""
		r.Index = ""
		for i := range r.Sources {
			r.Sources[i].Request = ""
			r.Sources[i].Receipts = nil
			r.Sources[i].Fingerprint = ""
			r.Sources[i].Validator = ""
			r.Sources[i].Next = ""
			r.Sources[i].Frontier = nil
		}
	}
	allowed := map[string]Edition{}
	hits := []Hit{}
	bib := []any{}
	warnings := map[string]string{}
	for _, h := range r.Hits {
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
			h.Why = "match details omitted"
			h.Native = ""
		}
		hits = append(hits, h)
		c := map[string]any{"id": m.ID, "title": m.Title, "type": m.Kind, "version": m.Version}
		if m.Kind == "article" {
			c["type"] = "article-journal"
		}
		if m.DOI != "" {
			c["DOI"] = m.DOI
		}
		if m.Link != "" {
			c["URL"] = m.Link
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
			v.Reviewer = ""
			v.Reason = ""
			v.Note = ""
			v.Scope = ""
			v.Reporter = ""
			v.Link = ""
			v.Rule = ""
			v.Prior = ""
			if v.Locator != nil {
				ptr := *v.Locator
				ptr.Note = ""
				if !m.Rights.Quote {
					ptr.Caption = ""
					ptr.Row = ""
					ptr.Column = ""
					ptr.Section = ""
					ptr.Table = ""
					ptr.Unit = ""
				}
				v.Locator = &ptr
			}
		}
		if v.Kind == "evidence" && !m.Rights.Quote {
			v.Quote = ""
			v.Confirm = false
			b.Omissions = append(b.Omissions, "quotation omitted by rights")
		}
		records = append(records, v)
	}
	b.Payloads["run"] = r
	b.Payloads["csl-json"] = bib
	b.Payloads["reviews"] = records
	b.Payloads["warnings"] = warnings
	b.Payloads["report"] = map[string]any{"strategy_review": "pending", "deduplication": "source + edition + material fingerprint/1", "databases": r.Sources, "observations": len(r.Observations), "editions": len(hits), "limitations": "Coverage reflects the selected routes and cutoff. No scientific verdict.", "contacts": "none", "browsing": "none", "registry_search": "none"}
	for k, v := range b.Payloads {
		b.Hashes[k] = Digest(v)
	}
	b.Manifest = Digest(b.Hashes)
	return b, nil
}
func Verify(b Bundle, expected string) bool {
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

func Diff(a, b Run) []Change {
	out := []Change{}
	old := map[string]Hit{}
	families := map[string]bool{}
	seen := map[string]bool{}
	for _, h := range a.Hits {
		old[h.Edition] = h
		families[h.Family] = true
	}
	if a.Lineage != b.Lineage {
		out = append(out, Change{Kind: "strategy changed"})
	}
	for _, h := range b.Hits {
		seen[h.Edition] = true
		prior, ok := old[h.Edition]
		kind := ""
		if !ok {
			switch {
			case families[h.Family]:
				kind = "new edition"
			case h.Date == "":
				kind = "newly observed · undated"
			case len(h.Date) < 10:
				kind = "newly observed · coarse date"
			case h.Date[:10] > a.Created[:10]:
				kind = "new publication"
			default:
				kind = "older newly found"
			}
			if h.Lane == "data" {
				kind = "dataset linked"
			}
			if h.Lane == "discussion" {
				kind = "thread activity"
			}
		} else if h.Hash != prior.Hash {
			kind = "changed source span · inspect"
		} else if h.Status != prior.Status {
			kind = h.Status
		} else if h.Title != prior.Title {
			kind = "metadata changed"
		}
		if kind != "" {
			out = append(out, Change{h.Family, h.Edition, kind, prior.Status, h.Status})
		}
	}
	for _, h := range a.Hits {
		if !seen[h.Edition] {
			out = append(out, Change{h.Family, h.Edition, "not observed this run", h.Status, ""})
		}
	}
	for _, c := range b.Sources {
		prev := ""
		for _, p := range a.Sources {
			if p.Source == c.Source {
				prev = p.Status
			}
		}
		if !one(c.Status, "ok", "empty") {
			out = append(out, Change{Family: c.Source, Kind: "coverage gap", From: prev, To: strings.TrimSpace(c.Status + " " + c.Reason)})
		} else if prev != "" && !one(prev, "ok", "empty") {
			out = append(out, Change{Family: c.Source, Kind: "coverage recovered", From: prev, To: c.Status})
		}
	}
	return out
}
