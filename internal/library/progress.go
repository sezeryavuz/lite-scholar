package library

import (
	"database/sql"
	"encoding/json"
	"slices"
	"time"
)

// Progress describes a translated operation, including every page in its
// interval. A completed update interval and a latest-only sample have different
// meanings even if the HTTP requests both succeeded.
type Progress struct {
	Route        string   `json:"route,omitempty"`
	Source       string   `json:"source,omitempty"`
	Basis        string   `json:"basis,omitempty"`
	From         string   `json:"from,omitempty"`
	Through      string   `json:"through,omitempty"`
	Checked      string   `json:"checked,omitempty"`
	Previous     string   `json:"previous,omitempty"`
	Run          string   `json:"run,omitempty"`
	Hi           string   `json:"high,omitempty"`
	Ties         []string `json:"ties,omitempty"`
	IDs          []string `json:"ids,omitempty"`
	Validator    string   `json:"validator,omitempty"`
	Gap          string   `json:"gap,omitempty"`
	Cursor       string   `json:"cursor,omitempty"`
	CursorExpiry string   `json:"cursor_expires,omitempty"`
}

func (s *Store) Progress(lineage, key string) (Progress, error) {
	var p Progress
	var b []byte
	e := s.DB.QueryRow("select content from checkpoint where k=?", "win_"+Digest([]string{lineage, key})).Scan(&b)
	if e == sql.ErrNoRows {
		return p, nil
	}
	if e != nil || json.Unmarshal(b, &p) != nil || p.Route != key || p.Run == "" || p.Gap != "" {
		return Progress{}, Damaged
	}
	return p, nil
}

func (s *Store) intervals(r *Run) error {
	if r.Mode != "simulation" {
		return nil
	}
	groups := map[string][]int{}
	var order []string
	for i, c := range r.Sources {
		if c.Route == "" {
			continue
		}
		if groups[c.Route] == nil {
			order = append(order, c.Route)
		}
		groups[c.Route] = append(groups[c.Route], i)
	}
	for _, key := range order {
		list := groups[key]
		last := &r.Sources[list[len(list)-1]]
		old, err := s.Progress(r.Lineage, key)
		if err != nil {
			return err
		}
		p := Progress{Route: key, Source: last.Source, Basis: last.Clock, Previous: old.Run, From: last.From, Through: last.To, Checked: r.Created, Validator: last.Validator}
		if r.Tick != nil {
			p.Checked = r.Tick.At.UTC().Format(time.RFC3339)
		}
		// Record the high water mark even for a filtered catalog entry or
		// a tombstone that can never become an evidence observation.
		mark := func(id, high string) {
			if !slices.Contains(p.IDs, id) {
				p.IDs = append(p.IDs, id)
			}
			if high == "" || high < p.Hi {
				return
			}
			if high > p.Hi {
				p.Hi = high
				p.Ties = nil
			}
			if !slices.Contains(p.Ties, id) {
				p.Ties = append(p.Ties, id)
			}
		}
		preserved := true
		included := map[string]bool{}
		for _, i := range list {
			c := r.Sources[i]
			preserved = preserved && c.Preserved
			included[c.Fingerprint] = true
			for _, h := range c.CatalogRecords {
				mark(h.Identifier, h.Datestamp)
			}
			if c.Next != "" {
				p.Cursor = c.Next
				p.CursorExpiry = c.NextExpiry
			}
			if c.Status != "ok" && c.Status != "empty" {
				p.Gap = c.Status + " " + c.Reason
			}
		}
		if last.Next != "" && p.Gap == "" {
			p.Gap = "unread continuation"
		}
		for _, obs := range r.Observations {
			if !included[obs.Route] || obs.Native == "" {
				continue
			}
			high := obs.Updated
			if obs.Provider == "stack" && p.Basis == "creation" {
				high = obs.Fields["date"]
			} else if p.Basis == "first_index" {
				high = obs.Fields["first_index"]
			} else if obs.Provider == "europepmc" && p.Basis == "publication" {
				high = obs.Fields["first_publication"]
			} else if (obs.Provider == "datacite" || obs.Provider == "zenodo") && p.Basis == "publication" || high == "" && p.Basis != "index" && p.Basis != "updated" {
				high = obs.Fields["date"]
			}
			mark(obs.Native, high)
		}
		if p.Basis == "latest" && len(last.FeedKeys) > 0 {
			p.IDs = slices.Clone(last.FeedKeys)
		}
		slices.Sort(p.IDs)
		slices.Sort(p.Ties)
		if !preserved && p.Gap == "" && p.Basis == "latest" && len(old.IDs) > 0 {
			overlap := false
			for _, id := range p.IDs {
				if slices.Contains(old.IDs, id) {
					overlap = true
					break
				}
			}
			if !overlap {
				p.Gap = "possible feed rollover · no overlapping IDs"
				last.Reason = p.Gap
				last.Status = "partial"
			}
		}
		if !preserved && old.Through != "" && p.Through != "" && p.Through < old.Through && (p.Basis == "index" || p.Basis == "updated" || p.Basis == "datestamp") {
			p.Gap = "older interval · newer checkpoint retained"
		}
		if preserved {
			// Reusing an earlier result is neither a check of upstream state nor
			// authority to roll back a more recent independent checkpoint.
			p.Checked = last.Finished
			if p.Gap == "" {
				p.Cursor, p.CursorExpiry = "", ""
			}
			last.Checkpoint = "retained without a new check"
		} else if p.Gap != "" {
			last.Checkpoint = "unchanged"
		} else {
			p.Cursor = ""
			p.CursorExpiry = ""
			p.Run = r.ID
			last.Checkpoint = "sample only"
			if p.Basis == "index" || p.Basis == "updated" || p.Basis == "datestamp" || p.Basis == "first_index" || p.Basis == "publication" || p.Basis == "creation" || p.Basis == "older" {
				last.Checkpoint = p.Basis + " through " + p.Through
			}
		}
		r.Windows = append(r.Windows, p)
	}
	return nil
}

func saveWindows(tx *sql.Tx, r Run) error {
	for _, p := range r.Windows {
		if p.Gap != "" || p.Run != r.ID {
			continue
		}
		k := "win_" + Digest([]string{r.Lineage, p.Route})
		if _, e := tx.Exec("insert or replace into checkpoint values(?,?)", k, JSON(p)); e != nil {
			return e
		}
	}
	return nil
}
