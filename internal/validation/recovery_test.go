// SPDX-License-Identifier: Apache-2.0
package validation

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Interrupt a disposable table rebuild after spilling dirty pages. The child
// exits without defers so only SQLite and OS lock recovery can fix the copy.
func TestInterruptedUpgrade(t *testing.T) {
	if os.Getenv("LITE_TEST_REBUILD") == "synthetic" {
		root, e := io.ReadAll(io.LimitReader(os.Stdin, 4096))
		if e != nil || filepath.Base(string(root)) != "fault-injection" {
			t.Fatal("root")
		}
		s, e := library.Open(string(root), false)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.DB.Exec("pragma cache_size=4; pragma cache_spill=1; begin immediate; alter table event rename to prior_event; create table event as select * from prior_event; create table migration_pad as select zeroblob(524288) as size; pragma user_version=2"); e != nil {
			t.Fatal(e)
		}
		if i, e := os.Stat(filepath.Join(s.Root, "library.sqlite-journal")); e != nil || i.Size() <= 512 {
			t.Fatal("hot journal required")
		}
		os.Exit(47)
	}
	original := db(t)
	if _, e := original.Example(); e != nil {
		t.Fatal(e)
	}
	request := library.Export{Run: "s1", Audience: "local", Revision: original.Revision()}
	before, e := original.Bundle(request)
	if e != nil {
		t.Fatal(e)
	}
	if sum := library.Digest(before); sum != "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14" {
		t.Fatal("unexpected baseline", sum)
	}
	instant := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return instant }
	ledger, e := policy.Open(original.Root, now)
	if e != nil {
		t.Fatal(e)
	}
	limit := policy.Default()
	limit.Daily = 71
	if e = ledger.Set(limit); e != nil {
		t.Fatal(e)
	}
	req := policy.Request{Run: "test", Host: "example.org", Route: "fixture", Start: instant, Max: limit, RouteCap: 5, Interval: time.Second, Bytes: 1024, Free: true}
	v, e := ledger.Reserve(req)
	if e != nil {
		t.Fatal(e)
	}
	if e = ledger.Settle(v.ID, policy.Result{Status: "ok", Bytes: 256}); e != nil {
		t.Fatal(e)
	}
	ledger.Close()
	work := t.TempDir()
	backup := filepath.Join(work, "backup")
	digest, e := original.Backup(backup)
	if e != nil {
		t.Fatal(e)
	}
	old := original.Profile
	original.Close()

	stage := filepath.Join(work, "fault-injection")
	if e = library.Restore(backup, stage, digest, nil); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestInterruptedUpgrade$")
	cmd.Stdin = bytes.NewBufferString(stage)
	cmd.Env = append(os.Environ(), "LITE_TEST_REBUILD=synthetic")
	out, e := cmd.CombinedOutput()
	var status *exec.ExitError
	if !errors.As(e, &status) || status.ExitCode() != 47 {
		t.Fatalf("unplanned child exit %v %s", e, out)
	}
	verify := func(dir string) *library.Store {
		t.Helper()
		st, e := library.Open(dir, false)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(st.Close)
		var remnants int
		if st.DB.QueryRow("select count(*) from sqlite_master where name in ('prior_event','migration_pad')").Scan(&remnants) != nil || remnants != 0 {
			t.Fatal("partial migration")
		}
		b, e := st.Bundle(request)
		if e != nil || library.Digest(b) != library.Digest(before) || old != st.Profile || st.Check() != nil {
			t.Fatal("restore mismatch", e)
		}
		ledger, e := policy.Open(st.Root, now)
		if e != nil {
			t.Fatal(e)
		}
		saved, e := ledger.Status()
		ledger.Close()
		if e != nil || saved.Limits.Daily != 71 || saved.Used.Attempts != 1 || saved.Used.Bytes != 256 {
			t.Fatal("budget drift", saved, e)
		}
		return st
	}
	st := verify(stage)
	var pages int
	if e = st.DB.QueryRow("pragma page_count").Scan(&pages); e != nil {
		t.Fatal(e)
	}
	// Cap this disposable connection at its current allocation. Do not fill the host disk.
	if _, e = st.DB.Exec("pragma max_page_count=" + string(library.JSON(pages))); e != nil {
		t.Fatal(e)
	}
	tx, e := st.DB.Begin()
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec("create table migration_pad as select zeroblob(4194304) as size")
	var sqliteErr sqlite3.Error
	if !errors.As(e, &sqliteErr) || sqliteErr.Code != sqlite3.ErrFull {
		t.Fatalf("wanted SQLITE_FULL, got %v", e)
	}
	_ = tx.Rollback()
	st.Close()
	st = verify(stage)
	if _, e = st.DB.Exec("pragma user_version=2"); e != nil {
		t.Fatal(e)
	}
	st.Close()
	if unexpected, e := library.Open(stage, false); e == nil {
		unexpected.Close()
		t.Fatal("unknown schema accepted")
	}

	t0 := time.Now()
	fallback := filepath.Join(work, "fallback")
	if e = library.Restore(backup, fallback, digest, nil); e != nil {
		t.Fatal(e)
	}
	rolled := verify(fallback)
	t.Logf("verified fallback in %v, hash %s", time.Since(t0), library.Digest(before))
	rolled.Close()
	var blob string
	if e = filepath.WalkDir(filepath.Join(fallback, "objects"), func(path string, d os.DirEntry, e error) error {
		if e == nil && d.Type().IsRegular() {
			blob = path
		}
		return e
	}); e != nil || blob == "" {
		t.Fatal("missing object")
	}
	if e = os.WriteFile(blob, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if broken, e := library.Open(fallback, false); e != library.Damaged {
		if e == nil {
			broken.Close()
		}
		t.Fatal("object corruption not detected", e)
	}
	verify(original.Root)
}
