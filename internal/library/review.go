package library

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sezeryavuz/lite-scholar/internal/document"
)

type Locator struct {
	Reading   *document.Reading `json:"reading,omitempty"`
	Section   string            `json:"section,omitempty"`
	Paragraph int               `json:"paragraph,omitempty"`
	Page      int               `json:"page,omitempty"`
	Printed   string            `json:"printed,omitempty"`
	Bytes     [2]int            `json:"utf8_bytes,omitempty"`
	Box       []float64         `json:"box,omitempty"`
	Boxes     [][4]float64      `json:"boxes,omitempty"`
	Glyphs    []int             `json:"glyphs,omitempty"`
	Table     string            `json:"table,omitempty"`
	Caption   string            `json:"caption,omitempty"`
	Row       string            `json:"row,omitempty"`
	Column    string            `json:"column,omitempty"`
	Unit      string            `json:"unit,omitempty"`
	Note      string            `json:"note,omitempty"`
	Footnote  string            `json:"footnote,omitempty"`
}
type Event struct {
	Form      string   `json:"form,omitempty"`
	Original  string   `json:"original_sha256,omitempty"`
	Regions   []string `json:"related_regions,omitempty"`
	Occurred  string   `json:"occurred,omitempty"`
	Blind     bool     `json:"blind,omitempty"`
	Resolves  []string `json:"resolves,omitempty"`
	ID        string   `json:"id,omitempty"`
	Run       string   `json:"run,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	Edition   string   `json:"edition,omitempty"`
	At        string   `json:"at,omitempty"`
	Reviewer  string   `json:"reviewer,omitempty"`
	Prior     string   `json:"prior,omitempty"`
	Rule      string   `json:"rule,omitempty"`
	Stage     string   `json:"stage,omitempty"`
	Action    string   `json:"action,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Note      string   `json:"note,omitempty"`
	Hash      string   `json:"sha256,omitempty"`
	Locator   *Locator `json:"locator,omitempty"`
	Quote     string   `json:"quote,omitempty"`
	QuoteHash string   `json:"quote_sha256,omitempty"`
	Confirm   bool     `json:"confirmed,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	Stance    string   `json:"stance,omitempty"`
	Claim     string   `json:"claim,omitempty"`
	Evidence  []string `json:"evidence,omitempty"`
	Target    string   `json:"target,omitempty"`
	Reporter  string   `json:"reporter,omitempty"`
	Link      string   `json:"link,omitempty"`
}
type Passage struct {
	ID            string  `json:"edition,omitempty"`
	Hash          string  `json:"sha256,omitempty"`
	Quote         string  `json:"quote,omitempty"`
	QuoteHash     string  `json:"quote_sha256,omitempty"`
	Locator       Locator `json:"locator,omitempty"`
	ContextBefore string  `json:"before,omitempty"`
	ContextAfter  string  `json:"after,omitempty"`
	Warning       string  `json:"warning,omitempty"`
}

func bounds(b []byte, a, z int) bool {
	return a >= 0 && z > a && z <= len(b) && z-a <= 2048 && utf8.Valid(b[a:z])
}
func (s *Store) Passage(id, section string, a, z int) (Passage, error) {
	return s.passage(id, section, a, z, nil)
}
func (s *Store) passage(id, section string, a, z int, verify *Locator) (Passage, error) {
	var p Passage
	m, e := s.Edition(id)
	if e != nil {
		return p, e
	}
	b, e := s.Read(id, false)
	if e != nil {
		return p, e
	}
	start := 0
	if section != "" {
		if strings.ContainsAny(section, "\r\n\f") {
			return p, Invalid
		}
		found := false
		for pos := 0; pos < len(b); {
			n := bytes.IndexAny(b[pos:], "\n\f")
			if n < 0 {
				break
			}
			next := pos + n + 1
			if strings.TrimSpace(string(b[pos:pos+n])) == section && (a < 0 || next <= a) {
				start = next
				found = true
				if a < 0 {
					break
				}
			}
			pos = next
		}
		if !found {
			return p, Missing
		}
	}
	if a < 0 {
		a = start
		for a < len(b) && bytes.ContainsRune([]byte("\r\n \t\f"), rune(b[a])) {
			a++
		}
	}
	if a >= len(b) || a < start {
		return p, Invalid
	}
	if z <= 0 {
		z = len(b)
		if n := bytes.IndexAny(b[a:], "\r\n\f"); n >= 0 {
			z = a + n
		}
	}
	if !bounds(b, a, z) || bytes.IndexByte(b[a:z], '\f') >= 0 {
		return p, Invalid
	}
	page := bytes.Count(b[:a], []byte{'\f'}) + 1
	para := 1
	for _, l := range bytes.Split(b[start:a], []byte{'\n'}) {
		if len(bytes.TrimSpace(l)) > 0 {
			para++
		}
	}
	if a > start && b[a-1] != '\n' && len(bytes.TrimSpace(b[bytes.LastIndexByte(b[:a], '\n')+1:a])) > 0 {
		para--
	}
	ctx := (2048 - (z - a)) / 2
	lo := max(0, a-ctx)
	hi := min(len(b), z+ctx)
	for lo < a && !utf8.RuneStart(b[lo]) {
		lo++
	}
	for hi > z && hi < len(b) && !utf8.RuneStart(b[hi]) {
		hi--
	}
	if cut := bytes.LastIndexByte(b[lo:a], '\f'); cut >= 0 {
		lo += cut + 1
	}
	if cut := bytes.IndexByte(b[z:hi], '\f'); cut >= 0 {
		hi = z + cut
	}
	before := bytes.Split(b[lo:a], []byte{'\n'})
	after := bytes.Split(b[z:hi], []byte{'\n'})
	result := Passage{id, m.Hash, string(b[a:z]), Hash(b[a:z]), Locator{Section: section, Paragraph: para, Page: page, Bytes: [2]int{a, z}}, string(bytes.Join(before[max(0, len(before)-2):], []byte{'\n'})), string(bytes.Join(after[:min(2, len(after))], []byte{'\n'})), m.Warning(s.Now())}
	result.Locator.Reading = document.ReadingMap(b[a:z])
	if m.Media == "application/pdf" {
		if err := s.mapPDF(id, &result.Locator, verify); err != nil {
			return p, err
		}
	}
	return result, nil
}
func (s *Store) CheckQuote(v Event) error { return s.checkQuote(v, nil) }
func (s *Store) checkQuote(v Event, derived *Locator) error {
	if v.Locator == nil || v.Reviewer == "" || !v.Confirm || v.Quote == "" {
		return Invalid
	}
	l := *v.Locator
	p, e := s.passage(v.Edition, l.Section, l.Bytes[0], l.Bytes[1], &l)
	if e != nil {
		return e
	}
	if l.Reading != nil && !reflect.DeepEqual(l.Reading, p.Locator.Reading) {
		return Conflict
	}
	if v.Hash != p.Hash || p.Quote != v.Quote || v.QuoteHash != p.QuoteHash || l.Page != p.Locator.Page || l.Paragraph != p.Locator.Paragraph || l.Bytes != p.Locator.Bytes {
		return Conflict
	}
	m, e := s.Edition(v.Edition)
	if e != nil {
		return e
	}
	if m.Original != v.Original {
		return Conflict
	}
	if m.Media != "application/pdf" && (len(l.Box) > 0 || len(l.Boxes) > 0 || len(l.Glyphs) > 0 || l.Printed != "" || l.Table != "" || l.Caption != "" || l.Row != "" || l.Column != "" || l.Unit != "" || l.Note != "" || l.Footnote != "" || len(v.Regions) > 0) {
		return Conflict
	}
	if m.Original != "" {
		if _, e = s.Read(m.ID, true); e != nil {
			return e
		}
	}
	if m.Media == "application/pdf" && (len(l.Box) != 4 || l.Box[2] <= l.Box[0] || l.Box[3] <= l.Box[1] || l.Box[0] < 0 || l.Box[1] < 0 || l.Box[2] > 1 || l.Box[3] > 1) {
		return Invalid
	}
	if derived != nil {
		*derived = l
		derived.Reading = p.Locator.Reading
		derived.Boxes = p.Locator.Boxes
	}
	return nil
}
func (s *Store) Event(id string) (Event, error) {
	var v Event
	var b []byte
	if s.DB.QueryRow("select content from event where id=?", id).Scan(&b) != nil {
		return v, Missing
	}
	if json.Unmarshal(b, &v) != nil {
		return v, Damaged
	}
	if v.Edition != "" {
		if _, e := s.Edition(v.Edition); e != nil {
			return Event{}, e
		}
	}
	if v.Kind == "evidence" {
		if e := s.CheckQuote(v); e != nil {
			return Event{}, e
		}
	}
	return v, nil
}
func (s *Store) Record(v Event) (Event, error) {
	if v.Reviewer == "" {
		return v, Denied
	}
	if v.At == "" {
		v.At = s.Time()
	}
	if v.ID == "" {
		v.ID = ID("ev")
	}
	var m Edition
	var e error
	if v.Edition != "" {
		m, e = s.Edition(v.Edition)
		if e != nil {
			return v, e
		}
	} else if v.Kind != "claim" {
		return v, Invalid
	}
	if v.Run != "" {
		r, e := s.Run(v.Run)
		if e != nil {
			return v, e
		}
		if v.Kind == "decision" && v.Rule != string(JSON(r.Revision)) {
			return v, Conflict
		}
		ok := v.Edition == ""
		for _, h := range r.Hits {
			if h.Edition == v.Edition {
				ok = true
			}
		}
		if !ok {
			return v, Conflict
		}
	}
	if v.Prior != "" {
		old, e := s.Event(v.Prior)
		if e != nil || old.Kind != v.Kind || old.Edition != v.Edition || old.Run != v.Run || old.Reviewer != v.Reviewer || old.Blind != v.Blind || old.Stage != v.Stage || old.Rule != v.Rule {
			return v, Conflict
		}
	}
	if v.Kind != "evidence" && (v.Quote != "" || v.Locator != nil || v.Original != "" || len(v.Regions) > 0 || v.Hash != "" || v.QuoteHash != "" || v.Confirm || v.Scope != "") ||
		v.Kind != "claim" && (v.Form != "" || v.Claim != "" || v.Stance != "" || len(v.Evidence) > 0) ||
		v.Kind != "decision" && v.Kind != "adjudication" && (v.Blind || len(v.Resolves) > 0 || v.Stage != "" || v.Rule != "") ||
		v.Kind != "relation" && v.Target != "" || v.Kind != "notice" && (v.Reporter != "" || v.Link != "" || v.Occurred != "") ||
		(v.Kind == "claim" || v.Kind == "evidence") && v.Action != "" {
		return v, Invalid
	}
	switch v.Kind {
	case "evidence":
		if v.Original == "" {
			v.Original = m.Original
		}
		if len(v.Regions) > 8 || len(v.Regions) > 0 && (v.Locator == nil || v.Locator.Table == "") {
			return v, Invalid
		}
		for _, ref := range v.Regions {
			linked, err := s.Event(ref)
			if err != nil || linked.Kind != "evidence" || linked.Edition != v.Edition || linked.Locator.Page == v.Locator.Page || linked.Locator.Table != v.Locator.Table {
				return v, Conflict
			}
		}
		var loc Locator
		if e := s.checkQuote(v, &loc); e != nil {
			return v, e
		}
		v.Locator = &loc
	case "decision", "adjudication":
		if e := s.validateScreen(v); e != nil {
			return v, e
		}
		if strings.TrimSpace(v.Rule) == "" || !one(v.Stage, "title", "full text") {
			return v, Invalid
		}
		if !one(v.Action, "include", "exclude", "uncertain", "awaiting text") || v.Action == "exclude" && strings.TrimSpace(v.Reason) == "" || v.Reason == "other" && strings.TrimSpace(v.Note) == "" {
			return v, Invalid
		}
		if v.Action == "include" && one(m.Warning(s.Now()), "superseded", "retracted", "corrected", "reinstated", "concern", "changed", "deleted") {
			return v, Conflict
		}
	case "claim":
		if !one(v.Form, "", "paraphrase", "interpretation") || v.Form == "paraphrase" && len(v.Evidence) == 0 {
			return v, Invalid
		}
		if v.Claim == "" || v.Reason == "" || !one(v.Stance, "supports", "challenges", "mixed", "unresolved", "unsupported", "abstract only", "discussion") {
			return v, Invalid
		}
		if one(v.Stance, "supports", "challenges", "mixed") && (len(v.Evidence) == 0 || v.Edition == "" || m.Lane() != "research" && m.Lane() != "data") {
			return v, Invalid
		}
		seen := map[string]bool{}
		for _, ref := range v.Evidence {
			if seen[ref] {
				return v, Conflict
			}
			seen[ref] = true
			ev, er := s.Event(ref)
			if er != nil || ev.Kind != "evidence" || v.Run != "" && ev.Run != v.Run || v.Edition != "" && ev.Edition != v.Edition {
				return v, Conflict
			}
			ed, er := s.Edition(ev.Edition)
			if er != nil || one(ed.Warning(s.Now()), "retracted", "superseded", "corrected", "reinstated", "concern", "changed", "deleted") {
				return v, Conflict
			}
		}
	case "relation":
		if !one(v.Action, "preprint_of", "supersedes", "supplements", "same_study", "same_work", "independent_replication", "possible_same_work", "split", "prefer", "reports_on", "replies_to", "corrects", "retracts", "reinstates") || v.Reason == "" || v.Edition == v.Target {
			return v, Invalid
		}
		target, err := s.Edition(v.Target)
		if err != nil {
			return v, err
		}
		if one(v.Action, "same_study", "independent_replication") && (m.Lane() != "research" || target.Lane() != "research") {
			return v, Denied
		}
		if one(v.Action, "same_work", "preprint_of", "supersedes", "prefer") && m.Lane() != target.Lane() {
			return v, Invalid
		}
		if v.Action == "independent_replication" && (m.Study != "" && m.Study == target.Study || m.Work == target.Work || adverse(m.Status) || adverse(target.Status)) {
			return v, Conflict
		}
		if v.Run != "" {
			snap, e := s.Run(v.Run)
			if e != nil {
				return v, e
			}
			found := false
			for _, h := range snap.Hits {
				if h.Edition == v.Target {
					found = true
					break
				}
			}
			if !found {
				return v, Conflict
			}
		}
	case "notice":
		if !noticeAllowed(m, v.Action) || v.Occurred != "" && (!Date(v.Occurred) || v.Occurred > v.At) {
			return v, Conflict
		}
		if !one(v.Action, "concern", "corrected", "retracted", "reinstated", "superseded", "changed", "deleted", "no notice found") || strings.TrimSpace(v.Reporter) == "" || v.Link != "" && !SafeLink(v.Link) {
			return v, Invalid
		}
		if _, e = time.Parse(time.RFC3339, v.At); e != nil {
			return v, Invalid
		}
	default:
		return v, Invalid
	}
	tx, e := s.DB.Begin()
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	// A revision has at most one successor. A corrected quotation never
	// replaces the original target of an earlier interpretation.
	for _, ref := range append([]string{v.Prior}, v.Evidence...) {
		if ref == "" {
			continue
		}
		var replaced bool
		if e = tx.QueryRow("select exists(select 1 from event where json_extract(cast(content as text),'$.prior')=?)", ref).Scan(&replaced); e != nil {
			return v, e
		}
		if replaced {
			return v, Conflict
		}
	}
	if v.Kind == "decision" && !v.Blind && v.Run != "" {
		var current string
		e = tx.QueryRow(`select coalesce((select id from event where kind='decision' and edition=?
 and json_extract(cast(content as text),'$.run')=?
 and json_extract(cast(content as text),'$.reviewer')=?
 and json_extract(cast(content as text),'$.stage')=?
 and coalesce(json_extract(cast(content as text),'$.blind'),0)=0 order by seq desc limit 1),'')`, v.Edition, v.Run, v.Reviewer, v.Stage).Scan(&current)
		if e != nil {
			return v, e
		}
		if current != v.Prior {
			return v, Conflict
		}
	}
	if _, e = tx.Exec("insert into event(id,kind,edition,content) values(?,?,?,?)", v.ID, v.Kind, v.Edition, JSON(v)); e != nil {
		return v, Conflict
	}
	if v.Kind == "notice" {
		m.Status = v.Action
		m.Checked = v.At
		if _, e = tx.Exec("update edition set meta=? where id=?", JSON(m), v.Edition); e != nil {
			return v, e
		}
	}
	return v, tx.Commit()
}
func one(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func (s *Store) Revision() int {
	var n int
	_ = s.DB.QueryRow("select coalesce(max(seq),0) from event").Scan(&n)
	return n
}
func (s *Store) Events(run string, revision int) ([]Event, error) {
	r, e := s.Run(run)
	if e != nil {
		return nil, e
	}
	visible := map[string]bool{}
	for _, h := range r.Hits {
		visible[h.Edition] = true
	}
	rows, e := s.DB.Query("select id,edition from event where seq<=? order by seq", revision)
	if e != nil {
		return nil, e
	}
	var ids []string
	for rows.Next() {
		var id, edition string
		if rows.Scan(&id, &edition) != nil {
			rows.Close()
			return nil, Damaged
		}
		if edition == "" || visible[edition] {
			ids = append(ids, id)
		}
	}
	rows.Close()
	ev := []Event{}
	for _, id := range ids {
		v, e := s.Event(id)
		if e == Denied {
			continue
		}
		if e != nil {
			return nil, e
		}
		if visible[v.Edition] || v.Edition == "" && v.Run == run {
			ev = append(ev, v)
		}
	}
	return ev, rows.Err()
}
