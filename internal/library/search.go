package library

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const Recipe = "fts5/unicode61-diacritics0,title5-abstract2-body1,locale1,rrf60/1"

type Variant struct {
	Language string     `json:"language,omitempty"`
	Query    string     `json:"query,omitempty"`
	Concepts [][]string `json:"concepts,omitempty"`
	Exclude  []string   `json:"exclude,omitempty"`
	Field    string     `json:"field,omitempty"`
}
type Question struct {
	ID       string            `json:"id,omitempty"`
	Revision int               `json:"revision,omitempty"`
	Previous string            `json:"previous,omitempty"`
	Created  string            `json:"created,omitempty"`
	Original string            `json:"original,omitempty"`
	Turkish  string            `json:"turkish,omitempty"`
	Query    string            `json:"query,omitempty"`
	Language string            `json:"language,omitempty"`
	Mode     string            `json:"mode,omitempty"`
	Protocol map[string]string `json:"protocol,omitempty"`
	Variants []Variant         `json:"variants,omitempty"`
	Sources  []string          `json:"sources,omitempty"`
	From     string            `json:"from,omitempty"`
	To       string            `json:"to,omitempty"`
}
type Hit struct {
	Edition  string         `json:"edition,omitempty"`
	Family   string         `json:"family,omitempty"`
	Lane     string         `json:"lane,omitempty"`
	Title    string         `json:"title,omitempty"`
	Date     string         `json:"date,omitempty"`
	Language string         `json:"language,omitempty"`
	Score    string         `json:"score,omitempty"`
	Why      string         `json:"why,omitempty"`
	Status   string         `json:"status,omitempty"`
	Source   string         `json:"source,omitempty"`
	Native   string         `json:"native,omitempty"`
	Link     string         `json:"link,omitempty"`
	Hash     string         `json:"sha256,omitempty"`
	Study    string         `json:"study,omitempty"`
	Votes    map[string]int `json:"votes,omitempty"`
}
type Coverage struct {
	Route       string   `json:"route,omitempty"`
	Clock       string   `json:"clock,omitempty"`
	Operation   string   `json:"operation,omitempty"`
	Connector   string   `json:"connector,omitempty"`
	Fingerprint string   `json:"request_fingerprint,omitempty"`
	Started     string   `json:"started,omitempty"`
	Finished    string   `json:"finished,omitempty"`
	Cache       string   `json:"cache,omitempty"`
	Page        int      `json:"page,omitempty"`
	HTTP        int      `json:"http,omitempty"`
	Receipts    []string `json:"receipts,omitempty"`
	Loss        string   `json:"translation_loss,omitempty"`
	Skipped     int      `json:"omitted,omitempty"`
	Validator   string   `json:"validator,omitempty"`
	NextExpiry  string   `json:"cursor_expires,omitempty"`

	Source     string   `json:"source,omitempty"`
	Status     string   `json:"status,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Attempts   int      `json:"attempts,omitempty"`
	Observed   int      `json:"observed,omitempty"`
	Total      *int     `json:"total,omitempty"`
	Bytes      int      `json:"bytes,omitempty"`
	Credits    int      `json:"credits,omitempty"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Next       string   `json:"next,omitempty"`
	Frontier   []string `json:"frontier,omitempty"`
	Request    string   `json:"request,omitempty"`
	Checkpoint string   `json:"checkpoint,omitempty"`
}
type ThreadNode struct {
	ID    string `json:"id"`
	Depth int    `json:"depth"`
}
type ThreadState struct {
	Mode    string          `json:"mode"`
	Root    string          `json:"root,omitempty"`
	Visited map[string]bool `json:"visited,omitempty"`
	Pending []ThreadNode    `json:"pending,omitempty"`
	Omitted int             `json:"omitted,omitempty"`
	From    string          `json:"from,omitempty"`
	To      string          `json:"to,omitempty"`
}
type Run struct {
	Graph        *Graph        `json:"graph,omitempty"`
	Windows      []Progress    `json:"windows,omitempty"`
	Tick         *Tick         `json:"schedule,omitempty"`
	Context      *ThreadState  `json:"context,omitempty"`
	ID           string        `json:"id,omitempty"`
	Base         string        `json:"base,omitempty"`
	Question     string        `json:"question,omitempty"`
	Created      string        `json:"created,omitempty"`
	Revision     int           `json:"revision,omitempty"`
	Mode         string        `json:"mode,omitempty"`
	Lineage      string        `json:"lineage,omitempty"`
	Recipe       string        `json:"recipe,omitempty"`
	Index        string        `json:"index_digest,omitempty"`
	Status       string        `json:"status,omitempty"`
	Complete     bool          `json:"coverage_complete"`
	Sources      []Coverage    `json:"sources,omitempty"`
	Hits         []Hit         `json:"hits"`
	Observations []Observation `json:"observations,omitempty"`
}
type Assertion struct {
	Raw        string `json:"raw"`
	Normal     string `json:"normalized,omitempty"`
	Path       string `json:"path"`
	Origin     string `json:"origin"`
	Transform  string `json:"transform"`
	Confidence string `json:"confidence"`
	Omission   string `json:"omission,omitempty"`
}
type Observation struct {
	Assertions map[string]Assertion `json:"assertions,omitempty"`
	Route      string               `json:"route,omitempty"`
	Rights     string               `json:"rights_profile,omitempty"`
	Basis      string               `json:"time_basis,omitempty"`
	Precision  string               `json:"date_precision,omitempty"`
	Kind       string               `json:"kind,omitempty"`

	ID       string            `json:"id,omitempty"`
	Edition  string            `json:"edition,omitempty"`
	Provider string            `json:"provider,omitempty"`
	Adapter  string            `json:"adapter,omitempty"`
	Native   string            `json:"native,omitempty"`
	Variant  string            `json:"variant,omitempty"`
	Rank     int               `json:"rank,omitempty"`
	Reason   string            `json:"rank_reason,omitempty"`
	Captured string            `json:"captured,omitempty"`
	Updated  string            `json:"updated,omitempty"`
	Digest   string            `json:"digest,omitempty"`
	Fields   map[string]string `json:"fields,omitempty"`
}

