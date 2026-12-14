package library

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

type Group struct {
	Key       string   `json:"key,omitempty"`
	Lane      string   `json:"lane,omitempty"`
	Editions  []string `json:"editions,omitempty"`
	Preferred string   `json:"preferred,omitempty"`
	Studies   []string `json:"studies,omitempty"`
}
type Suggestion struct {
	Edition string `json:"edition,omitempty"`
	Target  string `json:"target,omitempty"`
	Reason  string `json:"reason,omitempty"`
}
type Finding struct {
	Kind         string   `json:"source_type,omitempty"`
	Version      string   `json:"edition_version,omitempty"`
	Paired       bool     `json:"in_reviewed_pair,omitempty"`
	BindingIssue string   `json:"binding_issue,omitempty"`
	Claim        Event    `json:"claim,omitempty"`
	Warning      string   `json:"warning,omitempty"`
	Study        string   `json:"study,omitempty"`
	Method       string   `json:"method,omitempty"`
	Verified     []string `json:"verified,omitempty"`
}
type Findings struct {
	CitationCounts []CitationCount `json:"citation_counts,omitempty"`
	PairedUnits    int             `json:"units_in_reviewed_pairs"`
	Issues         []ReviewIssue   `json:"issues,omitempty"`
	Withheld       int             `json:"withheld_claims"`
	Revision       int             `json:"revision"`
	Families       []Group         `json:"families,omitempty"`
	StudyCount     int             `json:"linked_study_units"`
	Independent    int             `json:"reviewed_replication_pairs"`
	Unassigned     int             `json:"unassigned_research_editions"`
	Cards          []Finding       `json:"cards,omitempty"`
	Links          []Event         `json:"links,omitempty"`
	Suggestions    []Suggestion    `json:"suggestions,omitempty"`
	More           int             `json:"more,omitempty"`
	Dates          []TimeRow       `json:"timeline,omitempty"`
	Attention      AttentionReport `json:"attention,omitempty"`
}
type clusters map[string]string

func (c clusters) root(id string) string {
	if c[id] == "" {
		c[id] = id
	}
	if c[id] != id {
		c[id] = c.root(c[id])
	}
	return c[id]
}
func (c clusters) union(a, b string) {
	a, b = c.root(a), c.root(b)
	if a > b {
		a, b = b, a
	}
	c[b] = a
}
func pair(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "/" + b
}

