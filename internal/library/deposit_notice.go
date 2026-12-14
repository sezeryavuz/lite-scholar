// SPDX-License-Identifier: Apache-2.0
package library

import (
	"encoding/json"
	"slices"
	"strings"
)

// DepositChange is an update about one registry record. It does not grant
// access to a copy or identify any of the other editions in a study.
type DepositChange struct {
	Notice, Action, Occurred, Reporter, Relation string
}

// CheckDeposit applies a bounded set of observations about one exact DOI
// deposit. No call to this method can change a local paper or an OpenAlex
// work with a matching DOI. Multiple versions need an explicit review.
func (s *Store) CheckDeposit(source, doi string, changes []DepositChange) (bool, error) {
	if !one(source, "crossref", "crossref_polite") || doi == "" || doi != DOI(doi) || len(changes) == 0 || len(changes) > 128 {
		return false, Invalid
	}
	at := s.Time()
	for _, v := range changes {
		if v.Occurred != "" && (!Date(v.Occurred) || len(v.Occurred) > 10 || v.Occurred > at) || !one(v.Reporter, "publisher", "retraction-watch", "unspecified") {
			return false, Invalid
		}
		if v.Action == "no notice found" {
			if len(changes) > 1 || v.Notice != "" || v.Relation != "lookup" || v.Occurred != "" || v.Reporter != "unspecified" {
				return false, Invalid
			}
		} else if !one(v.Action, "corrected", "concern", "retracted", "reinstated") || v.Notice == "" || v.Notice != DOI(v.Notice) || v.Notice == doi || !one(v.Relation, "updated-by", "update-to") || !SafeLink("https://doi.org/"+v.Notice) {
			return false, Invalid
		}
	}
	changes = slices.Clone(changes)
	priority := map[string]int{"corrected": 1, "concern": 2, "retracted": 3, "reinstated": 4}
	slices.SortFunc(changes, func(a, b DepositChange) int {
		if a.Occurred != b.Occurred {
			return strings.Compare(a.Occurred, b.Occurred)
		}
		if a.Action != b.Action {
			return priority[a.Action] - priority[b.Action]
		}
		return strings.Compare(a.Notice, b.Notice)
	})
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("select meta from edition where source=? and native=? and id not in (select id from revoked) limit 2", source, doi)
	if err != nil {
		return false, err
	}
	var m Edition
	var n int
	for rows.Next() {
		var raw []byte
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &m) != nil {
			rows.Close()
			return false, Damaged
		}
		n++
	}
	if err = rows.Close(); err != nil {
		return false, err
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if n != 1 || m.Source != source || m.Native != doi || DOI(m.DOI) != doi || m.Hash != "" || m.Original != "" {
		return false, Conflict
	}
	if !m.Rights.Allows(s.Now()) {
		return false, Denied
	}
	history, err := tx.Query("select content from event where edition=? and kind='notice' order by seq limit 1025", m.ID)
	if err != nil {
		return false, err
	}
	type key struct{ action, occurred, reporter, link string }
	seen := map[key]bool{}
	last := Event{}
	var count int
	for history.Next() {
		var raw []byte
		last = Event{}
		if history.Scan(&raw) != nil || json.Unmarshal(raw, &last) != nil {
			history.Close()
			return false, Damaged
		}
		if last.Reviewer == "fixture" {
			seen[key{last.Action, last.Occurred, last.Reporter, last.Link}] = true
		}
		count++
	}
	if err = history.Close(); err != nil {
		return false, err
	}
	if err = history.Err(); err != nil {
		return false, err
	}
	if count > 1024 {
		return false, Capacity
	}
	if m.Checked > at {
		return false, Conflict
	}
	for _, v := range changes {
		ev := Event{Kind: "notice", Edition: m.ID, Reviewer: "fixture", Reporter: "Crossref simulation · " + v.Reporter, Action: v.Action, At: at, Occurred: v.Occurred, Note: v.Relation + " · " + doi}
		if v.Notice != "" {
			ev.Link = "https://doi.org/" + v.Notice
		}
		id := key{ev.Action, ev.Occurred, ev.Reporter, ev.Link}
		if seen[id] && ev.Action != "no notice found" {
			continue
		}
		if !noticeAllowed(m, v.Action) {
			return false, Conflict
		}
		if ev.Action == "no notice found" && last.Action == ev.Action && last.At == at {
			continue
		}
		// Independent statements may arrive out of order. An old or undated
		// reinstatement must never silently undo a later adverse finding.
		if ev.Action == "reinstated" && (len(ev.Occurred) != 10 || len(last.Occurred) != 10 || ev.Occurred <= last.Occurred) {
			return false, Conflict
		}
		if last.Action == "reinstated" && ev.Action != "no notice found" && (len(ev.Occurred) != 10 || ev.Occurred <= last.Occurred) {
			return false, Conflict
		}
		if count >= 1024 {
			return false, Capacity
		}
		ev.ID = ID("ev")
		if _, err = tx.Exec("insert into event(id,kind,edition,content) values(?,?,?,?)", ev.ID, ev.Kind, m.ID, JSON(ev)); err != nil {
			return false, err
		}
		m.Status = ev.Action
		seen[id] = true
		last = ev
		count++
	}
	m.Checked = at
	if _, err = tx.Exec("update edition set meta=? where id=?", JSON(m), m.ID); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
