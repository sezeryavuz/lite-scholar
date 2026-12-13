// SPDX-License-Identifier: Apache-2.0
package library

import (
	"cmp"
	"database/sql"
	"slices"
	"strconv"
	"strings"
)

const CandidateRecipe = "fts5/unicode61-diacritics0,title5-abstract2-body1,locale1,candidates1,rrf60-best/2"

// A field match belongs to a particular edition. Its family can receive a
// vote even when this edition does not contain the query terms.
type LocalMatch struct {
	Rank   int      `json:"family_rank"`
	Score  string   `json:"score,omitempty"`
	Fields []string `json:"fields,omitempty"`
	Absent []string `json:"absent,omitempty"`
}

// CandidateMatches computes document frequency and mean field length only
// over the permitted, distinct editions in this search. Filtering the first
// K results of a library-wide query would make unrelated imports change both.
func (s *Store) CandidateMatches(q Question, ids []string) (map[string]*LocalMatch, error) {
	if len(ids) > 600 || q.bibliographic() || q.Mode == "literal" || q.Mode == "identifier" {
		return nil, Invalid
	}
	expr, e := q.Expression()
	if e != nil {
		return nil, e
	}
	if e = s.Expire(); e != nil {
		return nil, e
	}
	out := map[string]*LocalMatch{}
	if len(ids) == 0 {
		return out, nil
	}
	idx, e := sql.Open("sqlite3", ":memory:")
	if e != nil {
		return nil, e
	}
	defer idx.Close()
	idx.SetMaxOpenConns(1)
	if _, e = idx.Exec(`pragma temp_store=memory;
 create virtual table candidate using fts5(title,abstract,body,edition unindexed,lane unindexed,family unindexed,
 tokenize='unicode61 remove_diacritics 0')`); e != nil {
		return nil, e
	}
	tx, e := idx.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	ids = slices.Clone(ids)
	slices.Sort(ids)
	size := 0
	for _, id := range slices.Compact(ids) {
		m, err := s.Edition(id)
		if err != nil {
			return nil, err
		}
		if !m.Rights.Index {
			continue
		}
		if ok, _, _ := q.accepts(m); !ok {
			continue
		}
		var title, abstract, body string
		if s.DB.QueryRow(`select p.title,p.abstract,p.body from papers p
  join edition e on p.rowid=e.rowid where e.id=? and e.id not in (select id from revoked)`, id).Scan(&title, &abstract, &body) != nil {
			return nil, Damaged
		}
		size += len(title) + len(abstract) + len(body) + len(id) + len(m.Work) + 64
		if size > 32*MiB {
			return nil, Capacity
		}
		if _, e = tx.Exec("insert into candidate values(?,?,?,?,?,?)", title, abstract, body, id, m.Lane(), m.Work); e != nil {
			return nil, e
		}
		match := &LocalMatch{}
		for i, v := range []string{title, abstract, body} {
			if v == "" {
				match.Absent = append(match.Absent, textFields[i])
			}
		}
		out[id] = match
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	// Use the change in byte length to detect a match, so a marker that was
	// already part of an untrusted document cannot fake a field match.
	rows, e := idx.Query(`select edition,lane,family,bm25(candidate,5,2,1) as value,
 length(cast(highlight(candidate,0,'[',']') as blob))>length(cast(title as blob)),
 length(cast(highlight(candidate,1,'[',']') as blob))>length(cast(abstract as blob)),
 length(cast(highlight(candidate,2,'[',']') as blob))>length(cast(body as blob))
 from candidate where candidate match ? order by value,lane,family,edition`, expr)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	next := map[string]int{}
	ranks := map[[2]string]int{}
	for rows.Next() {
		var id, lane, family string
		var score float64
		var found [3]bool
		if e = rows.Scan(&id, &lane, &family, &score, &found[0], &found[1], &found[2]); e != nil {
			return nil, e
		}
		key := [2]string{lane, family}
		if ranks[key] == 0 {
			next[lane]++
			ranks[key] = next[lane]
		}
		item := out[id]
		item.Rank = ranks[key]
		item.Score = strconv.FormatFloat(-score, 'f', 12, 64)
		for i, v := range found {
			if v {
				item.Fields = append(item.Fields, textFields[i])
			}
		}
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return out, nil
}

var textFields = [3]string{"title", "abstract", "body"}

// RankedHit retains the independent source and the original 1-based rank.
// An identifier lookup or unranked attachment gets no rank of its own.
type RankedHit struct {
	Hit   Hit
	Route string
	Rank  int
}

func FuseRanked(rows []RankedHit) []Hit {
	byEdition := map[string]Hit{}
	votes := map[[2]string]map[string]int{}
	routes := map[string]bool{}
	for _, row := range rows {
		h := row.Hit
		if _, ok := byEdition[h.Edition]; !ok {
			byEdition[h.Edition] = h
		}
		if row.Rank <= 0 || row.Route == "" {
			continue
		}
		k := [2]string{h.Lane, h.Family}
		if votes[k] == nil {
			votes[k] = map[string]int{}
		}
		if prev := votes[k][row.Route]; prev == 0 || row.Rank < prev {
			votes[k][row.Route] = row.Rank
		}
		routes[row.Route] = true
	}
	order := make([]string, 0, len(routes))
	for route := range routes {
		order = append(order, route)
	}
	slices.Sort(order)
	out := make([]Hit, 0, len(byEdition))
	for _, h := range byEdition {
		h.Votes = votes[[2]string{h.Lane, h.Family}]
		sum := 0.0
		for _, route := range order {
			if r := h.Votes[route]; r > 0 {
				sum += 1 / (60 + float64(r))
			}
		}
		h.Score = strconv.FormatFloat(sum, 'f', 12, 64)
		h.Why = "RRF 60 · " + h.Why
		out = append(out, h)
	}
	slices.SortFunc(out, compareFused)
	return out
}

func compareFused(a, b Hit) int {
	if a.Lane != b.Lane {
		return strings.Compare(a.Lane, b.Lane)
	}
	if len(a.Score) != len(b.Score) {
		return cmp.Compare(len(b.Score), len(a.Score))
	}
	if a.Score != b.Score {
		return strings.Compare(b.Score, a.Score)
	}
	if a.Family != b.Family {
		return strings.Compare(a.Family, b.Family)
	}
	return strings.Compare(a.Edition, b.Edition)
}
