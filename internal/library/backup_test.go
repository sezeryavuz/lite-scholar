package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecovery(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(s.Root, "admission.sqlite"), []byte("test ledger sentinel"), 0600); e != nil {
		t.Fatal(e)
	}
	original, e := s.Bundle(Export{"s1", "local", s.Revision(), Capture})
	if e != nil {
		t.Fatal(e)
	}
	scratch := t.TempDir()
	backup := filepath.Join(scratch, "snapshot")
	digest, e := s.Backup(backup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(backup, "cache")); !os.IsNotExist(e) {
		t.Fatal("cache in backup")
	}
	if e = Restore(backup, s.Root, digest, nil); e == nil {
		t.Fatal("restore over live directory")
	}
	for i, name := range []string{"round1", "round2", "round3", "withdrawn"} {
		root := filepath.Join(scratch, name)
		var revoked []string
		if i == 3 {
			revoked = []string{"e2"}
		}
		if e = Restore(backup, root, digest, revoked); e != nil {
			t.Fatal(e)
		}
		restored, e := Open(root, false)
		if e != nil {
			t.Fatal(e)
		}
		b, e := restored.Bundle(original.Request)
		if e != nil {
			t.Fatal(e)
		}
		if i < 3 && Digest(b) != Digest(original) {
			t.Fatal("drift")
		}
		if i == 3 {
			if _, e := restored.Read("e2", false); e != Denied {
				t.Fatal(e)
			}
		}
		restored.Close()
	}
	if e = os.WriteFile(filepath.Join(backup, "library.sqlite"), []byte("damage"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = Restore(backup, filepath.Join(scratch, "corrupt"), digest, nil); e == nil {
		t.Fatal("corrupt restore accepted")
	}
}
func TestNewerSchema(t *testing.T) {
	s := setup(t)
	if _, e := s.DB.Exec("pragma user_version=999"); e != nil {
		t.Fatal(e)
	}
	s.Close()
	if st, e := Open(s.Root, false); e == nil {
		st.Close()
		t.Fatal("newer schema")
	}
}
