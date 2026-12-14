// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func linkFixture(t *testing.T, name string) func() {
	t.Helper()
	alias := filepath.Join(t.TempDir(), "alias")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Link(name, alias); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		for _, path := range []string{name, alias} {
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, before) {
				t.Fatal("changed shared file", err)
			}
		}
		if err := os.Remove(alias); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSharedInstallationFiles(t *testing.T) {
	for _, name := range []string{"library.sqlite", "admission.sqlite", "writer.lock", "object", "staging/pending-record"} {
		t.Run(name, func(t *testing.T) {
			s := setup(t)
			if _, err := s.Example(); err != nil {
				t.Fatal(err)
			}
			testLedger(t, s.Root)
			s.Close()
			path := filepath.Join(s.Root, name)
			switch name {
			case "object":
				h := Hash([]byte(Text))
				path = filepath.Join(s.Root, "objects", "sha256", h[:2], h)
			case "staging/pending-record":
				if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			unlink := linkFixture(t, path)
			if st, err := Open(s.Root, false); err != Damaged {
				if st != nil {
					st.Close()
				}
				t.Fatal("shared installation", err)
			}
			unlink()
			if name == "staging/pending-record" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			st, err := Open(s.Root, false)
			if err != nil {
				t.Fatal(err)
			}
			st.Close()
		})
	}
}

func TestSharedObjectAndBackup(t *testing.T) {
	s := setup(t)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	testLedger(t, s.Root)
	h := Hash([]byte(Text))
	key := filepath.Join("objects", "sha256", h[:2], h)
	unlink := linkFixture(t, filepath.Join(s.Root, key))
	if _, err := s.Read("e2", false); err != Damaged {
		t.Fatal(err)
	}
	if err := s.Check(); err != Damaged {
		t.Fatal(err)
	}
	if _, err := s.Space(); err != Damaged {
		t.Fatal(err)
	}
	root := t.TempDir()
	saved := filepath.Join(root, "snapshot")
	if _, err := s.Backup(saved); err == nil {
		t.Fatal("aliased evidence saved")
	}
	unlink()
	digest, err := s.Backup(saved)
	if err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(root, "recovered")
	for _, key := range []string{"inventory.json", "admission.sqlite", "library.sqlite", key} {
		unlink = linkFixture(t, filepath.Join(saved, key))
		if err = Restore(saved, restored, digest, nil); err != Damaged {
			t.Fatal("shared inventory", err)
		}
		if _, err = os.Lstat(restored); !os.IsNotExist(err) {
			t.Fatal("partial restore")
		}
		unlink()
	}
	if err = Restore(saved, restored, digest, nil); err != nil {
		t.Fatal(err)
	}
}

func TestOpenedFileIdentity(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "original")
	if err := os.WriteFile(path, []byte("same content"), 0600); err != nil {
		t.Fatal(err)
	}
	want, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("same content"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sameDescriptor(want, f); err != Damaged {
		t.Fatal("accepted different descriptor")
	}
	if _, err = f.Stat(); err == nil {
		t.Fatal("descriptor still open")
	}
	if _, err = openSingle(root); err != Damaged {
		t.Fatal("directory accepted")
	}
	if err = os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	if _, err = openSingle(path + "-link"); err != Damaged {
		t.Fatal("link accepted")
	}
}
