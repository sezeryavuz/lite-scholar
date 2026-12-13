package library

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
func copyFile(root, path, dest string) (string, error) {
	if !inventoryName(path) {
		return "", Invalid
	}
	source := filepath.Join(root, path)
	target := filepath.Join(dest, path)
	if real, e := filepath.EvalSymlinks(source); e != nil || real != source {
		return "", Damaged
	}
	in, e := os.Open(source)
	if e != nil {
		return "", e
	}
	defer in.Close()
	if fi, e := in.Stat(); e != nil || !fi.Mode().IsRegular() {
		return "", Damaged
	}
	if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		return "", e
	}
	out, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	h := sha256.New()
	_, e = io.Copy(io.MultiWriter(out, h), in)
	if e == nil {
		e = out.Sync()
	}
	if err := out.Close(); e == nil {
		e = err
	}
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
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
	if e != nil || Free(filepath.Dir(dst))-v.Saved < 512*MiB {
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
			if e != nil || got != h {
				return "", Damaged
			}
			inventory.Files[key] = h
		}
	}
	if rows.Err() != nil {
		return "", rows.Err()
	}
	data := Canonical(inventory)
	if e = os.WriteFile(filepath.Join(stage, "inventory.json"), data, 0600); e != nil {
		return "", e
	}
	if e = os.Rename(stage, dst); e != nil {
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
	data, e := os.ReadFile(filepath.Join(root, "inventory.json"))
	if e != nil || len(data) > 16*MiB || Hash(data) != expected {
		return Damaged
	}
	var inv Inventory
	if Decode(data, &inv) != nil || inv.Version != "backup/1" || inv.Files["library.sqlite"] == "" || inv.Files["admission.sqlite"] == "" {
		return Damaged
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
		fi, e := os.Stat(filepath.Join(root, k))
		if e != nil || Free(stage)-fi.Size() < 512*MiB {
			return Capacity
		}
		h, e := copyFile(root, k, stage)
		if e != nil || h != inv.Files[k] {
			return Damaged
		}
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
	if e = os.WriteFile(filepath.Join(stage, "reconcile"), []byte(time.Now().UTC().Add(48*time.Hour).Format(time.RFC3339)), 0600); e != nil {
		return e
	}
	return os.Rename(stage, dst)
}
