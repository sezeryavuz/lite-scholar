package library

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func testLedger(t *testing.T, root string) {
	t.Helper()
	u := url.URL{Scheme: "file", Path: filepath.Join(root, "admission.sqlite")}
	db, e := sql.Open("sqlite3", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec(`create table ledger(id integer primary key,body blob);
 create table receipts(id text primary key, at integer, host text, bytes integer, units integer, status text);
 insert into ledger values(1,'{"Limits":{}}');`); e != nil {
		t.Fatal(e)
	}
}

func TestRecovery(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	testLedger(t, s.Root)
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

func TestUntrustedInventory(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	testLedger(t, s.Root)
	root := t.TempDir()
	dst := filepath.Join(root, "backup")
	release, e := s.Reserve(Growth{Staging: 4096})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Backup(dst); e == nil {
		t.Fatal("in-flight write")
	}
	release()
	id, e := s.Backup(dst)
	if e != nil {
		t.Fatal(e)
	}
	if e = Restore(dst, filepath.Join(dst, "inside"), id, nil); e == nil {
		t.Fatal("restore inside backup")
	}
	manifest := filepath.Join(dst, "inventory.json")
	data, e := os.ReadFile(manifest)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(manifest, filepath.Join(root, "outside")); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(filepath.Join(root, "outside"), manifest); e != nil {
		t.Fatal(e)
	}
	reject := func() {
		t.Helper()
		dest := filepath.Join(root, "denied")
		if e := Restore(dst, dest, id, nil); e != Damaged {
			t.Fatal("malformed inventory accepted", e)
		}
		if _, e := os.Stat(dest); !os.IsNotExist(e) {
			t.Fatal("unexpected final directory")
		}
	}
	reject()
	if e = os.Remove(manifest); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(manifest, data, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Truncate(manifest, 16*MiB+1); e != nil {
		t.Fatal(e)
	}
	reject()
	if e = os.WriteFile(filepath.Join(s.Root, "admission.sqlite"), []byte("damaged"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Backup(filepath.Join(root, "missing-ledger")); e != Damaged {
		t.Fatal("damaged ledger accepted", e)
	}
}
