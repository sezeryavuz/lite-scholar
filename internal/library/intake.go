package library

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func (s *Store) marker(h string) []byte {
	return []byte(Digest([]string{"intake/1", s.Library, h}) + "\n")
}

// Write intent before installing any new bytes. Reopening compares the
// durable database state with these narrow records after SQLite recovery.
func (s *Store) markIntake(h string) error {
	path := filepath.Join(s.Root, "staging", "pending-"+h)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(s.marker(h)); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		_ = os.Remove(path)
		return Damaged
	}
	return flushDir(filepath.Dir(path))
}

func (s *Store) resolveIntake(h string) error {
	if len(h) != 64 || !inventoryName("objects/sha256/"+h[:2]+"/"+h) {
		return Damaged
	}
	path := filepath.Join(s.Root, "staging", "pending-"+h)
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return Damaged
	}
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		f.Close()
		return Damaged
	}
	data, e := io.ReadAll(io.LimitReader(f, 66))
	f.Close()
	if e != nil || !bytes.Equal(data, s.marker(h)) {
		return Damaged
	}
	var refs int
	if err := s.DB.QueryRow(`select count(*) from edition where id not in(select id from revoked) and
 (json_extract(cast(meta as text),'$.sha256')=? or json_extract(cast(meta as text),'$.original')=?)`, h, h).Scan(&refs); err != nil {
		return err
	}
	if refs == 0 {
		object := filepath.Join(s.Root, "objects/sha256", h[:2], h)
		if _, err := os.Lstat(object); err == nil {
			if _, e = s.object(h); e != nil {
				return e
			}
			if e = os.Remove(object); e != nil {
				return e
			}
			if e = flushDir(filepath.Dir(object)); e != nil {
				return e
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return os.Remove(path)
}

func (s *Store) recoverIntake() error {
	stage := filepath.Join(s.Root, "staging")
	list, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, v := range list {
		if h, ok := strings.CutPrefix(v.Name(), "pending-"); ok {
			if !v.Type().IsRegular() {
				return Damaged
			}
			if err = s.resolveIntake(h); err != nil {
				return err
			}
		}
	}
	if len(list) > 0 {
		return flushDir(stage)
	}
	return nil
}
