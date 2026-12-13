package library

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
	for _, a := range digestAlerts(r, changes) {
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