func (s *Store) Save(q Question) (Question, error) {
	if q.Original == "" || len(q.Original) > 4096 || len(q.Query) > 2048 || len(q.Variants) > 4 || q.From != "" && !Date(q.From) || q.To != "" && !Date(q.To) || q.From != "" && q.To != "" && q.From > q.To {
		return q, Invalid
	}
	if q.Query == "" {
		q.Query = q.Original
	}
	if q.Mode == "" {
		q.Mode = "ranked"
	}
	switch q.Mode {
	case "ranked", "literal", "identifier", "any":
	default:
		return q, Invalid
	}
	if _, e := q.Expression(); e != nil {
		return q, e
	}
	if q.Previous != "" {
		prev, e := s.Question(q.Previous)
		if e != nil {
			return q, e
		}
		q.Revision = prev.Revision + 1
	} else if q.ID == "" {
		q.Revision = 1
	}
	if q.ID == "" {
		q.ID = ID("q")
	}
	if q.Created == "" {
		q.Created = s.Time()
	}
	_, e := s.DB.Exec("insert into question values(?,?)", q.ID, JSON(q))
	return q, e
}
func (s *Store) Question(id string) (Question, error) {
	var q Question
	var b []byte
	if s.DB.QueryRow("select content from question where id=?", id).Scan(&b) != nil {
		return q, Missing
	}
	return q, json.Unmarshal(b, &q)
}
func (s *Store) Questions() ([]Question, error) {
	r, e := s.DB.Query("select content from question order by rowid desc limit 100")
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []Question{}
	for r.Next() {
		var q Question
		var b []byte
		if r.Scan(&b) != nil || json.Unmarshal(b, &q) != nil {
			return nil, Damaged
		}
		out = append(out, q)
	}
	return out, r.Err()
}
func (q Question) Expression() (string, error) {
	terms := 0
	phrase := func(str, lang string) string {
		terms += len(strings.Fields(str))
		return `"` + strings.ReplaceAll(normal(str, lang), `"`, `""`) + `"`
	}
	var lists []string
	variants := q.Variants
	if len(variants) == 0 || q.Mode != "ranked" {
		variants = []Variant{{Query: q.Query, Language: q.Language}}
	}
	for _, v := range variants {
		var groups []string
		if len(v.Concepts) > 0 {
			for _, group := range v.Concepts {
				var or []string
				for _, p := range group {
					if strings.TrimSpace(p) == "" {
						return "", Invalid
					}
					or = append(or, phrase(p, v.Language))
				}
				if len(or) == 0 {
					return "", Invalid
				}
				groups = append(groups, "("+strings.Join(or, " OR ")+")")
			}
		} else {
			var or []string
			for _, p := range strings.Fields(v.Query) {
				or = append(or, phrase(p, v.Language))
			}
			if len(or) == 0 {
				return "", Invalid
			}
			groups = []string{"(" + strings.Join(or, " OR ") + ")"}
		}
		expr := "(" + strings.Join(groups, " AND ") + ")"
		for _, x := range v.Exclude {
			expr += " NOT " + phrase(x, v.Language)
		}
		switch v.Field {
		case "":
		case "title", "abstract", "body":
			expr = v.Field + " : (" + expr + ")"
		default:
			return "", Invalid
		}
		lists = append(lists, "("+expr+")")
	}
	if terms == 0 || terms > 32 {
		return "", Invalid
	}
	return strings.Join(lists, " OR "), nil
}
func (s *Store) Search(q Question, limit int) ([]Hit, error) {
	if limit < 1 || limit > 10000 {
		return nil, Invalid
	}
	if e := s.Expire(); e != nil {
		return nil, e
	}
	expr, e := q.Expression()
	if e != nil {
		return nil, e
	}
	query := `select m.meta,bm25(papers,5,2,1) as score from papers join edition m on m.rowid=papers.rowid where papers match ? order by score,m.id`
	args := []any{expr}
	if q.Mode == "literal" {
		// FTS stores the edition's locale-normalized text. Use both possible
		// forms as a coarse filter and verify the unchanged bytes below.
		const candidate = "(instr(papers.body,?) or instr(papers.title,?) or instr(papers.abstract,?))"
		query = "select m.meta,0 from papers join edition m on m.rowid=papers.rowid where " + candidate
		a, b := normal(q.Query, "en"), normal(q.Query, "tr")
		args = []any{a, a, a}
		if a != b {
			query += " or " + candidate
			args = append(args, b, b, b)
		}
		query += " order by m.id"
	} else if q.Mode == "identifier" {
		query = `select m.meta,0 from papers join edition m on m.rowid=papers.rowid order by m.id`
		args = nil
	}
	rows, e := s.DB.Query(query, args...)
	if e != nil {
		return nil, e
	}
	hits := []Hit{}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var m Edition
		var score float64
		if rows.Scan(&b, &score) != nil || json.Unmarshal(b, &m) != nil {
			return nil, Damaged
		}
		if !m.Rights.Allows(s.Now()) || !m.Rights.Index {
			continue
		}
		if m.Date != "" && (q.From != "" && m.Date < q.From[:min(len(m.Date), len(q.From))] || q.To != "" && m.Date[:min(len(m.Date), len(q.To))] > q.To) {
			continue
		}
		why := "BM25 · " + expr
		if q.Mode == "literal" {
			if !strings.Contains(m.Title, q.Query) && !strings.Contains(m.Abstract, q.Query) {
				if m.Hash == "" {
					continue
				}
				body, er := s.object(m.Hash)
				if er != nil {
					return nil, er
				}
				if !strings.Contains(string(body), q.Query) {
					continue
				}
			}
			why = "literal bytes"
		} else if q.Mode == "identifier" {
			if q.Query != m.ID && q.Query != m.Source+":"+m.Native && (DOI(q.Query) == "" || DOI(q.Query) != DOI(m.DOI)) {
				continue
			}
			why = "identifier"
		}
		hits = append(hits, HitFor(m, why, strconv.FormatFloat(-score, 'f', 12, 64), s.Now()))
		if len(hits) == limit {
			break
		}
	}
	return hits, rows.Err()
}
func HitFor(m Edition, why, score string, t time.Time) Hit {
	return Hit{Edition: m.ID, Family: m.Work, Lane: m.Lane(), Title: m.Title, Date: m.Date, Language: m.Language, Score: score, Why: why, Status: m.Warning(t), Source: m.Source, Native: m.Native, Link: m.Link, Hash: m.Hash, Study: m.Study}
}

