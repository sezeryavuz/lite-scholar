// SPDX-License-Identifier: Apache-2.0
package library

import "github.com/sezeryavuz/lite-scholar/internal/document"

// A check failure carries only identifiers from the visible event index
// and a fixed reason. Never echo text or locators that failed validation.
type ReviewIssue struct {
	Edition string `json:"edition"`
	Event   string `json:"event"`
	Reason  string `json:"reason"`
}

type ReviewState struct {
	Revision int           `json:"revision"`
	Events   []Event       `json:"events"`
	Issues   []ReviewIssue `json:"issues,omitempty"`
	Withheld int           `json:"withheld_claims"`
}

// Exports and clients requesting a complete history require every check.
func (s *Store) Events(run string, revision int) ([]Event, error) {
	result, e := s.reviewHistory(run, revision, false)
	if e != nil {
		return nil, e
	}
	return result.Events, nil
}

// ReviewView is a read-only queue computed from the current rights and
// saved evidence. A transient failure does not rewrite any prior decision.
func (s *Store) ReviewView(run string, revision int) (ReviewState, error) {
	return s.reviewHistory(run, revision, true)
}

func (s *Store) reviewHistory(run string, revision int, allowIssues bool) (ReviewState, error) {
	var out ReviewState
	if revision < 0 || revision > s.Revision() {
		return out, Invalid
	}
	r, e := s.Run(run)
	if e != nil {
		return out, e
	}
	visible := map[string]bool{}
	for _, h := range r.Hits {
		visible[h.Edition] = true
	}
	rows, e := s.DB.Query("select id,kind,edition from event where seq<=? order by seq", revision)
	if e != nil {
		return out, e
	}
	type key struct{ id, kind, edition string }
	var index []key
	for rows.Next() {
		var entry key
		if rows.Scan(&entry.id, &entry.kind, &entry.edition) != nil {
			rows.Close()
			return out, Damaged
		}
		if entry.edition == "" || visible[entry.edition] {
			index = append(index, entry)
		}
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return out, e
	}
	out.Revision = revision
	out.Events = []Event{}
	held := map[string]bool{}
	unchecked := map[string]bool{}
	checked := map[string]Event{}
	for _, entry := range index {
		v, _, err := s.readEvent(entry.id)
		if err == nil && !regionLinks(v, func(id string) (Event, bool) { prior, ok := checked[id]; return prior, ok }) {
			err = Conflict
		}
		if err == nil && v.Kind == "evidence" {
			checked[v.ID] = v
		}
		if err == Denied {
			continue
		}
		if err != nil {
			if !allowIssues || entry.kind != "evidence" || !visible[entry.edition] {
				return ReviewState{}, err
			}
			m, readErr := s.Edition(entry.edition)
			if readErr == Denied {
				continue
			}
			if readErr != nil {
				return ReviewState{}, readErr
			}
			reason := "check_failed"
			switch {
			case err == Damaged || err == Missing:
				reason = "integrity"
			case err == Unmapped:
				reason = "unmapped"
			case m.Media == "application/pdf" && !document.Available():
				reason = "reader_unavailable"
			case err == Conflict || err == Invalid:
				reason = "mismatch"
			}
			out.Issues = append(out.Issues, ReviewIssue{entry.edition, entry.id, reason})
			held[entry.edition] = true
			unchecked[entry.id] = true
			continue
		}
		if visible[v.Edition] || v.Edition == "" && v.Run == run {
			out.Events = append(out.Events, v)
		}
	}
	if len(out.Issues) == 0 {
		return out, nil
	}

	// A damaged correction must not revive its predecessor. Withhold the
	// edition's evidence set and the claims that depend on it. Keep the
	// remaining decisions and warnings available to the reviewer.
	for _, v := range out.Events {
		if v.Kind == "evidence" && held[v.Edition] {
			unchecked[v.ID] = true
		}
	}
	hide := map[string]bool{}
	for i := len(out.Events) - 1; i >= 0; i-- {
		v := out.Events[i]
		if v.Kind != "claim" {
			continue
		}
		for _, ref := range v.Evidence {
			if unchecked[ref] {
				hide[v.ID] = true
			}
		}
		if hide[v.ID] && v.Prior != "" {
			hide[v.Prior] = true
		}
	}
	filtered := []Event{}
	for _, v := range out.Events {
		if unchecked[v.ID] {
			continue
		}
		if hide[v.ID] {
			out.Withheld++
			continue
		}
		filtered = append(filtered, v)
	}
	out.Events = filtered
	return out, nil
}
