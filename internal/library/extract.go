// SPDX-License-Identifier: Apache-2.0
package library

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Only explicit front matter or a PDF information field proposes an
// identity. A DOI mentioned in references is not the paper's DOI.
type Description struct {
	Title    string `json:"title,omitempty"`
	Authors  string `json:"authors,omitempty"`
	Date     string `json:"date,omitempty"`
	Version  string `json:"version,omitempty"`
	Language string `json:"language,omitempty"`
	DOI      string `json:"doi,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Journal  string `json:"journal,omitempty"`
}

var inlineDOI = regexp.MustCompile("(?i)^(?:doi: *|https://doi.org/)?10[.][0-9]{4,9}/[^[:space:]]+$")

func (m *Edition) Describe(text []byte, embedded map[string]string, user Description) error {
	extra := map[string]any{}
	if len(m.CSL) > 0 && Decode(m.CSL, &extra) != nil {
		return Invalid
	}
	if m.Origins == nil {
		m.Origins = map[string]string{}
	}
	seen := map[string]string{}
	conflict := func(field string) {
		if !slices.Contains(m.Conflicts, field) {
			m.Conflicts = append(m.Conflicts, field)
		}
	}
	put := func(field, value, origin string) {
		value = strings.TrimSpace(value)
		if len(value) == 0 || len(value) > 2048 || !ValidText([]byte(value)) {
			return
		}
		if field == "doi" {
			value = DOI(value)
			if value == "" {
				return
			}
		}
		if field == "date" && !Date(value) {
			return
		}
		if prev := seen[field]; prev != "" {
			if !strings.EqualFold(prev, value) {
				conflict(field)
			}
			if origin != "manual" {
				return
			}
		}
		switch field {
		case "title":
			m.Title = value
		case "date":
			m.Date = value
			m.Basis = "publication"
		case "doi":
			m.DOI = value
		case "language":
			m.Language = value
			extra["language"] = value
		case "version":
			m.Version = value
		case "type":
			m.Kind = value
		case "abstract":
			m.Abstract = value
		case "authors":
			var authors []map[string]string
			for _, v := range strings.Split(value, ";") {
				if name := strings.TrimSpace(v); name != "" {
					authors = append(authors, map[string]string{"literal": name})
				}
			}
			if len(authors) == 0 {
				return
			}
			extra["author"] = authors
		case "journal", "conference":
			extra["container-title"] = value
		case "publisher", "volume", "issue", "page", "keyword", "license", "related":
			extra[field] = value
		default:
			return
		}
		seen[field] = value
		m.Origins[field] = origin
	}
	for _, k := range []string{"title", "authors", "keyword"} {
		put(k, strings.Join(strings.Fields(embedded[k]), " "), "PDF information")
	}
	var first string
	if m.Rights.Index {
		start := string(text[:min(len(text), 16384)])
		start, _, _ = strings.Cut(start, "\f")
		for i, line := range strings.SplitN(start, "\n", 42) {
			if i == 40 {
				break
			}
			line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
			if line == "" {
				continue
			}
			if strings.EqualFold(line, "references") || strings.EqualFold(line, "bibliography") {
				break
			}
			if inlineDOI.MatchString(line) {
				put("doi", line, "identifier line")
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if ok {
				k = strings.ToLower(strings.TrimSpace(k))
				if alt := map[string]string{"author": "authors", "keywords": "keyword", "pages": "page", "published": "date", "publication date": "date", "licence": "license", "related identifiers": "related"}[k]; alt != "" {
					k = alt
				}
				put(k, v, "document label")
				if seen[k] != "" {
					continue
				}
			}
			if first == "" && i < 4 && utf8.RuneCountInString(line) <= 200 {
				first = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			}
		}
	}
	if m.Title == "" {
		put("title", first, "first line candidate")
	}
	if m.Title == "" {
		m.Title = "Untitled document"
		m.Origins["title"] = "placeholder"
	}
	if m.Kind == "" {
		m.Kind = "document"
	}
	if user.Date != "" && !Date(user.Date) || user.DOI != "" && DOI(user.DOI) == "" {
		return Invalid
	}
	for k, v := range map[string]string{"title": user.Title, "authors": user.Authors, "date": user.Date, "doi": user.DOI, "version": user.Version, "language": user.Language, "type": user.Kind, "journal": user.Journal} {
		if v != "" {
			if len(v) > 2048 || strings.TrimSpace(v) == "" || !ValidText([]byte(v)) {
				return Invalid
			}
			if m.Origins[k] != "" && seen[k] == "" {
				conflict(k)
			}
			put(k, v, "manual")
		}
	}
	if slices.Contains(m.Conflicts, "doi") && user.DOI == "" && m.Origins["doi"] != "manual" {
		m.DOI = ""
		delete(m.Origins, "doi")
	}
	slices.Sort(m.Conflicts)
	if len(extra) > 0 {
		m.CSL = JSON(extra)
	}
	return nil
}

// Copy out only known factual fields. Raw CSL, custom keys and embedded
// prose are not part of the records-only projection.
func (m Edition) Details() map[string]string {
	var props map[string]json.RawMessage
	result := map[string]string{}
	if json.Unmarshal(m.CSL, &props) == nil {
		for _, k := range []string{"container-title", "publisher", "volume", "issue", "page", "license", "related"} {
			var v string
			if json.Unmarshal(props[k], &v) == nil && v != "" && len(v) <= 2048 {
				result[k] = v
			}
		}
	}
	return result
}

// A correction creates a distinct local edition. Never mutate a stored
// citation, claim, provider record, original byte stream or permission.
func (s *Store) ReDescribe(id string, d Description, actor string) (Edition, error) {
	m, e := s.Edition(id)
	if e != nil {
		return m, e
	}
	if m.Source != "local" || m.AttachedTo != "" || m.Training() || m.Announcement != nil || !m.Rights.Index || d == (Description{}) || actor == "" {
		return m, Denied
	}
	var in Input
	if m.Hash != "" {
		if in.Text, e = s.Read(id, false); e != nil {
			return m, e
		}
	}
	if m.Original != "" {
		if in.Original, e = s.Read(id, true); e != nil {
			return m, e
		}
	}
	if e = m.Describe(nil, nil, d); e != nil {
		return m, e
	}
	m.Supersedes = id
	m.Original = ""
	m.Hash = ""
	m.ID = ""
	m.Retrieved = ""
	m.Rights.Reviewer = actor
	m.Rights.Reviewed = s.Time()
	in.Meta = m
	out, e := s.Import([]Input{in})
	if e != nil {
		return Edition{}, e
	}
	return out[0], nil
}
