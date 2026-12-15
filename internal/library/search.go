package library

import (
	"database/sql"
	"encoding/json"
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
	Filters  *Filters          `json:"filters,omitempty"`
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
	// Populated only for a response page. Canonical runs bind the
	// corresponding edition and retain their original encoding.
	Kind         string         `json:"kind,omitempty"`
	Version      string         `json:"version,omitempty"`
	MatchedUntil string         `json:"matched_through,omitempty"`
	SelectedFile bool           `json:"selected_file,omitempty"`
	Local        *LocalMatch    `json:"local_score,omitempty"`
	DateReview   string         `json:"date_review,omitempty"`
	MatchedDate  string         `json:"matched_date,omitempty"`
	DateBasis    string         `json:"matched_by,omitempty"`
	Edition      string         `json:"edition,omitempty"`
	Family       string         `json:"family,omitempty"`
	Lane         string         `json:"lane,omitempty"`
	Title        string         `json:"title,omitempty"`
	Date         string         `json:"date,omitempty"`
	Language     string         `json:"language,omitempty"`
	Score        string         `json:"score,omitempty"`
	Why          string         `json:"why,omitempty"`
	Status       string         `json:"status,omitempty"`
	Source       string         `json:"source,omitempty"`
	Native       string         `json:"native,omitempty"`
	Link         string         `json:"link,omitempty"`
	Hash         string         `json:"sha256,omitempty"`
	Study        string         `json:"study,omitempty"`
	Votes        map[string]int `json:"votes,omitempty"`
}

// CatalogHeader is metadata about a repository record. A removed
// listing alone makes no statement about the paper or its findings.
type CatalogHeader struct {
	Identifier string `json:"identifier"`
	Datestamp  string `json:"datestamp"`
	Deleted    bool   `json:"deleted"`
}

// PMCCheck records bibliographic facts from a synthetic version or
// location check. It is evidence of an observation, never a grant.
type PMCCheck struct {
	PMCID      string `json:"pmcid"`
	PMID       string `json:"pmid,omitempty"`
	DOI        string `json:"doi,omitempty"`
	MID        string `json:"manuscript_id,omitempty"`
	Manuscript bool   `json:"manuscript"`
	Current    string `json:"current,omitempty"`
	License    string `json:"license,omitempty"`
	Retracted  bool   `json:"retracted,omitempty"`
	Historical bool   `json:"historical_ocr,omitempty"`
	Permit     string `json:"scope"`
	Expected   string `json:"expected_sha256,omitempty"`
}

type Coverage struct {
	PMC            *PMCCheck       `json:"pmc_check,omitempty"`
	CatalogRecords []CatalogHeader `json:"catalog_records,omitempty"`
	Feed           *FeedStamp      `json:"feed_stamp,omitempty"`
	FeedKeys       []string        `json:"feed_key_hashes,omitempty"`
	Selection      []string        `json:"selected_ids,omitempty"`
	Translated     string          `json:"provider_translation,omitempty"`
	Preserved      bool            `json:"preserved,omitempty"`
	Shared         bool            `json:"shared_receipt,omitempty"`
	Route          string          `json:"route,omitempty"`
	Clock          string          `json:"clock,omitempty"`
	Operation      string          `json:"operation,omitempty"`
	Connector      string          `json:"connector,omitempty"`
	Fingerprint    string          `json:"request_fingerprint,omitempty"`
	Started        string          `json:"started,omitempty"`
	Finished       string          `json:"finished,omitempty"`
	Cache          string          `json:"cache,omitempty"`
	Page           int             `json:"page,omitempty"`
	HTTP           int             `json:"http,omitempty"`
	Receipts       []string        `json:"receipts,omitempty"`
	Loss           string          `json:"translation_loss,omitempty"`
	Skipped        int             `json:"omitted,omitempty"`
	Validator      string          `json:"validator,omitempty"`
	NextExpiry     string          `json:"cursor_expires,omitempty"`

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
	Parent string `json:"expected_parent,omitempty"`
	Child  string `json:"expected_child,omitempty"`
	ID     string `json:"id"`
	Depth  int    `json:"depth"`
}
type ThreadState struct {
	Routes   []string          `json:"routes,omitempty"`
	Starts   int               `json:"starts,omitempty"`
	Filtered int               `json:"filtered,omitempty"`
	Parents  map[string]string `json:"parents,omitempty"`
	Excluded []string          `json:"excluded,omitempty"`
	Removed  []string          `json:"removed,omitempty"`
	Mode     string            `json:"mode"`
	Root     string            `json:"root,omitempty"`
	Visited  map[string]bool   `json:"visited,omitempty"`
	Pending  []ThreadNode      `json:"pending,omitempty"`
	Omitted  int               `json:"omitted,omitempty"`
	From     string            `json:"from,omitempty"`
	To       string            `json:"to,omitempty"`
}

// ManualWindow records the maximum approved depth for the large search
// fixture and whether a separate historical interval was included.
type ManualWindow struct {
	Depth    int    `json:"depth,omitempty"`
	Extended bool   `json:"extended,omitempty"`
	Older    bool   `json:"older,omitempty"`
	Action   string `json:"action,omitempty"`
}

