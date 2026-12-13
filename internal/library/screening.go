package library

import (
	"encoding/json"
	"slices"
	"strings"
)

// Screening separates decisions by snapshot, edition, rule and stage.
// Only the adjudication and owner projections expose both streams.
type Screening struct {
	Edition    string  `json:"edition,omitempty"`
	Rule       string  `json:"rule,omitempty"`
	Stage      string  `json:"stage,omitempty"`
	State      string  `json:"state,omitempty"`
	Decisions  []Event `json:"decisions,omitempty"`
	Resolution *Event  `json:"resolution,omitempty"`
}

func (s *Store) Screening(run, actor string, blind bool) ([]Screening, error) {
	snapshot, e := s.Run(run)
	if e != nil {
		return nil, e
	}
	visible := map[string]bool{}
	for _, h := range snapshot.Hits {
		visible[h.Edition] = true
	}
	rows, e := s.DB.Query("select content from event where kind in ('decision','adjudication') order by seq")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	index := map[[3]string]int{}
	items := []Screening{}
	for rows.Next() {
		var b []byte
		var v Event
		if rows.Scan(&b) != nil || json.Unmarshal(b, &v) != nil {
			return nil, Damaged
		}
		if !v.Blind || v.Run != run || !visible[v.Edition] || (blind && v.Reviewer != actor) {
			continue
		}
		key := [3]string{v.Edition, v.Rule, v.Stage}
		i, ok := index[key]
		if !ok {
			i = len(items)
			index[key] = i
			items = append(items, Screening{Edition: v.Edition, Rule: v.Rule, Stage: v.Stage})
		}
		x := &items[i]
		if v.Kind == "adjudication" {
			x.Resolution = &v
			x.State = "adjudicated"
			continue
		}
		x.Resolution = nil
		pos := slices.IndexFunc(x.Decisions, func(other Event) bool { return other.Reviewer == v.Reviewer })
		if pos >= 0 {
			x.Decisions[pos] = v
		} else {
			x.Decisions = append(x.Decisions, v)
		}
		x.State = "awaiting second reviewer"
		if blind {
			x.State = "recorded"
		} else if len(x.Decisions) == 2 {
			a, b := x.Decisions[0], x.Decisions[1]
			x.State = "agreement"
			if a.Action != b.Action || a.Action == "exclude" && a.Reason != b.Reason {
				x.State = "disagreement"
			}
		}
	}
	return items, rows.Err()
}
func (s *Store) validateScreen(v Event) error {
	if !v.Blind {
		if v.Kind == "adjudication" || len(v.Resolves) != 0 {
			return Invalid
		}
		return nil
	}
	r, err := s.Run(v.Run)
	if err != nil || v.Rule != string(JSON(r.Revision)) {
		return Conflict
	}
	items, err := s.Screening(v.Run, "", false)
	if err != nil {
		return err
	}
	var panel Screening
	for _, x := range items {
		if x.Edition == v.Edition && x.Stage == v.Stage && x.Rule == v.Rule {
			panel = x
			break
		}
	}
	if v.Kind == "adjudication" {
		if panel.State != "disagreement" || v.Prior != "" || strings.TrimSpace(v.Reason) == "" || len(v.Resolves) != 2 {
			return Conflict
		}
		for i, d := range panel.Decisions {
			if v.Reviewer == d.Reviewer {
				return Denied
			}
			if v.Resolves[i] != d.ID {
				return Conflict
			}
		}
		return nil
	}
	if len(v.Resolves) != 0 {
		return Invalid
	}
	for _, d := range panel.Decisions {
		if d.Reviewer == v.Reviewer {
			if v.Prior != d.ID {
				return Conflict
			}
			return nil
		}
	}
	if len(panel.Decisions) >= 2 || v.Prior != "" {
		return Conflict
	}
	return nil
}
