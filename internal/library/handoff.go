// SPDX-License-Identifier: Apache-2.0
package library

import (
	"encoding/json"
	"strconv"
	"strings"
)

var handoffOmissions = []string{"private strategy, accounts, personal fields and notes", "unapproved records, imported URLs, private labels and route parameters", "free-form coverage messages and ranking details"}

// A new private field must never expand a redacted export by default. Keep
// the coverage outcome and denominators without emitting route parameters,
// free-form messages, receipt IDs, search timing or other snapshot keys.
func handoffRun(r Run) Run {
	out := Run{ID: r.ID, Created: r.Created, Revision: r.Revision, Mode: r.Mode, Recipe: r.Recipe, Status: r.Status, Complete: r.Complete}
	for _, c := range r.Sources {
		item := Coverage{
			Source: c.Source, Operation: c.Operation, Clock: c.Clock, Page: c.Page,
			HTTP: c.HTTP, Status: c.Status, Attempts: c.Attempts, Observed: c.Observed,
			Skipped: c.Skipped, Total: c.Total, Bytes: c.Bytes, Credits: c.Credits,
			Preserved: c.Preserved, Shared: c.Shared,
		}
		if item.HTTP == 0 && item.Status == "throttled" && strings.HasPrefix(c.Reason, "429 · ") {
			item.HTTP = 429
		}
		out.Sources = append(out.Sources, item)
	}
	return out
}

// The relationship survives within this file. Do not publish the study
// names, native keys or work labels used to group the editions locally.
type grouping struct {
	works, studies map[string]string
}

func groupID(index map[string]string, prefix, key string) string {
	if key == "" {
		return ""
	}
	if index[key] == "" {
		index[key] = prefix + strconv.Itoa(len(index)+1)
	}
	return index[key]
}
func (g grouping) hit(h Hit, m Edition) Hit {
	out := Hit{Edition: h.Edition, Lane: h.Lane, Title: h.Title, Date: h.Date, Language: h.Language, Status: h.Status, Source: h.Source, Hash: h.Hash,
		Family: groupID(g.works, "work-", h.Family), Study: groupID(g.studies, "study-", h.Study)}
	// An unranked manual choice must remain distinguishable from a match.
	out.SelectedFile = h.SelectedFile && h.Source == "local"
	// Imported URLs can encode the owner's search history or an opaque
	// private path even when safe to render in a personal library.
	if !one(m.Source, "local", "csl", "bibtex", "ris") && strings.HasPrefix(m.Link, "https://example.org/") && validEditionLink(m) {
		out.Link = m.Link
	}
	return out
}

func handoffEvent(v Event) Event {
	out := Event{Kind: v.Kind, ID: v.ID, Edition: v.Edition, At: v.At}
	switch v.Kind {
	case "relation":
		out.Action, out.Target = v.Action, v.Target
	case "notice":
		out.Action, out.Occurred = v.Action, v.Occurred
	case "evidence":
		out.Original, out.Hash, out.Quote, out.QuoteHash, out.Confirm = v.Original, v.Hash, v.Quote, v.QuoteHash, v.Confirm
		out.Regions = v.Regions
		if l := v.Locator; l != nil {
			loc := omittedLocator(*l)
			loc.Section, loc.Printed = l.Section, l.Printed
			loc.Table, loc.Caption, loc.Row, loc.Column = l.Table, l.Caption, l.Row, l.Column
			loc.Unit, loc.Footnote = l.Unit, l.Footnote
			out.Locator = &loc
		}
	}
	return out
}

// Validate the shape of current redacted bundles even if someone edited
// fields and recomputed the embedded hashes. A trusted external digest is
// still required to authenticate the particular file.
func checkHandoff(b Bundle, r Run, events []Event) bool {
	if len(b.Payloads) != 7 || len(b.Omissions) < len(handoffOmissions) {
		return false
	}
	for i, omission := range b.Omissions {
		if i < len(handoffOmissions) && omission != handoffOmissions[i] || i >= len(handoffOmissions) && omission != omittedQuote {
			return false
		}
	}
	type disclosure struct {
		Schema  string            `json:"schema"`
		Credits map[string]string `json:"credits"`
	}
	var policy disclosure
	if json.Unmarshal(JSON(b.Payloads["disclosure"]), &policy) != nil || policy.Schema != "handoff/1" || policy.Credits == nil || Digest(policy) != Digest(b.Payloads["disclosure"]) {
		return false
	}
	public := handoffRun(r)
	public.Hits = []Hit{}
	visible := map[string]bool{}
	g := grouping{works: map[string]string{}, studies: map[string]string{}}
	for _, h := range r.Hits {
		visible[h.Edition] = true
		m := Edition{Source: h.Source, Link: h.Link}
		if h.Source == "fixture" && h.Lane == "discussion" {
			m.Kind = "story"
			m.Native = strings.TrimPrefix(h.Link, "https://example.org/hn/item?id=")
		}
		public.Hits = append(public.Hits, g.hit(h, m))
	}
	for id := range policy.Credits {
		if !visible[id] {
			return false
		}
	}
	if Digest(public) != Digest(b.Payloads["run"]) || Digest(searchReport(public, Question{}, nil, b.Request.Revision, false)) != Digest(b.Payloads["report"]) {
		return false
	}
	safe := []Event{}
	for _, v := range events {
		if !one(v.Kind, "relation", "notice", "evidence") || !visible[v.Edition] || v.Kind == "relation" && !visible[v.Target] {
			return false
		}
		safe = append(safe, handoffEvent(v))
	}
	if Digest(safe) != Digest(b.Payloads["reviews"]) {
		return false
	}
	var warnings map[string]string
	var bib []map[string]any
	if json.Unmarshal(JSON(b.Payloads["warnings"]), &warnings) != nil || len(warnings) != len(visible) || json.Unmarshal(JSON(b.Payloads["csl-json"]), &bib) != nil || len(bib) != len(visible) {
		return false
	}
	for i, h := range r.Hits {
		c := bib[i]
		if _, ok := warnings[h.Edition]; !ok || c["id"] != h.Edition || c["title"] != h.Title || c["URL"] != nil && c["URL"] != h.Link {
			return false
		}
		for k, v := range c {
			switch k {
			case "id", "type", "title", "version", "URL", "DOI":
				if _, ok := v.(string); !ok {
					return false
				}
			case "issued":
				if Digest(v) != Digest(map[string]string{"raw": h.Date}) {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}
