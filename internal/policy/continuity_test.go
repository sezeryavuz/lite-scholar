// SPDX-License-Identifier: Apache-2.0
package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func ledgerBytes(t *testing.T, l *Ledger) []byte {
	t.Helper()
	var raw []byte
	if e := l.db.QueryRow("select body from ledger where id=1").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return raw
}

func alterHistory(t *testing.T, l *Ledger, query string, args ...any) {
	t.Helper()
	r, e := l.db.Exec(query, args...)
	if e != nil {
		t.Fatal(e)
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		t.Fatal("expected one changed record", n, e)
	}
}

func TestAdmissionContinuity(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*state)
		sql  string
	}{
		{"missing-day", func(s *state) { s.Day = "" }, ""},
		{"shifted-day", func(s *state) { s.Day = "2026-12-09" }, ""},
		{"day-usage", func(s *state) { s.Total = Usage{} }, ""},
		{"automatic-usage", func(s *state) { s.Total.Auto = 0; s.Total.AutoBytes = 0 }, ""},
		{"source-usage", func(s *state) { s.Providers = nil }, ""},
		{"negative-source", func(s *state) { s.Providers["sample"] = Usage{Attempts: -1} }, ""},
		{"missing-routes", func(s *state) { r := s.Runs["run"]; r.Routes = nil; s.Runs["run"] = r }, ""},
		{"missing-host", func(s *state) { s.Hosts = map[string]Host{} }, ""},
		{"orphan-lease", func(s *state) { s.Hosts["example.org"] = Host{Active: "absent"} }, ""},
		{"source-limit", func(s *state) { s.Preferences = map[string]Rule{"sample": {Daily: -1}} }, ""},
		{"lost-receipt", nil, "delete from receipts"},
		{"future-receipt", nil, "update receipts set at=at+5000"},
		{"short-receipt", nil, "update receipts set bytes=1"},
		{"wrong-host", nil, "update receipts set host='other.invalid'"},
		{"missing-settlement", nil, "update receipts set status='reserved'"},
		{"unknown-status", nil, "update receipts set status='gone'"},
		{"missing-checksum", nil, "delete from ledger where id=2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			l, c, a := openClock(t, root)
			defer l.Close()
			spend(t, l, a)
			if tc.edit != nil {
				var s state
				if e := json.Unmarshal(ledgerBytes(t, l), &s); e != nil {
					t.Fatal(e)
				}
				tc.edit(&s)
				alterHistory(t, l, "update ledger set body=? where id=1", library.JSON(s))
			} else {
				alterHistory(t, l, tc.sql)
			}
			before := ledgerBytes(t, l)
			c.t = c.t.Add(2 * time.Second)
			if l.Ready(context.Background()) {
				t.Fatal("ready despite damage")
			}
			if _, e := l.Status(); !errors.Is(e, library.Damaged) {
				t.Fatal("usage", e)
			}
			if _, e := l.Reserve(a); !errors.Is(e, library.Damaged) {
				t.Fatal("dispatch", e)
			}
			if !bytes.Equal(before, ledgerBytes(t, l)) {
				t.Fatal("rewritten history")
			}
			l.Close()
			c.t = c.t.Add(72 * time.Hour)
			if other, e := Open(root, c.now); !errors.Is(e, library.Damaged) {
				if other != nil {
					other.Close()
				}
				t.Fatal("damage hidden by new day", e)
			}
		})
	}
}

func TestAdmissionSnapshotRewind(t *testing.T) {
	l, c, a := testLedger(t)
	spend(t, l, a)
	before := ledgerBytes(t, l)
	c.t = c.t.Add(2 * time.Second)
	spend(t, l, a)
	alterHistory(t, l, "update ledger set body=? where id=1", before)
	if l.Ready(context.Background()) {
		t.Fatal("older state ignores later receipt")
	}
	if _, e := l.Reserve(a); !errors.Is(e, library.Damaged) {
		t.Fatal("dispatch", e)
	}
}

