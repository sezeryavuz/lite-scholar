// SPDX-License-Identifier: Apache-2.0
package library

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Filters are executable restrictions. The protocol also holds the researcher's
// screening rules and uncertainties in their original wording.
type Filters struct {
	Focus     string   `json:"focus,omitempty"`
	Language  string   `json:"language,omitempty"`
	DateBasis string   `json:"date_basis,omitempty"`
	Undated   string   `json:"undated,omitempty"`
	Kinds     []string `json:"kinds,omitempty"`
	Source    string   `json:"source,omitempty"`
	Author    string   `json:"author,omitempty"`
	Subject   string   `json:"subject,omitempty"`
}

func (q Question) restrictions() Filters {
	if q.Filters == nil {
		return Filters{}
	}
	return *q.Filters
}

func (q Question) bibliographic() bool {
	return q.Mode == "ranked" && len(q.Variants) > 0 && one(q.Variants[0].Field, "author", "subject")
}

func (q Question) Ranking() string {
	switch {
	case q.Mode == "identifier":
		return "exact-edition-or-source-or-doi/1"
	case q.Mode == "literal":
		return "literal-utf8/1"
	case q.bibliographic():
		return "fts5/unicode61-diacritics0,author1-subject1,locale1,csl/1"
	default:
		return Recipe
	}
}

func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
}

// Plain words are alternatives. Double quotes delimit a token phrase.
// Quotes inside a phrase can be doubled. No raw FTS syntax is accepted.
func phrases(s string) ([]string, error) {
	out := []string{}
	var v strings.Builder
	quoted := false
	end := func() {
		if v.Len() > 0 {
			out = append(out, v.String())
			v.Reset()
		}
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '"' && quoted && i+1 < len(runes) && runes[i+1] == '"':
			v.WriteRune('"')
			i++
		case r == '"':
			if quoted && strings.TrimSpace(v.String()) == "" {
				return nil, Invalid
			}
			end()
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			end()
		default:
			v.WriteRune(r)
		}
	}
	if quoted {
		return nil, Invalid
	}
	end()
	return out, nil
}

var languageCode = regexp.MustCompile("^[a-z]{2,3}$")

func (q Question) validateFilters() error {
	f := q.restrictions()
	if !one(f.Focus, "", "both", "research", "developments") || f.Language != "" && f.Language != "en-tr" && !languageCode.MatchString(f.Language) || !one(f.DateBasis, "", "source", "publication", "event", "first_seen") || !one(f.Undated, "", "review", "exclude", "only") || len(f.Kinds) > 24 || len(f.Source) > 80 || len(f.Author) > 256 || len(f.Subject) > 256 || strings.ContainsRune(f.Source+f.Author+f.Subject, 0) {
		return Invalid
	}
	for _, kind := range f.Kinds {
		if len(kind) > 64 || strings.TrimSpace(kind) == "" {
			return Invalid
		}
	}
	for _, v := range []string{f.Author, f.Subject} {
		if v != "" && len(words(v)) == 0 {
			return Invalid
		}
	}
	return nil
}

func (m Edition) Bibliography() ([]string, []string) {
	var c struct {
		Author  []struct{ Given, Family, Literal string } `json:"author"`
		Keyword json.RawMessage                           `json:"keyword"`
		Subject json.RawMessage                           `json:"subject"`
	}
	if len(m.CSL) == 0 || json.Unmarshal(m.CSL, &c) != nil {
		return nil, nil
	}
	var authors, subjects []string
	for _, a := range c.Author {
		name := a.Literal
		if name == "" {
			name = a.Given + " " + a.Family
		}
		if strings.TrimSpace(name) != "" {
			authors = append(authors, strings.TrimSpace(name))
		}
	}
	for _, raw := range []json.RawMessage{c.Keyword, c.Subject} {
		var list []string
		var text string
		if json.Unmarshal(raw, &text) == nil {
			list = strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == ',' || r == '\n' })
		} else if json.Unmarshal(raw, &list) != nil {
			continue
		}
		for _, value := range list {
			if strings.TrimSpace(value) != "" {
				subjects = append(subjects, strings.TrimSpace(value))
			}
		}
	}
	return authors, subjects
}

func metadataMatch(values []string, want, lang string) bool {
	if want == "" {
		return true
	}
	needle := strings.Join(words(normal(want, lang)), " ")
	for _, s := range values {
		if strings.Contains(" "+strings.Join(words(normal(s, lang)), " ")+" ", " "+needle+" ") {
			return true
		}
	}
	return false
}

// Convert instants to a fixed-width UTC key for comparisons only. An
// incomplete source date remains incomplete, including in exported results.
func dateKey(s string) string {
	if len(s) > 10 {
		if t, e := time.Parse(time.RFC3339, s); e == nil {
			return t.UTC().Format("2006-01-02T15:04:05.000000000Z")
		}
	}
	return s
}
func compareDates(a, b string) int {
	x, y := dateKey(a), dateKey(b)
	n := min(len(x), len(y))
	return strings.Compare(x[:n], y[:n])
}

// Include tests the exact same filters for local and remote candidates.
func (q Question) Include(m Edition) bool { ok, _, _ := q.accepts(m); return ok }
func (m Edition) Training() bool {
	return m.Rights.Evidence == "synthetic fixture" || m.Source == "fixture" || strings.HasPrefix(m.Source, "practice_")
}