type Run struct {
	DiscoveryPlan   json.RawMessage `json:"discovery_plan,omitempty"`
	DiscoveryDigest string          `json:"discovery_digest,omitempty"`
	Attachment      string          `json:"attachment,omitempty"`
	CopyFrom        string          `json:"copy_from,omitempty"`
	FixturePhase    string          `json:"fixture_phase,omitempty"`
	Manual          *ManualWindow   `json:"manual_window,omitempty"`
	Graph           *Graph          `json:"graph,omitempty"`
	Windows         []Progress      `json:"windows,omitempty"`
	Tick            *Tick           `json:"schedule,omitempty"`
	Context         *ThreadState    `json:"context,omitempty"`
	ID              string          `json:"id,omitempty"`
	Base            string          `json:"base,omitempty"`
	Question        string          `json:"question,omitempty"`
	Created         string          `json:"created,omitempty"`
	Revision        int             `json:"revision,omitempty"`
	Mode            string          `json:"mode,omitempty"`
	Lineage         string          `json:"lineage,omitempty"`
	Recipe          string          `json:"recipe,omitempty"`
	Index           string          `json:"index_digest,omitempty"`
	Status          string          `json:"status,omitempty"`
	Complete        bool            `json:"coverage_complete"`
	Sources         []Coverage      `json:"sources,omitempty"`
	Hits            []Hit           `json:"hits"`
	Observations    []Observation   `json:"observations,omitempty"`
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
	if strings.TrimSpace(q.Original) == "" || len(q.Original) > 4096 || len(q.Turkish) > 4096 || len(q.Protocol) > 32 || len(JSON(q.Protocol)) > 16*1024 || len(q.Query) > 2048 || len(q.Variants) > 4 || q.From != "" && !Date(q.From) || q.To != "" && !Date(q.To) || q.From != "" && q.To != "" && compareDates(q.From, q.To) > 0 {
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
	if q.validateFilters() != nil || len(q.Variants) > 4 || len(q.Query) > 4096 || strings.ContainsRune(q.Query, 0) {
		return "", Invalid
	}
	f := q.restrictions()
	terms := len(words(f.Author)) + len(words(f.Subject))
	if q.Mode == "literal" || q.Mode == "identifier" {
		n := len(strings.Fields(q.Query))
		if n == 0 || n+terms > 32 {
			return "", Invalid
		}
		return q.Query, nil
	}
	phrase := func(str, lang string) string {
		n := len(words(str))
		terms += n
		if n == 0 || len(str) > 2048 || strings.ContainsRune(str, 0) {
			terms = 33
		}
		return `"` + strings.ReplaceAll(normal(str, lang), `"`, `""`) + `"`
	}
	var lists []string
	variants := q.Variants
	if len(variants) == 0 || q.Mode != "ranked" {
		variants = []Variant{{Query: q.Query, Language: q.Language}}
	}
	for _, v := range variants {
		if len(v.Query) > 2048 || len(v.Concepts) > 32 || len(v.Exclude) > 32 || q.bibliographic() != one(v.Field, "author", "subject") {
			return "", Invalid
		}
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
			parts, e := phrases(v.Query)
			if e != nil {
				return "", e
			}
			for _, p := range parts {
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
		case "title", "abstract", "body", "author", "subject":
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
	if q.bibliographic() {
		return s.bibliographySearch(q, expr, limit)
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
		ok, date, review := q.accepts(m)
		if !ok {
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
		hits = append(hits, q.searchHit(m, why, score, date, review, s.Now()))
		if len(hits) == limit {
			break
		}
	}
	return hits, rows.Err()
}
func (q Question) searchHit(m Edition, why string, score float64, date, review string, at time.Time) Hit {
	h := HitFor(m, why, strconv.FormatFloat(-score, 'f', 12, 64), at)
	h.DateReview = review
	if f := q.restrictions(); f.DateBasis != "" && f.DateBasis != "source" {
		h.DateBasis = f.DateBasis
		h.MatchedDate = date
		if f.DateBasis == "event" && m.Announcement != nil {
			h.MatchedUntil = m.Announcement.End
		}
	}
	return h
}
func HitFor(m Edition, why, score string, t time.Time) Hit {
	return Hit{Edition: m.ID, Family: m.Work, Lane: m.Lane(), Title: m.Title, Date: m.Date, Language: m.Language, Score: score, Why: why, Status: m.Warning(t), Source: m.Source, Native: m.Native, Link: m.Link, Hash: m.Hash, Study: m.Study}
}

// Fuse awards one vote per independent route and family. Preserve every edition.
func Fuse(lists map[string][]Hit) []Hit {
	routes := make([]string, 0, len(lists))
	for route := range lists {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	var rows []RankedHit
	for _, route := range routes {
		next := map[string]int{}
		ranks := map[[2]string]int{}
		for _, h := range lists[route] {
			k := [2]string{h.Lane, h.Family}
			if ranks[k] == 0 {
				next[h.Lane]++
				ranks[k] = next[h.Lane]
			}
			rows = append(rows, RankedHit{Hit: h, Route: route, Rank: ranks[k]})
		}
	}
	return FuseRanked(rows)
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
	if r.Recipe == "" {
		r.Recipe = Recipe
	}
	if r.Mode == "local" {
		r.Recipe = q.Ranking()
	}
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
		r.OmitLinks()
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
