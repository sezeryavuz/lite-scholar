// SPDX-License-Identifier: Apache-2.0
package library

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// The owner view contains counters and times. Leave request URLs, cursors,
// record IDs and raw errors inside their original restricted run.
type SourceActivity struct {
	LastAttempt, LastSuccess                                          string
	SinceSuccessSeconds                                               int64
	Starts, Throttles, ParserFailures, StaleChecks, Omitted, OpenGaps int
}
type Operations struct {
	Jobs, Interrupted, Unsettled, Scheduled, RunningSteps int
	RunsReviewed                                          int
	Truncated                                             bool
	OldestGap, LastCopy                                   string
	BackupDue                                             bool
	BackupAgeHours                                        int64
	Sources                                               map[string]SourceActivity
}

// NoteBackup records that a stopped copy finished. It implies no verification
// of encryption, separation, media durability or independent restoration.
func (s *Store) NoteBackup() error {
	release, e := s.Reserve(Growth{Saved: 64 << 10, Journal: 128 << 10})
	if e != nil {
		return e
	}
	defer release()
	_, e = s.DB.Exec("insert or replace into config(k,v) values('last_copy',?)", s.Time())
	return e
}

func (s *Store) Operations() (Operations, error) {
	v := Operations{BackupDue: true, Sources: map[string]SourceActivity{}}
	e := s.DB.QueryRow("select v from config where k='last_copy'").Scan(&v.LastCopy)
	if e != nil && e != sql.ErrNoRows {
		return v, e
	}
	now := s.Now()
	if v.LastCopy != "" {
		at, e := time.Parse(time.RFC3339, v.LastCopy)
		if e != nil || at.After(now) {
			return v, Damaged
		}
		v.BackupAgeHours = int64(now.Sub(at) / time.Hour)
		v.BackupDue = now.Sub(at) >= 24*time.Hour
	}
	if e = s.DB.QueryRow("select (select count(*) from jobs where state in ('running','queued')),(select count(*) from jobs where state='interrupted'),(select count(*) from receipt where status=0)").Scan(&v.Jobs, &v.Interrupted, &v.Unsettled); e != nil {
		return v, e
	}
	subs, e := s.Subscriptions("")
	if e != nil {
		return v, e
	}
	for _, sub := range subs {
		if sub.Flight != "" {
			v.RunningSteps++
		}
		if sub.State == "active" && sub.Grant != "" && now.Before(sub.ValidUntil) && sub.Next.Before(sub.Expires) {
			v.Scheduled++
		}
	}
	rows, e := s.DB.Query("select json_extract(cast(content as text),'$.created'), json_extract(cast(content as text),'$.lineage'),coalesce(json_extract(cast(content as text),'$.sources'),'[]') from run order by rowid desc limit 101")
	if e != nil {
		return v, e
	}
	defer rows.Close()
	resolved := map[[3]string]bool{}
	gaps := map[[3]string]string{}
	for rows.Next() {
		if v.RunsReviewed == 100 {
			v.Truncated = true
			break
		}
		var at, lineage string
		var raw []byte
		var checks []Coverage
		if rows.Scan(&at, &lineage, &raw) != nil || json.Unmarshal(raw, &checks) != nil {
			return v, Damaged
		}
		v.RunsReviewed++
		// Read the final page first. An earlier page with a continuation does
		// not clear a later failure, or create a gap after its continuation ran.
		seen := map[[3]string]bool{}
		for i := len(checks) - 1; i >= 0; i-- {
			c := checks[i]
			key := [3]string{lineage, c.Source, c.Route}
			if key[2] == "" {
				key[2] = c.Operation
			}
			if c.Attempts == 0 && (strings.HasPrefix(c.Reason, "preserved from ") || strings.HasPrefix(c.Reason, "carried from ")) {
				continue
			}
			a := v.Sources[c.Source]
			a.Starts += c.Attempts
			a.Omitted += c.Skipped
			if c.Attempts > 0 && a.LastAttempt == "" {
				a.LastAttempt = at
			}
			if c.HTTP == 429 || c.Status == "throttled" {
				a.Throttles++
			}
			if c.Status == "invalid" || c.Reason == "local import, rights or reader failure" {
				a.ParserFailures++
			}
			if c.Status == "stale" || strings.Contains(c.Reason, "stale") {
				a.StaleChecks++
			}
			if !seen[key] {
				seen[key] = true
				if (c.Status == "ok" || c.Status == "empty") && c.Next == "" && len(c.Frontier) == 0 {
					if a.LastSuccess == "" {
						a.LastSuccess = at
						stamp, err := time.Parse(time.RFC3339, at)
						if err != nil {
							return v, Damaged
						}
						a.SinceSuccessSeconds = max(0, int64(now.Sub(stamp)/time.Second))
					}
					resolved[key] = true
				} else if !resolved[key] {
					gaps[key] = at
				}
			}
			v.Sources[c.Source] = a
		}
	}
	for key, since := range gaps {
		if v.OldestGap == "" || since < v.OldestGap {
			v.OldestGap = since
		}
		a := v.Sources[key[1]]
		a.OpenGaps++
		v.Sources[key[1]] = a
	}
	return v, rows.Err()
}