func (q Question) accepts(m Edition) (bool, string, string) {
	f := q.restrictions()
	research := one(m.Lane(), "research", "data")
	if f.Focus == "research" && !research || f.Focus == "developments" && research || len(f.Kinds) > 0 && !slices.Contains(f.Kinds, m.Kind) || f.Source != "" && f.Source != m.Source {
		return false, "", ""
	}
	lang, _, _ := strings.Cut(strings.ToLower(m.Language), "-")
	if lang == "" {
		lang = "und"
	}
	if f.Language != "" && f.Language != lang && !(f.Language == "en-tr" && one(lang, "en", "tr")) {
		return false, "", ""
	}
	if f.Author != "" || f.Subject != "" {
		a, k := m.Bibliography()
		if !metadataMatch(a, f.Author, m.Language) || !metadataMatch(k, f.Subject, m.Language) {
			return false, "", ""
		}
	}
	date := m.Date
	last := ""
	switch f.DateBasis {
	case "publication":
		if !research && m.Lane() != "news" || one(m.Basis, "event", "creation", "activity", "first_seen", "first seen", "observed", "observation", "first submission", "upload") {
			date = ""
		}
	case "event":
		if m.Announcement != nil {
			date, last = m.Announcement.Start, m.Announcement.End
		} else if !one(m.Basis, "event", "creation", "activity") && (m.Lane() != "discussion" || m.Basis != "") {
			date = ""
		}
	case "first_seen":
		date = m.Retrieved
	}
	if date == "" {
		return f.Undated != "exclude", "", "no date on the selected clock"
	}
	if f.Undated == "only" {
		return false, "", ""
	}
	// Bounds include the whole last day. Compare only the precision shared
	// by both operands. A coarse date that overlaps a boundary needs review.
	if q.From == "" && q.To == "" {
		return true, date, ""
	}
	review := ""
	for _, b := range []struct {
		s     string
		lower bool
	}{{q.From, true}, {q.To, false}} {
		if b.s == "" {
			continue
		}
		// A conference that began earlier can still be in progress.
		boundary := date
		if b.lower && last != "" {
			boundary = last
		}
		cmp := compareDates(boundary, b.s)
		if b.lower && cmp < 0 || !b.lower && cmp > 0 {
			return false, "", ""
		}
		if cmp == 0 && len(boundary) <= 10 && len(boundary) < len(b.s) {
			review = "date overlaps the boundary at lower precision"
		}
	}
	return true, date, review
}

// Build a small private in-memory index only for explicit author or subject
// searches. Do not modify the installation schema or save a second copy of
// the metadata. Project filters and rights precede admission to this index.
func (s *Store) bibliographySearch(q Question, expr string, limit int) ([]Hit, error) {
	idx, e := sql.Open("sqlite3", ":memory:")
	if e != nil {
		return nil, e
	}
	defer idx.Close()
	idx.SetMaxOpenConns(1)
	if _, e = idx.Exec("pragma temp_store=memory;create virtual table names using fts5(author,subject,edition unindexed,tokenize='unicode61 remove_diacritics 0')"); e != nil {
		return nil, e
	}
	tx, e := idx.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	rows, e := s.DB.Query("select rowid,meta from edition where id not in (select id from revoked) order by rowid")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	// Keep quoted terms from bridging two author names or subjects. The
	// separator is one private token absent from the compiled expression.
	border := "lsfieldboundary"
	for strings.Contains(expr, border) {
		border += "x"
	}
	border = " " + border + " "
	size := 0
	for rows.Next() {
		var key int64
		var raw []byte
		var m Edition
		if rows.Scan(&key, &raw) != nil || json.Unmarshal(raw, &m) != nil {
			return nil, Damaged
		}
		if !m.Rights.Index || !m.Rights.Allows(s.Now()) || len(m.CSL) == 0 {
			continue
		}
		if ok, _, _ := q.accepts(m); !ok {
			continue
		}
		authors, subjects := m.Bibliography()
		if len(authors)+len(subjects) == 0 {
			continue
		}
		a, b := normal(strings.Join(authors, border), m.Language), normal(strings.Join(subjects, border), m.Language)
		size += len(a) + len(b) + len(m.ID) + 32
		if size > 16*MiB {
			return nil, Capacity
		}
		if _, e = tx.Exec("insert into names(rowid,author,subject,edition)values(?,?,?,?)", key, a, b, m.ID); e != nil {
			return nil, e
		}
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	matches, e := idx.Query("select rowid,bm25(names) as score from names where names match ? order by score,edition limit ?", expr, limit)
	if e != nil {
		return nil, e
	}
	defer matches.Close()
	var hits []Hit
	for matches.Next() {
		var key int64
		var score float64
		var raw []byte
		var m Edition
		if matches.Scan(&key, &score) != nil {
			return nil, Damaged
		}
		if s.DB.QueryRow("select meta from edition where rowid=? and id not in (select id from revoked)", key).Scan(&raw) != nil || json.Unmarshal(raw, &m) != nil {
			return nil, Damaged
		}
		if !m.Rights.Index || !m.Rights.Allows(s.Now()) {
			continue
		}
		ok, date, reason := q.accepts(m)
		if !ok {
			continue
		}
		h := q.searchHit(m, "CSL metadata BM25 · "+expr, score, date, reason, s.Now())
		hits = append(hits, h)
	}
	if e = matches.Err(); e != nil {
		return nil, e
	}
	return hits, nil
}
