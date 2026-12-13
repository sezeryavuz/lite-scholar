package library

import "encoding/json"

type Alert struct {
	ID           string `json:"id,omitempty"`
	Run          string `json:"run,omitempty"`
	Change       Change `json:"change,omitempty"`
	Acknowledged bool   `json:"acknowledged,omitempty"`
}

func (s *Store) Alerts() ([]Alert, error) {
	rows, e := s.DB.Query("select content,ack from alert order by rowid desc limit 100")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		var b []byte
		var ack bool
		if rows.Scan(&b, &ack) != nil || json.Unmarshal(b, &a) != nil {
			return nil, Damaged
		}
		a.Acknowledged = ack
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) commitRun(r Run) error {
	var changes []Change
	if r.Base != "" {
		prev, e := s.Run(r.Base)
		if e != nil {
			return e
		}
		changes, e = s.Compare(prev, r)
		if e != nil {
			return e
		}
	}
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("insert into run values(?,?,?)", r.ID, r.Question, JSON(r)); e != nil {
		return e
	}
	for _, c := range changes {
		a := Alert{ID: Digest([]any{r.Lineage, c}), Run: r.ID, Change: c}
		if _, e = tx.Exec("insert or ignore into alert(id,content)values(?,?)", a.ID, JSON(a)); e != nil {
			return e
		}
	}
	for _, c := range r.Sources {
		if c.Route != "" {
			continue
		}
		if (c.Status == "ok" || c.Status == "empty") && c.Next == "" && c.Checkpoint != "unchanged" {
			if _, e = tx.Exec("insert or replace into checkpoint values(?,?)", Digest([]string{r.Lineage, c.Source, c.Request}), JSON(map[string]any{"run": r.ID, "coverage": c, "checked": r.Created})); e != nil {
				return e
			}
		}
	}
	if e = saveWindows(tx, r); e != nil {
		return e
	}
	if e = finishTick(tx, r); e != nil {
		return e
	}
	return tx.Commit()
}