// Fuse awards one vote per independent route and family. Preserve every edition.
func Fuse(lists map[string][]Hit) []Hit {
	byEdition := map[string]Hit{}
	votes := map[string]map[string]int{}
	routes := []string{}
	for k := range lists {
		routes = append(routes, k)
	}
	sort.Strings(routes)
	for _, route := range routes {
		ranks := map[string]int{}
		for _, h := range lists[route] {
			k := h.Lane + "/" + h.Family
			if votes[k] == nil {
				votes[k] = map[string]int{}
			}
			if votes[k][route] == 0 {
				ranks[h.Lane]++
				votes[k][route] = ranks[h.Lane]
			}
			if _, ok := byEdition[h.Edition]; !ok {
				byEdition[h.Edition] = h
			}
		}
	}
	out := []Hit{}
	for _, h := range byEdition {
		h.Votes = votes[h.Lane+"/"+h.Family]
		sum := 0.0
		for _, route := range routes {
			if r := h.Votes[route]; r > 0 {
				sum += 1 / float64(60+r)
			}
		}
		h.Score = fmt.Sprintf("%.12f", sum)
		h.Why = "RRF 60 · " + h.Why
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Lane != b.Lane {
			return a.Lane < b.Lane
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Family != b.Family {
			return a.Family < b.Family
		}
		return a.Edition < b.Edition
	})
	return out
}
func (s *Store) Local(id, base string) (Run, error) {
	q, e := s.Question(id)
	if e != nil {
		return Run{}, e
	}
	hits, e := s.Search(q, 601)
	if e != nil {
		return Run{}, e
	}
	c := Coverage{Source: "local", Status: "ok", Observed: len(hits)}
	if len(hits) > 600 {
		hits = hits[:600]
		c.Status = "truncated"
		c.Reason = "600 observation limit"
	} else if len(hits) == 0 {
		c.Status = "empty"
	}
	return s.Freeze(q, Run{Base: base, Mode: "local", Hits: hits, Sources: []Coverage{c}})
}
func (s *Store) Freeze(q Question, r Run) (Run, error) {
	if r.Base != "" {
		if _, e := s.Run(r.Base); e != nil {
			return r, e
		}
	}
	if r.ID == "" {
		r.ID = ID("run")
	}
	if r.Created == "" {
		r.Created = s.Time()
	}
	r.Question = q.ID
	r.Revision = q.Revision
	r.Lineage = Digest(q)
	if e := s.intervals(&r); e != nil {
		return r, e
	}
	r.Recipe = Recipe
	r.Index = Digest(r.Hits)
	r.Status = "ok"
	r.Complete = true
	success := false
	for _, c := range r.Sources {
		if c.Status != "ok" && c.Status != "empty" {
			r.Complete = false
			r.Status = "partial"
		} else {
			success = true
		}
	}
	if !success && len(r.Hits) == 0 {
		r.Status = "failed"
		r.Complete = false
	}
	return r, s.commitRun(r)
}
func (s *Store) Run(id string) (Run, error) {
	var r Run
	var b []byte
	if s.DB.QueryRow("select content from run where id=?", id).Scan(&b) != nil {
		return r, Missing
	}
	if json.Unmarshal(b, &r) != nil {
		return r, Damaged
	}
	hidden := map[string]bool{}
	hits := []Hit{}
	for _, h := range r.Hits {
		if _, e := s.Edition(h.Edition); e != nil {
			hidden[h.Edition] = true
			continue
		}
		hits = append(hits, h)
	}
	if len(hidden) > 0 {
		r.Hits = hits
		r.Windows = nil
		r.Graph = nil
		r.Context = nil
		r.Complete = false
		r.Status = "partial"
		r.Sources = append(r.Sources, Coverage{Source: "rights", Status: "denied", Reason: "replay omissions", Observed: len(hidden)})
		var obs []Observation
		for _, o := range r.Observations {
			if !hidden[o.Edition] {
				obs = append(obs, o)
			}
		}
		r.Observations = obs
	}
	return r, nil
}
func (s *Store) Runs(q string) ([]string, error) {
	rows, e := s.DB.Query("select id from run where q=? order by rowid desc limit 100", q)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil {
			return nil, sql.ErrNoRows
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
