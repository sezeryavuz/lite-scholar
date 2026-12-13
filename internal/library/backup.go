package library

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

type Inventory struct {
	Version string
	Created string
	Files   map[string]string
}

func inventoryName(path string) bool {
	if path == "library.sqlite" || path == "admission.sqlite" {
		return true
	}
	parts := strings.Split(path, "/")
	return len(parts) == 4 && parts[0] == "objects" && parts[1] == "sha256" && len(parts[3]) == 64 && parts[2] == parts[3][:2] && strings.Trim(parts[3], "0123456789abcdef") == ""
}

// A stopped ledger must be readable without replaying a journal or making
// any reservations. Check it separately from the main research database.
func checkAdmission(root string) error {
	u := url.URL{Scheme: "file", Path: filepath.Join(root, "admission.sqlite")}
	db, e := sql.Open("sqlite3", u.String()+"?mode=ro&_query_only=on&_trusted_schema=off")
	if e != nil {
		return Damaged
	}
	defer db.Close()
	var integrity string
	var records int
	if db.QueryRow("pragma integrity_check").Scan(&integrity) != nil || integrity != "ok" ||
		db.QueryRow("pragma foreign_key_check").Scan() != sql.ErrNoRows ||
		db.QueryRow("select count(*) from ledger where id=1 and json_valid(cast(body as text)) and json_type(cast(body as text),'$.Limits')='object'").Scan(&records) != nil || records != 1 ||
		db.QueryRow("select count(*) from receipts where status not in ('reserved','closed')").Scan(&records) != nil || records != 0 {
		return Damaged
	}
	return nil
}

func writeManifest(path string, data []byte) error {
	if Free(filepath.Dir(path)) < int64(len(data))+512*MiB+65536 {
		return Capacity
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	return e
}

func commitDirectory(stage, dst string) error {
	if Free(stage) < 512*MiB {
		return Capacity
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		return Conflict
	}
	if err := flushDir(stage); err != nil {
		return err
	}
	if err := os.Rename(stage, dst); err != nil {
		return err
	}
	return flushDir(filepath.Dir(dst))
}

func readInventory(root, expected string) (Inventory, error) {
	var inv Inventory
	path := filepath.Join(root, "inventory.json")
	fi, e := os.Lstat(path)
	if e != nil || !fi.Mode().IsRegular() || fi.Size() > 16*MiB || len(expected) != 64 {
		return inv, Damaged
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return inv, Damaged
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 16*MiB+1))
	if e != nil || len(data) > 16*MiB || Hash(data) != expected || Decode(data, &inv) != nil || inv.Version != "backup/1" ||
		inv.Files["library.sqlite"] == "" || inv.Files["admission.sqlite"] == "" || Digest(inv) != expected {
		return inv, Damaged
	}
	return inv, nil
}

func copyFile(root, path, dest string) (string, error) {
	if !inventoryName(path) {
		return "", Invalid
	}
	source := filepath.Join(root, path)
	target := filepath.Join(dest, path)
	if real, e := filepath.EvalSymlinks(source); e != nil || real != source {
		return "", Damaged
	}
	in, e := os.OpenFile(source, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return "", e
	}
	defer in.Close()
	fi, e := in.Stat()
	if e != nil || !fi.Mode().IsRegular() || fi.Size() < 0 || (strings.HasPrefix(path, "objects/") && fi.Size() > 25*MiB) {
		return "", Damaged
	}
	if Free(dest)-fi.Size() < 512*MiB+65536 {
		return "", Capacity
	}
	if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		return "", e
	}
	out, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	h := sha256.New()
	written, e := io.CopyN(io.MultiWriter(out, h), in, fi.Size())
	if e == nil && written != fi.Size() {
		e = Damaged
	}
	if e == nil && Free(dest) < 512*MiB {
		e = Capacity
	}
	if e == nil {
		e = out.Sync()
	}
	if err := out.Close(); e == nil {
		e = err
	}
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", h.Sum(nil)), flushDir(filepath.Dir(target))
}
func newDir(path string) (string, error) {
	dest, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	if path == "" {
		return "", Invalid
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return "", Conflict
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(dest))
	if e != nil {
		return "", e
	}
	return filepath.Join(parent, filepath.Base(dest)), nil
}