func TestSpentDaySurvivesRestart(t *testing.T) {
	for _, damage := range []bool{false, true} {
		root := t.TempDir()
		l, c, a := openClock(t, root)
		p := Default()
		p.Daily = 1
		a.Manual = true
		if e := l.Set(p); e != nil {
			t.Fatal(e)
		}
		spend(t, l, a)
		if damage {
			alterHistory(t, l, "update ledger set body=cast(json_remove(cast(body as text),'$.Day') as blob) where id=1")
		}
		l.Close()
		c.t = c.t.Add(3 * time.Minute)
		a.Start = c.t
		a.Run = "next"
		l, e := Open(root, c.now)
		if damage {
			if e == nil {
				defer l.Close()
				if _, err := l.Reserve(a); err == nil {
					t.Fatal("extra request admitted after losing the day")
				}
			}
			if !errors.Is(e, library.Damaged) {
				t.Fatal("cannot verify consumption", e)
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		if _, e = l.Reserve(a); e == nil || e.Error() != "daily limit" {
			t.Fatal("daily charge lost", e)
		}
		c.t = c.t.Add(24 * time.Hour)
		a.Start = c.t
		spend(t, l, a)
		v, e := l.Status()
		if e != nil || v.Used.Attempts != 1 || v.Limits != p {
			t.Fatal("legitimate rollover failed", e)
		}
	}
}

func TestAdmissionPathLost(t *testing.T) {
	root := t.TempDir()
	l, _, a := openClock(t, root)
	defer l.Close()
	spend(t, l, a)
	if err := os.Rename(filepath.Join(root, "admission.sqlite"), filepath.Join(root, "saved")); err != nil {
		t.Fatal(err)
	}
	if l.Ready(context.Background()) {
		t.Fatal("ready without live accounting file")
	}
	if _, e := l.Status(); !errors.Is(e, library.Damaged) {
		t.Fatal("path loss", e)
	}
}

// Before the checksum was introduced, the snapshot and the receipt table
// were the only recovery evidence. Validate them before upgrading either.
func TestLegacyAdmission(t *testing.T) {
	for _, kind := range []string{"valid", "missing-day", "short-receipt", "lost-receipt", "bad-lease", "unknown-version", "failed-upgrade"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			l, c, a := openClock(t, root)
			limit := Default()
			limit.Daily = 60
			if e := l.Set(limit); e != nil {
				t.Fatal(e)
			}
			v, e := l.Reserve(a)
			if e != nil {
				t.Fatal(e)
			}
			if e = l.Settle(v.ID, Result{Bytes: 21, Status: "ok"}); e != nil {
				t.Fatal(e)
			}
			c.t = c.t.Add(time.Second)
			if _, e = l.Reserve(a); e != nil {
				t.Fatal(e)
			}
			if _, e = l.db.Exec("pragma user_version=0;delete from ledger where id=2"); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "missing-day":
				alterHistory(t, l, "update ledger set body=cast(json_remove(cast(body as text),'$.Day') as blob) where id=1")
			case "short-receipt":
				alterHistory(t, l, "update receipts set bytes=1 where status='closed'")
			case "lost-receipt":
				alterHistory(t, l, "delete from receipts where status='closed'")
			case "bad-lease":
				alterHistory(t, l, "update receipts set status='closed' where status='reserved'")
			case "unknown-version":
				_, e = l.db.Exec("pragma user_version=17")
			case "failed-upgrade":
				_, e = l.db.Exec("create trigger stop_upgrade before insert on ledger when new.id=2 begin select raise(abort,'test');end")
			}
			if e != nil {
				t.Fatal(e)
			}
			l.Close()
			path := filepath.Join(root, "admission.sqlite")
			before, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			l, e = Open(root, c.now)
			if kind != "valid" {
				if e == nil {
					l.Close()
					t.Fatal("expected refusal")
				}
				if kind != "failed-upgrade" && !errors.Is(e, library.Damaged) {
					t.Fatal(e)
				}
				if data, e := os.ReadFile(path); e != nil || !bytes.Equal(data, before) {
					t.Fatal("changed rejected history", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			defer l.Close()
			var version int
			if l.db.QueryRow("pragma user_version").Scan(&version) != nil || version != 1 {
				t.Fatal("version")
			}
			view, e := l.Status()
			if e != nil || view.Limits != limit || view.Used.Auto != 2 || view.Used.Bytes != 21+a.Bytes || view.Hosts[a.Host].Active != "" {
				t.Fatal("recovery lost charges or retained lease", e)
			}
			c.t = c.t.Add(time.Second)
			spend(t, l, a)
			if !l.Ready(t.Context()) {
				t.Fatal("unavailable after upgrade")
			}
		})
	}
}

func TestBackupRejectsInconsistentUsage(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	st, e := library.Open(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	l, _, a := openClock(t, root)
	spend(t, l, a)
	alterHistory(t, l, "delete from receipts")
	l.Close()
	dst := filepath.Join(t.TempDir(), "backup")
	if _, e = st.Backup(dst); !errors.Is(e, library.Damaged) {
		t.Fatal("inconsistent copy accepted", e)
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		t.Fatal("published partial copy")
	}
}
