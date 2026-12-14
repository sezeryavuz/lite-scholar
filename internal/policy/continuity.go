// SPDX-License-Identifier: Apache-2.0
package policy

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func (l *Ledger) read(ctx context.Context, tx *sql.Tx, opening bool) (state, error) {
	var s state
	fi, e := os.Lstat(l.path)
	if e != nil || !library.SingleFile(fi) || !os.SameFile(fi, l.file) {
		return state{}, library.Damaged
	}
	raw, rows, e := library.ReadAdmission(ctx, tx, opening)
	if e != nil || json.Unmarshal(raw, &s) != nil || !s.consistent(rows) {
		return state{}, library.Damaged
	}
	return s, nil
}

func sane(u Usage) bool {
	p := Default()
	return u.Attempts >= 0 && u.Attempts <= p.Daily && u.Bytes >= 0 && u.Bytes <= p.DailyBytes &&
		u.Files >= 0 && u.Files <= p.Downloads && u.FileBytes >= 0 && u.FileBytes <= u.Files*p.FileBytes &&
		u.Credits >= 0 && u.Auto >= 0 && u.Auto <= min(96, u.Attempts) && u.AutoBytes >= 0 && u.AutoBytes <= min(24*MiB, u.Bytes)
}

// Reconcile while the stored day is still intact. Receipts retain reserved
// sizes, including interrupted attempts. Closed tickets in short-lived runs
// carry actual sizes. Joined views never incur another physical charge.
func (s *state) consistent(rows []library.AdmissionReceipt) bool {
	start := time.UnixMilli(s.Last).UTC().Truncate(24 * time.Hour)
	if s.Day != start.Format(time.DateOnly) || s.Last <= 0 || s.Hold < 0 ||
		!s.Limits.Valid() || s.Limits != s.Limits.Clamp(Default()) ||
		!s.Operator.Valid() || !(Bound{Routes: s.Preferences}).Valid() ||
		s.Hosts == nil || s.Runs == nil || s.Active == nil || s.Providers == nil || len(s.Active) > 2 || !sane(s.Total) {
		return false
	}

	var sum Usage
	for route, u := range s.Providers {
		if route == "" || !sane(u) || u.Credits > s.Total.Credits-sum.Credits {
			return false
		}
		sum.Attempts += u.Attempts
		sum.Bytes += u.Bytes
		sum.Files += u.Files
		sum.FileBytes += u.FileBytes
		sum.Credits += u.Credits
	}
	// Automatic usage is tracked only at installation level.
	sum.Auto, sum.AutoBytes = s.Total.Auto, s.Total.AutoBytes
	if sum != s.Total {
		return false
	}
	for name, h := range s.Hosts {
		if name == "" || h.Last > s.Last || h.Next < h.Last || h.Failed < 0 ||
			h.Remaining != nil && *h.Remaining < 0 || h.RequestsLeft != nil && (*h.RequestsLeft < 0 || h.RequestsReset <= 0) ||
			h.Active != "" && s.Active[h.Active].Host != name {
			return false
		}
	}
	byID := make(map[string]library.AdmissionReceipt, len(rows))
	count, reserved, units := 0, 0, 0
	for _, r := range rows {
		h, ok := s.Hosts[r.Host]
		a, active := s.Active[r.ID]
		if !ok || r.At > h.Last || r.At > s.Last || (r.Status == "reserved") != active ||
			active && (h.Active != r.ID || a.Bytes != r.Bytes || a.Credits != r.Units) {
			return false
		}
		if r.At >= start.UnixMilli() {
			count++
			reserved += r.Bytes
			units += r.Units
		}
		byID[r.ID] = r
	}
	if count != s.Total.Attempts+s.Total.Files || reserved < s.Total.Bytes+s.Total.FileBytes || units > s.Total.Credits {
		return false
	}

	var known Usage
	check := func(id string, a Ticket) bool {
		r, ok := byID[id]
		if !ok || a.ID != id || a.Host != r.Host || a.Route == "" || a.Run == "" ||
			a.Bytes < 0 || a.Bytes > r.Bytes || a.Credits < r.Units || a.Day != time.UnixMilli(r.At).UTC().Format(time.DateOnly) {
			return false
		}
		if a.Day != s.Day {
			return true
		}
		u, ok := s.Providers[a.Route]
		if !ok {
			return false
		}
		if a.File {
			known.Files++
			known.FileBytes += a.Bytes
			return !a.Auto && u.Files >= 1 && u.FileBytes >= a.Bytes
		}
		known.Attempts++
		known.Bytes += a.Bytes
		if a.Auto {
			known.Auto++
			known.AutoBytes += a.Bytes
		}
		return u.Attempts >= 1 && u.Bytes >= a.Bytes
	}
	for id, a := range s.Active {
		if !check(id, a) || s.Hosts[a.Host].Active != id {
			return false
		}
	}
	for name, run := range s.Runs {
		if name == "" || run.Start < start.UnixMilli() || run.Start > s.Last || run.Routes == nil || !sane(run.Used) {
			return false
		}
		for id, a := range run.Closed {
			if a.Run != name || a.Day != s.Day || byID[id].Status != "closed" || run.Routes[a.Route] <= 0 || !check(id, a) {
				return false
			}
		}
	}
	return known.Attempts <= sum.Attempts && known.Bytes <= sum.Bytes && known.Files <= sum.Files && known.FileBytes <= sum.FileBytes &&
		known.Auto <= sum.Auto && known.AutoBytes <= sum.AutoBytes && known.Attempts-known.Auto <= sum.Attempts-sum.Auto && known.Bytes-known.AutoBytes <= sum.Bytes-sum.AutoBytes
}