// Backup is an offline operation under the installation writer lock. No
// HTTP server or broker may be running. Both SQLite files use delete journals.
func (s *Store) Backup(dest string) (string, error) {
	if e := s.Check(); e != nil {
		return "", e
	}
	dst, e := newDir(dest)
	if e != nil {
		return "", e
	}
	root, e := filepath.EvalSymlinks(s.Root)
	if e != nil {
		return "", e
	}
	if strings.HasPrefix(dst, root+"/") {
		return "", Invalid
	}
	v, e := s.Space()
	if e != nil || v.Pending != 0 || Free(filepath.Dir(dst))-v.Saved < 512*MiB {
		return "", Capacity
	}
	stage, e := os.MkdirTemp(filepath.Dir(dst), ".backup-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	inventory := Inventory{"backup/1", s.Time(), map[string]string{}}
	for _, path := range []string{"library.sqlite", "admission.sqlite"} {
		if _, e = os.Lstat(filepath.Join(root, path+"-journal")); !os.IsNotExist(e) {
			return "", Conflict
		}
		if inventory.Files[path], e = copyFile(root, path, stage); e != nil {
			return "", e
		}
	}
	if e = checkAdmission(stage); e != nil {
		return "", e
	}
	rows, e := s.DB.Query("select meta from edition where id not in (select id from revoked)")
	if e != nil {
		return "", e
	}
	defer rows.Close()
	for rows.Next() {
		var m Edition
		var b []byte
		if rows.Scan(&b) != nil || Decode(b, &m) != nil {
			return "", Damaged
		}
		for _, h := range []string{m.Hash, m.Original} {
			if h == "" {
				continue
			}
			key := "objects/sha256/" + h[:2] + "/" + h
			if inventory.Files[key] != "" {
				continue
			}
			got, e := copyFile(root, key, stage)
			if e != nil {
				return "", e
			}
			if got != h {
				return "", Damaged
			}
			inventory.Files[key] = h
		}
	}
	if rows.Err() != nil {
		return "", rows.Err()
	}
	data := Canonical(inventory)
	if len(data) > 16*MiB {
		return "", Capacity
	}
	if e = writeManifest(filepath.Join(stage, "inventory.json"), data); e != nil {
		return "", e
	}
	if e = commitDirectory(stage, dst); e != nil {
		return "", e
	}
	return Hash(data), nil
}

// Restore only writes a new directory, preserves the old one, and requires a
// separately retained inventory digest. Never trust arbitrary SQLite uploads.
func Restore(source, dest, expected string, revoked []string) error {
	root, e := filepath.EvalSymlinks(source)
	if e != nil {
		return e
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return e
	}
	dst, e := newDir(dest)
	if e != nil {
		return e
	}
	if strings.HasPrefix(dst, root+"/") {
		return Invalid
	}
	inv, e := readInventory(root, expected)
	if e != nil {
		return e
	}
	stage, e := os.MkdirTemp(filepath.Dir(dst), ".restore-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	var names []string
	for k := range inv.Files {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if !inventoryName(k) {
			return Damaged
		}
		fi, e := os.Lstat(filepath.Join(root, k))
		if e != nil || !fi.Mode().IsRegular() {
			return Damaged
		}
		if Free(stage)-fi.Size() < 512*MiB {
			return Capacity
		}
		h, e := copyFile(root, k, stage)
		if e == Capacity {
			return e
		}
		if e != nil || h != inv.Files[k] {
			return Damaged
		}
	}
	if e = checkAdmission(stage); e != nil {
		return e
	}
	st, e := Open(stage, false)
	if e != nil {
		return e
	}
	defer st.Close()
	for _, id := range revoked {
		if e = st.Revoke(id); e != nil {
			return e
		}
	}
	if e = st.interruptSchedules(true); e != nil {
		return e
	}
	if e = st.Expire(); e != nil {
		return e
	}
	if _, e = st.DB.Exec("update exports set expires=0"); e != nil {
		return e
	}
	if e = st.Check(); e != nil {
		return e
	}
	if e = writeManifest(filepath.Join(stage, "reconcile"), []byte(time.Now().UTC().Add(48*time.Hour).Format(time.RFC3339))); e != nil {
		return e
	}
	return commitDirectory(stage, dst)
}