func (s *Store) Findings(r Run, revision int) (Findings, error) {
	out := Findings{Revision: revision}
	if revision < 0 || revision > s.Revision() {
		return out, Invalid
	}
	review, err := s.ReviewView(r.ID, revision)
	if err != nil {
		return out, err
	}
	out.Issues, out.Withheld = review.Issues, review.Withheld
	events := review.Events
	editions := map[string]Edition{}
	for _, h := range r.Hits {
		m, e := s.Edition(h.Edition)
		if e != nil {
			return out, e
		}
		editions[m.ID] = m
	}
	split := map[string]int{}
	active := map[string]int{}
	prior := map[string]bool{}
	for i, v := range events {
		if v.Prior != "" {
			prior[v.Prior] = true
		}
		if v.Kind != "relation" || editions[v.Edition].ID == "" || editions[v.Target].ID == "" {
			continue
		}
		if v.Action == "split" {
			split[v.Edition] = i + 1
		}
		active[pair(v.Edition, v.Target)] = i + 1
		out.Links = append(out.Links, v)
	}
	families, units := clusters{}, clusters{}
	for id, m := range editions {
		if split[id] > 0 {
			continue
		}
		if m.Work != "" {
			families.union(id, "work:"+m.Work)
		}
		if m.Study != "" && m.Lane() == "research" {
			units.union(id, "trial:"+m.Study)
		}
	}
	preferred := map[string]int{}
	studied := map[string]bool{}
	for id, m := range editions {
		if m.Study != "" && split[id] == 0 && m.Lane() == "research" {
			studied[id] = true
		}
	}
	var assessed []Event
	for i, v := range events {
		if v.Kind != "relation" || prior[v.ID] || split[v.Edition] > i || split[v.Target] > i {
			continue
		}
		a, b := editions[v.Edition], editions[v.Target]
		if a.ID == "" || b.ID == "" {
			continue
		}
		switch v.Action {
		case "preprint_of", "supersedes", "same_work":
			if a.Lane() == b.Lane() {
				families.union(a.ID, b.ID)
			}
		case "same_study":
			if a.Lane() == "research" && b.Lane() == "research" {
				units.union(a.ID, b.ID)
				studied[a.ID] = true
				studied[b.ID] = true
			}
		case "prefer":
			preferred[a.ID] = i + 1
		case "independent_replication":
			assessed = append(assessed, v)
		}
	}
	paired := map[string]bool{}
	reviewed := map[string]bool{}
	for _, v := range assessed {
		a, b := editions[v.Edition], editions[v.Target]
		if a.Lane() == "research" && b.Lane() == "research" && families.root(a.ID) != families.root(b.ID) && units.root(a.ID) != units.root(b.ID) {
			if adverse(a.Status) || adverse(b.Status) {
				continue
			}
			reviewed[pair(units.root(a.ID), units.root(b.ID))] = true
			paired[units.root(a.ID)], paired[units.root(b.ID)] = true, true
			studied[a.ID] = true
			studied[b.ID] = true
		}
	}
	out.Independent = len(reviewed)
	out.PairedUnits = len(paired)
	roots := map[string]bool{}
	groups := map[string]int{}
	for _, h := range r.Hits {
		id := h.Edition
		label := families.root(id)
		idx, ok := groups[label]
		if !ok {
			idx = len(out.Families)
			groups[label] = idx
			out.Families = append(out.Families, Group{Key: label, Lane: h.Lane})
		}
		g := &out.Families[idx]
		g.Editions = append(g.Editions, id)
		if preferred[id] > preferred[g.Preferred] && !adverse(editions[id].Status) {
			g.Preferred = id
		}
		if h.Lane == "research" {
			if studied[id] {
				k := units.root(id)
				roots[k] = true
				if !slices.Contains(g.Studies, k) {
					g.Studies = append(g.Studies, k)
				}
			} else {
				out.Unassigned++
			}
		}
	}
	out.StudyCount = len(roots)
	evidence := map[string]Event{}
	for _, ev := range events {
		if ev.Kind == "evidence" && !prior[ev.ID] {
			evidence[ev.ID] = ev
		}
	}
	for _, ev := range events {
		if ev.Kind != "claim" || prior[ev.ID] {
			continue
		}
		m := editions[ev.Edition]
		f := Finding{Claim: ev, Method: "methodology pending review"}
		if m.ID != "" {
			f.Warning = m.Warning(s.Now())
			f.Kind, f.Version = m.Kind, m.Version
		}
		if studied[ev.Edition] {
			f.Study = units.root(ev.Edition)
			f.Paired = paired[f.Study]
		}
		if !claimContext(ev, m) {
			f.BindingIssue = "Check the original snapshot, source type, statement and rationale."
			out.Cards = append(out.Cards, f)
			continue
		}
		if ev.Methods != "" {
			f.Method = "reviewer method note"
		}
		seen := map[string]bool{}
		for _, id := range ev.Evidence {
			if seen[id] {
				f.BindingIssue = "The same citation was supplied twice."
				f.Verified = nil
				break
			}
			seen[id] = true
			v := evidence[id]
			if v.ID != "" && v.Edition == ev.Edition && v.Confirm && v.Run == ev.Run {
				f.Verified = append(f.Verified, id)
			}
		}
		out.Cards = append(out.Cards, f)
	}
	// A shared identifier or nearby bibliographic match is a suggestion only.
	type key struct{ doi, title, author, year string }
	keys := map[string]key{}
	for id, m := range editions {
		year := ""
		if len(m.Date) >= 4 {
			year = m.Date[:4]
		}
		var bib struct{ Author []struct{ Family string } }
		_ = json.Unmarshal(m.CSL, &bib)
		author := ""
		if len(bib.Author) > 0 {
			author = strings.ToLower(bib.Author[0].Family)
		}
		keys[id] = key{DOI(m.DOI), titleKey(m.Title, m.Language), author, year}
	}
	for i, a := range r.Hits {
		for _, b := range r.Hits[i+1:] {
			if a.Lane != b.Lane || families.root(a.Edition) == families.root(b.Edition) || active[pair(a.Edition, b.Edition)] != 0 {
				continue
			}
			x, y := keys[a.Edition], keys[b.Edition]
			reason := ""
			if x.doi != "" && x.doi == y.doi {
				reason = "shared DOI · check version and hashes"
			} else if x.title != "" && x.title == y.title && nearYears(x.year, y.year) {
				reason = "matching title and nearby years · check authors"
				if x.author != "" && x.author == y.author {
					reason = "matching title, lead author and nearby years"
				}
			}
			if reason == "" {
				continue
			}
			if len(out.Suggestions) < 50 {
				out.Suggestions = append(out.Suggestions, Suggestion{a.Edition, b.Edition, reason})
			} else {
				out.More++
			}
		}
	}
	out.CitationCounts = citationCounts(r, editions)
	out.Dates = timeline(r, editions, events)
	out.Attention = s.attention(r)
	return out, nil
}
func adverse(status string) bool {
	return one(status, "superseded", "retracted", "corrected", "reinstated", "concern", "changed", "deleted", "revoked")
}
func titleKey(title, lang string) string {
	return strings.Join(strings.FieldsFunc(normal(title, lang), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}
func nearYears(x, y string) bool {
	if len(x) != 4 || len(y) != 4 {
		return false
	}
	a, b := 0, 0
	for i := 0; i < 4; i++ {
		a = a*10 + int(x[i]-'0')
		b = b*10 + int(y[i]-'0')
	}
	return a-b >= -1 && a-b <= 1
}
