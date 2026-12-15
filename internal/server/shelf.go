// SPDX-License-Identifier: Apache-2.0
package server

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type Entry struct {
	Edition  string `json:"edition"`
	Title    string `json:"title"`
	Date     string `json:"date,omitempty"`
	Source   string `json:"source"`
	Lane     string `json:"lane"`
	Version  string `json:"version"`
	Kind     string `json:"kind"`
	DOI      string `json:"doi,omitempty"`
	Warning  string `json:"warning"`
	Relation string `json:"relation,omitempty"`
	Document bool   `json:"document"`
}
type Shelf struct {
	Items []Entry `json:"items"`
	Next  string  `json:"next_cursor,omitempty"`
}

func relation(a, b library.Edition) string {
	if a.ID == b.ID {
		return ""
	}
	if a.Original != "" && a.Original == b.Original || a.Original == "" && b.Original == "" && a.Hash != "" && a.Hash == b.Hash {
		return "same file bytes"
	}
	if a.Work == b.Work {
		return "same family"
	}
	if doi := library.DOI(a.DOI); doi != "" && doi == library.DOI(b.DOI) {
		return "matching DOI"
	}
	if a.Title != "Untitled document" && strings.EqualFold(strings.Join(strings.Fields(a.Title), " "), strings.Join(strings.Fields(b.Title), " ")) {
		return "similar title · verify identity"
	}
	return ""
}

// A keyset cursor avoids skipping records when a new edition arrives.
// Never include withdrawn, training or expired rows in a production list.
func (s *Server) shelf(p *Principal, id string, q url.Values) (Shelf, error) {
	out := Shelf{Items: []Entry{}}
	limit := 25
	if q.Has("limit") {
		limit, _ = strconv.Atoi(q.Get("limit"))
	}
	if limit < 1 || limit > 100 || len(q.Get("text")) > 256 {
		return out, library.Invalid
	}
	filter := library.Digest([]string{"shelf", p.Actor, id, q.Get("text"), q.Get("lane")})
	before := 2147483647
	if q.Has("cursor") {
		before = s.readCursor(filter, q.Get("cursor"), before)
		if before <= 0 {
			return out, library.Invalid
		}
	}
	var ref library.Edition
	var err error
	if id != "" {
		ref, err = s.Store.Edition(id)
		if err != nil {
			return out, err
		}
	}
	rows, err := s.Store.DB.Query("select rowid,meta from edition where rowid<? and id not in (select id from revoked) order by rowid desc", before)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	last := 0
	for rows.Next() {
		var pos int
		var b []byte
		var m library.Edition
		if rows.Scan(&pos, &b) != nil || json.Unmarshal(b, &m) != nil {
			return out, library.Damaged
		}
		if m.Training() || !m.Rights.Allows(s.Store.Now()) || q.Get("lane") != "" && q.Get("lane") != m.Lane() {
			continue
		}
		if v := q.Get("text"); v != "" && (!m.Rights.Index || !strings.Contains(strings.ToLower(m.Title+" "+m.DOI+" "+m.Source), strings.ToLower(v))) {
			continue
		}
		rel := ""
		if id != "" {
			rel = relation(ref, m)
			if rel == "" {
				continue
			}
		}
		if len(out.Items) == limit {
			out.Next = s.cursor(filter, last)
			break
		}
		out.Items = append(out.Items, Entry{m.ID, m.Title, m.Date, m.Source, m.Lane(), m.Version, m.Kind, m.DOI, m.Warning(s.Store.Now()), rel, m.Hash != "" || m.Original != ""})
		last = pos
	}
	return out, rows.Err()
}

// Collections are immutable selections, not another editable copy of
// documents. A revision has a new run and retains its predecessor.
type Collection struct {
	Name     string   `json:"name"`
	Editions []string `json:"editions"`
	Base     string   `json:"base,omitempty"`
}

func (s *Server) collect(b []byte) (int, M) {
	var in Collection
	if library.Decode(b, &in) != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 256 || len(in.Editions) < 1 || len(in.Editions) > 100 {
		return errResult(library.Invalid)
	}
	q := library.Question{Original: in.Name, Query: "collection", Protocol: map[string]string{"selection": "collection"}}
	if in.Base != "" {
		prior, err := s.Store.Run(in.Base)
		if err != nil || prior.Mode != "collection" {
			return errResult(library.Conflict)
		}
		q.Previous = prior.Question
	}
	r := library.Run{Mode: "collection", Base: in.Base, Recipe: "explicit selection/1", Sources: []library.Coverage{{Source: "library", Operation: "selection", Status: "ok", Observed: len(in.Editions)}}}
	seen := map[string]bool{}
	for _, id := range in.Editions {
		m, e := s.Store.Edition(id)
		if e != nil {
			return errResult(e)
		}
		if seen[id] || m.Training() {
			return errResult(library.Invalid)
		}
		seen[id] = true
		r.Hits = append(r.Hits, library.HitFor(m, "explicit selection", "", s.Store.Now()))
	}
	q, e := s.Store.Save(q)
	if e != nil {
		return errResult(e)
	}
	run, e := s.Store.Freeze(q, r)
	if e != nil {
		return errResult(e)
	}
	return 201, M{"question": q.ID, "run": run.ID}
}

func (s *Server) activity() (any, error) {
	rows, e := s.Store.DB.Query("select id,state,run from jobs order by rowid desc limit 50")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	jobs := []M{}
	for rows.Next() {
		var id, state, run string
		if rows.Scan(&id, &state, &run) != nil {
			return nil, library.Damaged
		}
		item := M{"job": id, "state": state, "run": run}
		if s.running != nil && s.running.id == id {
			item["pages_processed"] = s.running.pages
		}
		jobs = append(jobs, item)
	}
	return jobs, rows.Err()
}
