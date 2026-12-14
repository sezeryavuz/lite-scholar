package library

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strings"
)

type NoticePreview struct {
	Digest  string         `json:"digest,omitempty"`
	Actions map[string]int `json:"actions,omitempty"`
	Count   int            `json:"count,omitempty"`
	Applied bool           `json:"applied,omitempty"`
}

// NoticeCSV imports an authored, edition-resolved notice list. Never guess a
// version from a DOI. Preview and application must see the same rights and status.
func (s *Store) NoticeCSV(input, reviewer, confirm string) (NoticePreview, error) {
	result := NoticePreview{Actions: map[string]int{}}
	if !ValidText([]byte(input)) || len(input) > 120<<10 || reviewer == "" {
		return result, Invalid
	}
	r := csv.NewReader(strings.NewReader(input))
	r.FieldsPerRecord = 5
	fields, e := r.Read()
	if e != nil || !slices.Equal(fields, []string{"edition", "action", "date", "reporter", "link"}) {
		return result, Invalid
	}
	seen := map[string]bool{}
	var events []Event
	var editions []Edition
	for {
		f, e := r.Read()
		if e == io.EOF {
			break
		}
		if e != nil || len(events) >= 500 || seen[f[0]] || !Date(f[2]) || f[2] > s.Time() ||
			!one(f[1], "concern", "corrected", "retracted", "reinstated", "superseded", "changed", "deleted", "no notice found") ||
			strings.TrimSpace(f[3]) == "" || len(f[3]) > 200 || strings.ContainsAny(f[3], "\r\n") || f[4] != "" && !SafeLink(f[4]) {
			return result, Invalid
		}
		seen[f[0]] = true
		m, e := s.Edition(f[0])
		if e != nil {
			return result, e
		}
		if !noticeAllowed(m, f[1]) {
			return result, Conflict
		}
		editions = append(editions, m)
		events = append(events, Event{Kind: "notice", Edition: f[0], Action: f[1], Occurred: f[2], Reporter: f[3], Reviewer: reviewer, Link: f[4]})
		result.Actions[f[1]]++
	}
	if len(events) == 0 {
		return result, Invalid
	}
	result.Count = len(events)
	result.Digest = Digest([]any{s.Library, editions, events})
	if confirm == "" {
		return result, nil
	}
	if confirm != result.Digest {
		return result, Conflict
	}
	tx, e := s.DB.Begin()
	if e != nil {
		return result, e
	}
	defer tx.Rollback()
	for i, ev := range events {
		var b []byte
		if tx.QueryRow("select meta from edition where id=? and id not in (select id from revoked)", ev.Edition).Scan(&b) != nil {
			return result, Denied
		}
		var m Edition
		if json.Unmarshal(b, &m) != nil || Digest(m) != Digest(editions[i]) || !m.Rights.Allows(s.Now()) {
			return result, Conflict
		}
		ev.ID = ID("ev")
		ev.At = s.Time()
		if _, e = tx.Exec("insert into event(id,kind,edition,content) values(?,?,?,?)", ev.ID, "notice", ev.Edition, JSON(ev)); e != nil {
			return result, e
		}
		m.Status = ev.Action
		m.Checked = ev.At
		if _, e = tx.Exec("update edition set meta=? where id=?", JSON(m), ev.Edition); e != nil {
			return result, e
		}
	}
	if e = tx.Commit(); e != nil {
		return result, e
	}
	result.Applied = true
	return result, nil
}

func noticeAllowed(m Edition, action string) bool {
	if m.Status == "retracted" && action != "reinstated" && action != "retracted" {
		return false
	}
	if action == "reinstated" && m.Status != "retracted" && m.Status != "concern" {
		return false
	}
	if action == "no notice found" && !one(m.Status, "unchecked", "no notice found", "reinstated") {
		return false
	}
	return true
}
