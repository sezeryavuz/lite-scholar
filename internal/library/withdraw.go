package library

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
)

// Revoke is called only for a rights withdrawal or expiry. Access denial,
// index removal, redaction and the pending file list share one transaction.
// A crash after the commit leaves the material inaccessible. Startup retries
// removal before admitting work. Independently authorized copies can share bytes.
func (s *Store) Revoke(id string) error {
	s.intake.Lock()
	defer s.intake.Unlock()
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var raw []byte
	var m Edition
	if e = tx.QueryRow("select meta from edition where id=?", id).Scan(&raw); e != nil {
		return Missing
	}
	if json.Unmarshal(raw, &m) != nil {
		return Damaged
	}
	release, err := s.reserveWithdrawal()
	if err != nil {
		return err
	}
	defer release()
	if _, e = tx.Exec("pragma secure_delete=on"); e != nil {
		return e
	}
	if _, e = tx.Exec("insert or ignore into revoked values(?,?)", id, s.Time()); e != nil {
		return e
	}
	if _, e = tx.Exec("insert into papers(papers,rank) values('secure-delete',1)"); e != nil {
		return e
	}
	if _, e = tx.Exec("delete from papers where rowid=(select rowid from edition where id=?)", id); e != nil {
		return e
	}
	if _, e = tx.Exec("update edition set meta=?,family='',source='',native='' where id=?", JSON(Edition{ID: id, Status: "revoked"}), id); e != nil {
		return e
	}
	// A separately licensed attachment stays readable, but no longer
	// identifies this withdrawn edition.
	if _, e = tx.Exec(`update edition set meta=cast(json_remove(cast(meta as text),'$.attached_to') as blob)
 where source='local' and instr(meta,?) and json_extract(cast(meta as text),'$.attached_to')=?`, id, id); e != nil {
		return e
	}
	if e = rememberOriginal(tx, m); e != nil {
		return e
	}
	if e = redactAlerts(tx, id, m.Work); e != nil {
		return e
	}
	if e = redactLinked(tx, id); e != nil {
		return e
	}
	for _, h := range []string{m.Hash, m.Original} {
		if h != "" {
			if _, e = tx.Exec("insert or ignore into config values(?,?)", "purge/"+h, h); e != nil {
				return e
			}
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if s.OnWithdrawal != nil {
		s.OnWithdrawal()
	}
	return s.retryPurge()
}

// OmitLinks removes derived references. When a run has an
// omission, retain the fact and cost of every check without selectors,
// derived fields, per-record validation data or reusable cursors. Apply
// the same boundary before and after permanent withdrawal.
func (r *Run) OmitLinks() {
	r.CopyFrom = ""
	r.Attachment = ""
	r.Windows = nil
	r.Graph = nil
	r.Context = nil
	for i, c := range r.Sources {
		r.Sources[i] = Coverage{
			Source: c.Source, Status: c.Status, Operation: c.Operation, Clock: c.Clock, Page: c.Page,
			From: c.From, To: c.To, Started: c.Started, Finished: c.Finished,
			HTTP: c.HTTP, Attempts: c.Attempts, Observed: c.Observed, Skipped: c.Skipped, Total: c.Total,
			Bytes: c.Bytes, Credits: c.Credits, Preserved: c.Preserved, Shared: c.Shared,
		}
	}
}

func redactLinked(tx *sql.Tx, id string) error {
	// A withdrawn ID keeps its place in the sealed snapshot. Run projects
	// this placeholder into an explicit omission before returning any hits.
	var last int64
	for {
		var row int64
		var b []byte
		err := tx.QueryRow("select rowid,content from run where rowid>? and instr(content,?) order by rowid limit 1", last, id).Scan(&row, &b)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return err
		}
		last = row
		var r Run
		if json.Unmarshal(b, &r) != nil {
			return Damaged
		}
		changed := false
		for i, h := range r.Hits {
			if h.Edition == id {
				r.Hits[i] = Hit{Edition: id}
				changed = true
			}
		}
		for i, o := range r.Observations {
			if o.Edition == id {
				r.Observations[i] = Observation{ID: o.ID, Edition: id, Reason: "rights withdrawn"}
				changed = true
			}
		}
		if changed {
			// Remove derived identifiers and stop reusing affected validators. The
			// next explicit refresh must establish a fresh checkpoint.
			for _, window := range r.Windows {
				if _, err = tx.Exec("delete from checkpoint where k=?", "win_"+Digest([]string{r.Lineage, window.Route})); err != nil {
					return err
				}
			}
			r.OmitLinks()

			if _, err = tx.Exec("update run set content=? where rowid=?", JSON(r), row); err != nil {
				return err
			}
		}
	}
	last = 0
	hidden := map[string]bool{}
	for {
		var seq int64
		var b []byte
		err := tx.QueryRow("select seq,content from event where seq>? order by seq limit 1", last).Scan(&seq, &b)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return err
		}
		last = seq
		var ev Event
		if json.Unmarshal(b, &ev) != nil {
			return Damaged
		}
		remove := ev.Edition == id || ev.Target == id || hidden[ev.Prior]
		for _, ref := range ev.Evidence {
			remove = remove || hidden[ref]
		}
		if remove {
			hidden[ev.ID] = true
			if _, err = tx.Exec("update event set kind='withdrawn',edition=?,content=? where seq=?", id, JSON(Event{ID: ev.ID, Edition: id, Kind: "withdrawn"}), seq); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Store) retryPurge() error {
	for {
		var h string
		err := s.DB.QueryRow("select v from config where k like 'purge/%' limit 1").Scan(&h)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil || len(h) != 64 || !inventoryName("objects/sha256/"+h[:2]+"/"+h) {
			return Damaged
		}
		var refs int
		if err = s.DB.QueryRow(`select count(*) from edition where id not in(select id from revoked) and (json_extract(cast(meta as text),'$.sha256')=? or json_extract(cast(meta as text),'$.original')=?)`, h, h).Scan(&refs); err != nil {
			return err
		}
		if refs == 0 {
			path := filepath.Join(s.Root, "objects", "sha256", h[:2], h)
			parent, e := filepath.EvalSymlinks(filepath.Dir(path))
			base, bErr := filepath.EvalSymlinks(s.Root)
			if e != nil || bErr != nil || parent != filepath.Join(base, "objects", "sha256", h[:2]) {
				return Damaged
			}
			if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
				return Damaged
			}
		}
		res, e := s.DB.Exec("delete from config where k=?", "purge/"+h)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return Damaged
		}
	}
}
