// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"testing"
	"time"
)

func TestLocalOperatorView(t *testing.T) {
	s := setup(t)
	now := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	q, e := s.Save(Question{Original: "Private generated question", Mode: "any"})
	if e != nil {
		t.Fatal(e)
	}
	put := func(items ...Coverage) {
		t.Helper()
		if _, e := s.Freeze(q, Run{Sources: items}); e != nil {
			t.Fatal(e)
		}
		now = now.Add(time.Hour)
	}
	put(Coverage{Source: "index", Status: "ok", Attempts: 1})
	gap := s.Time()
	failure := Coverage{Source: "index", Status: "throttled", HTTP: 429, Attempts: 1, Request: "Private generated term"}
	put(failure)
	put(failure, Coverage{Source: "sample", Status: "invalid", Skipped: 2})
	v, e := s.Operations()
	if e != nil || v.RunsReviewed != 3 || v.OldestGap != gap || v.Sources["index"].Throttles != 2 || v.Sources["sample"].ParserFailures != 1 || v.Sources["sample"].Omitted != 2 || v.Sources["index"].SinceSuccessSeconds != 10800 || !v.BackupDue || bytes.Contains(JSON(v), []byte("Private")) {
		t.Fatal(v, e)
	}
	put(Coverage{Source: "index", Status: "ok", Next: "Private cursor"}, Coverage{Source: "index", Status: "ok"}, Coverage{Source: "sample", Status: "empty"})
	if e = s.NoteBackup(); e != nil {
		t.Fatal(e)
	}
	v, e = s.Operations()
	if e != nil || v.OldestGap != "" || v.BackupDue || v.LastCopy != s.Time() || v.Sources["index"].OpenGaps != 0 {
		t.Fatal(v, e)
	}
	now = now.Add(24 * time.Hour)
	if v, e = s.Operations(); e != nil || !v.BackupDue || v.BackupAgeHours != 24 {
		t.Fatal("overdue", v, e)
	}
	for range 97 {
		put(Coverage{Source: "sample", Status: "stale"})
	}
	v, e = s.Operations()
	if e != nil || !v.Truncated || v.RunsReviewed != 100 || v.Sources["sample"].StaleChecks != 97 {
		t.Fatal("window", v, e)
	}
}
