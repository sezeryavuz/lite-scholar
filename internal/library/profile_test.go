package library

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorageConsentAndLegacy(t *testing.T) {
	s := setup(t)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	original := s.Profile
	usage, err := s.Space()
	if err != nil {
		t.Fatal(err)
	}
	next := s.Profile
	next.Cache = 0
	next.Saved = usage.Saved - 1
	plan, err := s.StoragePolicy(next, "")
	if err != nil || plan.After.Pressure != "quota" || plan.After.QuotaHeadroom != 0 || plan.Applied || s.Profile != original {
		t.Fatal(err, plan)
	}
	if _, err = s.StoragePolicy(Defaults(true), ""); err != Denied {
		t.Fatal("profile conversion")
	}
	block, err := s.Reserve(Growth{Saved: 100, Scratch: 1024, Journal: 4096, Migration: 1024, Staging: 512, Backup: 1024})
	if err != nil {
		t.Fatal(err)
	}
	current, err := s.Space()
	if err != nil || current.Pending != 7780 || current.ReservedSaved != 100 || current.Reservations.Migration != 1024 {
		t.Fatal(err, current)
	}
	if _, err = s.StoragePolicy(next, plan.Digest); err != Conflict {
		t.Fatal("changed projection")
	}
	block()
	block()
	plan, err = s.StoragePolicy(next, "")
	if err != nil {
		t.Fatal(err)
	}
	mismatch := next
	mismatch.Cache = MiB
	if _, err = s.StoragePolicy(mismatch, plan.Digest); err != Conflict {
		t.Fatal("plan substitution")
	}
	accepted, err := s.StoragePolicy(next, plan.Digest)
	if err != nil || !accepted.Applied || s.Profile != next {
		t.Fatal(err, accepted)
	}
	if _, err = s.StoragePolicy(next, plan.Digest); err != Conflict {
		t.Fatal("old grant")
	}
	if _, err = s.Reserve(Growth{Saved: 1}); err != Capacity {
		t.Fatal("oversized store")
	}
	b, err := s.Bundle(Export{Run: "s1", Audience: "local", Revision: s.Revision()})
	if err != nil || b.Manifest == "" {
		t.Fatal("read blocked", err)
	}
	s.Close()
	reopened, err := Open(s.Root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Profile != next {
		t.Fatal("limits mutated on a move", reopened.Profile)
	}
	var n int
	if err = reopened.DB.QueryRow("select count(*) from config where k like 'storage/%'").Scan(&n); err != nil || n != 1 {
		t.Fatal("decision log", n, err)
	}
	if newer, err := reopened.Bundle(b.Request); err != nil || Digest(newer) != Digest(b) {
		t.Fatal("research changed")
	}
	restore, err := reopened.StoragePolicy(original, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reopened.StoragePolicy(original, restore.Digest); err != nil {
		t.Fatal(err)
	}
	if reopened.Profile != original {
		t.Fatal("rollback")
	}
}

func TestUnversionedProfile(t *testing.T) {
	s := setup(t)
	legacy := []byte("{\"saved\":100000000,\"cache\":12345,\"cache_hours\":5,\"log_bytes\":5555,\"log_hours\":12}")
	if _, e := s.DB.Exec("update config set v=? where k='profile'", legacy); e != nil {
		t.Fatal(e)
	}
	s.Close()
	st, e := Open(s.Root, true)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if st.Profile != (Profile{"legacy/1", 100000000, 12345, 5, 5555, 12}) {
		t.Fatal(st.Profile)
	}
	var got []byte
	if st.DB.QueryRow("select v from config where k='profile'").Scan(&got) != nil || !bytes.Equal(got, legacy) {
		t.Fatal("silent rewrite")
	}
	if _, e = st.StoragePolicy(Defaults(true), ""); e != Denied {
		t.Fatal("changed release family")
	}
	if _, e = priorProfile([]byte("{}")); e != Damaged {
		t.Fatal("inferred legacy")
	}
	if _, e = priorProfile([]byte("{\"version\":\"future/9\"}")); e != Damaged {
		t.Fatal("future")
	}
}

func TestProductionThresholds(t *testing.T) {
	q := int64(1024 * MiB)
	for _, pct := range []int64{80, 95, 100} {
		boundary := (q*pct + 99) / 100
		for _, d := range []int64{-1, 0, 1} {
			v := Footprint{Saved: boundary + d, Quota: q, Free: 3*q - boundary - d}
			names := map[int64][2]string{80: {"normal", "warning"}, 95: {"warning", "critical"}, 100: {"critical", "quota"}}
			expected := names[pct][1]
			if d < 0 {
				expected = names[pct][0]
			}
			if v.class() != expected {
				t.Fatal(v, expected)
			}
			if (v.Admit(Growth{Saved: 1}) == nil) != (v.Saved < q) {
				t.Fatal("one byte", v)
			}
		}
	}
	for _, d := range []int64{-1, 0, 1} {
		v := Footprint{Free: 512*MiB + d}
		if (v.Admit(Growth{}) == nil) != (d >= 0) || (v.Admit(Growth{Saved: 1}) == nil) != (d >= 1) {
			t.Fatal("floor", v)
		}
	}
}

func TestDisposableBoundariesAndPartialCleanup(t *testing.T) {
	s := setup(t)
	s.Profile = Defaults(true)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	s.Now = func() time.Time { return now }
	dir := func(d, n string) string { return filepath.Join(s.Root, d, n) }
	makeFile := func(d, name string, n int, age time.Duration) {
		t.Helper()
		file := dir(d, name)
		f, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		payload := bytes.Repeat([]byte{0x42}, MiB)
		for range n {
			if _, err := f.Write(payload); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 17 {
		makeFile("cache", fmt.Sprintf("cache-%02d", i), 1, time.Duration(17-i)*time.Minute)
	}
	for i := range 11 {
		makeFile("diagnostics", fmt.Sprintf("event-%02d", i), 1, time.Duration(11-i)*time.Minute)
	}
	if err := os.WriteFile(dir("staging", "transfer-secret-filename"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir("cache", "draft-outside-class"), []byte("hold"), 0600); err != nil {
		t.Fatal(err)
	}
	first, e := s.Clean("")
	if e != nil || len(first.Items) != 3 || first.ByClass["diagnostics"] != MiB || first.ByClass["cache"] != MiB || first.Removed != 0 {
		t.Fatal(e, first)
	}
	if strings.Contains(string(JSON(first)), "secret-filename") {
		t.Fatal("filename in preview")
	}
	// Simulate interruption just after reclaiming the oldest cache file.
	if err := os.Remove(dir("cache", "cache-00")); err != nil {
		t.Fatal(err)
	}
	if _, e = s.Clean(first.Digest); e != Conflict {
		t.Fatal("stale consent")
	}
	second, e := s.Clean("")
	if e != nil || len(second.Items) != 2 {
		t.Fatal(e, len(second.Items))
	}
	actual, e := s.Clean(second.Digest)
	if e != nil || actual.Removed != 2 || actual.Reclaimed != second.Recoverable || actual.Failures != 0 {
		t.Fatal(e, actual)
	}
	clean, e := s.Clean("")
	if e != nil || clean.Recoverable != 0 || len(clean.Protected) == 0 {
		t.Fatal(e, clean)
	}
	smaller := s.Profile
	smaller.Cache = 4 * MiB
	proposal, e := s.previewWith(smaller)
	if e != nil || proposal.ByClass["cache"] != 12*MiB {
		t.Fatal("lowered cache", e, proposal)
	}
	smaller.Cache = 0
	proposal, e = s.previewWith(smaller)
	if e != nil || proposal.ByClass["cache"] != 16*MiB {
		t.Fatal("disabled", e, proposal)
	}
	now = now.Add(6 * time.Hour)
	expired, e := s.Clean("")
	if e != nil || expired.ByClass["cache"] != 16*MiB || expired.ByClass["diagnostics"] != 0 {
		t.Fatal(e, expired)
	}
	if _, e = s.Clean(expired.Digest); e != nil {
		t.Fatal(e)
	}
	now = now.Add(66 * time.Hour)
	logs, e := s.Clean("")
	if e != nil || logs.ByClass["diagnostics"] != 10*MiB {
		t.Fatal(e, logs)
	}
	if _, e = s.Clean(logs.Digest); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(dir("cache", "draft-outside-class")); e != nil {
		t.Fatal("unclassified material removed")
	}
	if blob, e := s.Read("e2", false); e != nil || string(blob) != Text {
		t.Fatal(e)
	}
}
