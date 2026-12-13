package library

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

type Alert struct {
	ID           string `json:"id,omitempty"`
	Run          string `json:"run,omitempty"`
	At           string `json:"at,omitempty"`
	Observation  string `json:"observation_digest,omitempty"`
	Mentions     int    `json:"mentions,omitempty"`
	Change       Change `json:"change,omitempty"`
	Acknowledged bool   `json:"acknowledged,omitempty"`
}

func (s *Store) Alerts() ([]Alert, error) {
	list, _, err := s.AlertPage(0, 100)
	return list, err
}

// AlertPage uses a stable row boundary, so new arrivals do not shift older
// pages. Clients receive a signed cursor instead of the internal row number.
func (s *Store) AlertPage(before, limit int) ([]Alert, int, error) {
	if limit < 1 || limit > 100 || before < 0 {
		return nil, 0, Invalid
	}
	rows, e := s.DB.Query("select rowid,content,ack from alert where (?=0 or rowid<?) order by rowid desc limit ?", before, before, limit+1)
	if e != nil {
		return nil, 0, e
	}
	defer rows.Close()
	out := []Alert{}
	last := 0
	for rows.Next() {
		if len(out) == limit {
			return out, last, nil
		}
		var a Alert
		var b []byte
		var ack bool
		if rows.Scan(&last, &b, &ack) != nil || json.Unmarshal(b, &a) != nil || a.ID == "" {
			return nil, 0, Damaged
		}
		a.Acknowledged = ack
		out = append(out, a)
	}
	return out, 0, rows.Err()
}

// A replayed mention on a mirror carries no extra weight. Bind alerts to the
// changed material, ignoring rank, capture time, receipt IDs and retry counts.
func digestAlerts(r Run, changes []Change) []Alert {
	hits := map[string]Hit{}
	for _, h := range r.Hits {
		hits[h.Edition] = h
	}
	type group struct {
		item         Alert
		observations []string
	}
	groups := map[string]*group{}
	var order []string
	for _, c := range changes {
		key := Digest([]string{c.Family, c.Kind, c.From, c.To})
		g := groups[key]
		if g == nil {
			g = &group{item: Alert{Run: r.ID, At: r.Created, Change: c}}
			groups[key] = g
			order = append(order, key)
		}
		h := hits[c.Edition]
		stamp := ""
		if strings.HasPrefix(c.Kind, "coverage ") || c.From != "" && c.From != c.To {
			// Recovery or reinstatement can start a distinct subsequent episode.
			stamp = r.Base
		}
		observation := Digest([]string{c.Edition, h.Title, h.Date, h.Hash, h.Status, h.Language, h.Link, stamp})
		if !slices.Contains(g.observations, observation) {
			g.observations = append(g.observations, observation)
		}
	}
	list := make([]Alert, 0, len(order))
	for _, key := range order {
		g := groups[key]
		slices.Sort(g.observations)
		a := g.item
		a.Mentions = len(g.observations)
		a.Observation = Digest(g.observations)
		a.ID = Digest([]string{r.Lineage, key, a.Observation})
		list = append(list, a)
	}
	return list
}

// A withdrawal keeps the alert and acknowledgement history while removing
// source and family identifiers that can no longer be shown.
func redactAlerts(tx *sql.Tx, edition, work string) error {
	var last int64
	for {
		var row int64
		var b []byte
		err := tx.QueryRow(`select rowid,content from alert where rowid>? and
   (json_extract(cast(content as text),'$.change.edition')=? or
   (?<>'' and json_extract(cast(content as text),'$.change.family')=? and json_extract(cast(content as text),'$.mentions')>1))
   order by rowid limit 1`, last, edition, work, work).Scan(&row, &b)
		if err == sql.ErrNoRows {
			return nil
		}
		var a Alert
		if err != nil || json.Unmarshal(b, &a) != nil {
			return Damaged
		}
		a.Change = Change{Kind: "rights withdrawn · details omitted"}
		a.Observation = ""
		if _, err = tx.Exec("update alert set content=? where rowid=?", JSON(a), row); err != nil {
			return err
		}
		last = row
	}
}
