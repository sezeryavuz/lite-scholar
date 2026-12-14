package library

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIntakeRecoveryAndSharing(t *testing.T) {
	s := setup(t)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	orphan := []byte("Synthetic content without a committed edition.")
	input := Input{Meta: Edition{Title: "Unfinished", Source: "test", Native: "1", Rights: ExampleRights()}, Text: orphan}
	if _, err := s.Import([]Input{input, {}}); err == nil {
		t.Fatal("invalid second record accepted")
	}
	if _, err := s.object(Hash(orphan)); err == nil {
		t.Fatal("rolled back bytes retained")
	}
	if entries, e := os.ReadDir(filepath.Join(s.Root, "staging")); e != nil || len(entries) > 0 {
		t.Fatal("active transfer", e)
	}
	var pending []string
	if _, e := s.put(orphan, &pending); e != nil {
		t.Fatal(e)
	}
	if e := s.markIntake(Hash([]byte(Text))); e != nil {
		t.Fatal(e)
	}
	root := s.Root
	s.Close()
	again, e := Open(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer again.Close()
	if _, e = again.object(Hash(orphan)); e == nil {
		t.Fatal("abandoned input retained")
	}
	if b, e := again.Read("e2", false); e != nil || string(b) != Text {
		t.Fatal("committed content removed", e)
	}
	if entries, e := os.ReadDir(filepath.Join(root, "staging")); e != nil || len(entries) != 0 {
		t.Fatal("staging", e)
	}
}

func TestEmergencyRecoveryJournal(t *testing.T) {
	s := setup(t)
	s.Profile = Defaults(true)
	if e := s.prepareRecovery(); e != nil {
		t.Fatal(e)
	}
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	u, err := s.Space()
	if err != nil || u.Recovery != recoverySize || u.Saved <= recoverySize {
		t.Fatal("no physical reserve", u, err)
	}
	s.Profile.Saved = u.Saved
	if _, err = s.Reserve(Growth{Saved: 1}); err != Capacity {
		t.Fatal("ordinary write spent recovery pad")
	}
	if err = s.Revoke("e2"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Space()
	if err != nil || v.Recovery != 0 || v.Pending != 0 || v.Saved >= u.Saved {
		t.Fatal(err, v)
	}
	if _, err = s.Read("e2", false); err != Denied {
		t.Fatal(err)
	}
	if _, err = s.Read("e1", false); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.Root, recoveryName), []byte("unclassified"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.prepareRecovery(); err != Damaged {
		t.Fatal("unknown pad")
	}
}

func TestUntrustedDirectories(t *testing.T) {
	for _, name := range []string{"objects", "cache", "staging", "diagnostics", "admission.sqlite", "library.sqlite-journal", "reconcile"} {
		t.Run(name, func(t *testing.T) {
			s := setup(t)
			s.Close()
			outside := t.TempDir()
			path := filepath.Join(s.Root, name)
			if _, e := os.Lstat(path); e == nil {
				if err := os.Rename(path, path+"-original"); err != nil {
					t.Fatal(err)
				}
			}
			if e := os.Symlink(outside, path); e != nil {
				t.Fatal(e)
			}
			reopened, e := Open(s.Root, false)
			if e == nil {
				reopened.Close()
				t.Fatal("linked installation entry")
			}
			if entries, e := os.ReadDir(outside); e != nil || len(entries) != 0 {
				t.Fatal("wrote through link")
			}
		})
	}
}

// Exercise allocated blocks, separately from the one-byte boundary vectors.
// This is deliberately opt-in and writes only in a private test directory.
func TestAllocatedQuota(t *testing.T) {
	if os.Getenv("LITE_STORAGE") != "1" {
		t.Skip("set LITE_STORAGE=1 on an isolated host with 4 GiB free")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	if Free(root) < 4096*MiB {
		t.Fatal("insufficient space for a measured run")
	}
	s, err := Open(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Example(); err != nil {
		t.Fatal(err)
	}
	before, err := s.Bundle(Export{Run: "s1", Audience: "local", Revision: s.Revision()})
	if err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(root, "staging", "draft-allocated")
	if err = os.WriteFile(scratch, []byte("disposable"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-7 * time.Hour)
	if err = os.Chtimes(scratch, old, old); err != nil {
		t.Fatal(err)
	}
	block := bytes.Repeat([]byte{0x56}, MiB)
	for _, step := range []struct {
		n    int64
		want string
	}{{818, "normal"}, {820, "warning"}, {972, "warning"}, {973, "critical"}, {1024, "quota"}} {
		now, e := s.Space()
		if e != nil {
			t.Fatal(e)
		}
		file, e := os.CreateTemp(root, "allocated-fixture-")
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = file.Close() })
		remaining := step.n*MiB - now.Saved
		for remaining > 0 {
			n := min(remaining, MiB)
			if err := writeBounded(file, root, block[:n]); err != nil {
				t.Fatal(err)
			}
			remaining -= n
		}
		if err = file.Sync(); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
		v, err := s.Space()
		if err != nil || v.Pressure != step.want {
			t.Fatal(err, v.Pressure, v.Saved, step.want)
		}
		t.Logf("allocated %d bytes, %s, protected capacity %d", v.Saved, v.Pressure, v.Recovery)
		release, err := s.Reserve(Growth{Saved: 1, Journal: 128 * MiB, Scratch: 256 * MiB, Migration: 1024 * MiB, Backup: 102 * MiB})
		if step.want == "quota" {
			if err != Capacity {
				t.Fatal("accepted beyond quota")
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			release()
		}
		if step.want == "critical" {
			if _, e := os.Stat(scratch); !os.IsNotExist(e) {
				t.Fatal("expired draft at 95 percent")
			}
		}
	}
	recheck, err := s.Bundle(before.Request)
	if err != nil {
		t.Fatal(err)
	}
	if hash, e := StreamDigest(recheck); e != nil || hash != Digest(before) {
		t.Fatal("export drift", e)
	}
	if e := s.Revoke("e2"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Read("e1", false); e != nil {
		t.Fatal("other saved version", e)
	}
	if _, e := s.Read("e2", false); e != Denied {
		t.Fatal("withdrawal", e)
	}
	if e := s.Check(); e != nil {
		t.Fatal(e)
	}
}
