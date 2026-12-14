// SPDX-License-Identifier: Apache-2.0
package library

import (
	"strconv"
	"strings"
)

// SearchShape describes the structure of a saved search without retaining its
// text. A projection cannot refer to the original question, notes, identifier,
// dates, source filter, glossary or keyword values. It has no executable form.
type SearchShape struct {
	Mode                                string
	Focus                               string
	Turkish                             bool
	Identifier                          string
	Variants                            []VariantShape
	HasDate, PublicationDays, EventDays bool
	Local                               []string
}

type VariantShape struct {
	Number          int
	Language, Field string
	// Alternatives within a group, intersect groups. A true cell is a phrase.
	Groups  [][]bool
	Exclude int
	TooLong bool
}

// Abstract replaces terms by ordinal labels before comparing mappings. The
// label is relative to one variant. Omitted terms always stay in the library.
func (v VariantShape) Abstract(boolean bool) string {
	var groups []string
	n := 0
	for _, g := range v.Groups {
		var items []string
		for _, phrase := range g {
			n++
			text := "term" + strconv.Itoa(n)
			if phrase {
				text = "phrase" + strconv.Itoa(n)
				if boolean {
					text = `"` + text + `"`
				}
			}
			items = append(items, text)
		}
		if boolean {
			groups = append(groups, "("+strings.Join(items, " OR ")+")")
		} else {
			groups = append(groups, strings.Join(items, " "))
		}
	}
	if boolean {
		return strings.Join(groups, " AND ")
	}
	return strings.Join(groups, " ")
}

func (q Question) SearchShape() (SearchShape, error) {
	var s SearchShape
	if _, e := q.Expression(); e != nil {
		return s, e
	}
	switch q.Mode {
	case "ranked", "literal", "identifier", "any":
		s.Mode = q.Mode
	default:
		return s, Invalid
	}
	f := q.restrictions()
	s.Focus = f.Focus
	s.Turkish = f.Language == "tr" || f.Language == "en-tr" || q.Language == "tr" || q.Turkish != ""
	s.HasDate = q.From != "" || q.To != ""
	days := len(q.From) == 10 && len(q.To) == 10 && Date(q.From) && Date(q.To) && q.From <= q.To && f.Undated != "only"
	s.PublicationDays = days && f.DateBasis == "publication"
	s.EventDays = days && f.DateBasis == "event"
	for _, field := range []struct {
		on    bool
		label string
	}{
		{f.Author != "", "CSL author"}, {f.Subject != "", "CSL subject"},
		{f.Source != "", "source filter"}, {len(f.Kinds) > 0, "record types"},
		{f.Language != "", "record language"}, {f.Undated != "" || s.HasDate, "undated records"},
		{f.DateBasis == "first_seen", "library observation time"},
	} {
		if field.on {
			s.Local = append(s.Local, field.label)
		}
	}
	if q.Mode == "literal" {
		return s, nil
	}
	if q.Mode == "identifier" {
		// Only DOI identity has cross-catalogue meaning in this projection.
		// source:record syntax and local edition IDs must not be sent as titles.
		if d := DOI(q.Query); d != "" && len(d) <= 256 && !strings.Contains(d, "..") {
			s.Identifier = "DOI"
		}
		return s, nil
	}
	variants := q.Variants
	if len(variants) == 0 || q.Mode != "ranked" {
		variants = []Variant{{Language: q.Language, Query: q.Query}}
	}
	for i, v := range variants {
		x := VariantShape{Number: i + 1, Language: "und", Field: v.Field, Exclude: len(v.Exclude)}
		switch v.Language {
		case "tr":
			x.Language = "tr"
			s.Turkish = true
		case "en":
			x.Language = "en"
		}
		groups := v.Concepts
		if len(groups) == 0 {
			list, e := phrases(v.Query)
			if e != nil {
				return SearchShape{}, e
			}
			groups = [][]string{list}
		}
		var total, terms int
		for _, g := range groups {
			var group []bool
			for _, word := range g {
				total += len(word)
				terms += len(strings.Fields(word))
				group = append(group, len(words(word)) > 1)
				if strings.ContainsAny(word, "\r\n\x00") {
					x.TooLong = true
				}
			}
			x.Groups = append(x.Groups, group)
		}
		x.TooLong = x.TooLong || total+len(x.Abstract(true)) > 512 || terms > 32
		s.Variants = append(s.Variants, x)
	}
	return s, nil
}
