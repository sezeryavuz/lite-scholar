package library

import (
	"bytes"
	"io"
	"os"
	"strings"
	"syscall"
)

func (s *Store) marker(h string) []byte {
	return []byte(Digest([]string{"intake/1", s.Library, h}) + "\n")
}

// Write intent before installing any new bytes. Reopening compares the
// durable database state with these narrow records after SQLite recovery.
func (s *Store) markIntake(h string) error {
	if len(h) != 64 || !inventoryName("objects/sha256/"+h[:2]+"/"+h) || !s.plainDir("staging") {
		return Damaged
	}
	path := "staging/pending-" + h
	f, e := s.files.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(s.marker(h)); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		_ = s.files.Remove(path)
		return Damaged
	}
	return s.syncDir("staging")
}

func (s *Store) resolveIntake(h string) error {
	if len(h) != 64 || !inventoryName("objects/sha256/"+h[:2]+"/"+h) {
		return Damaged
	}
	if !s.plainDir("staging") {
		return Damaged
	}
	path := "staging/pending-" + h
	f, e := s.localFile(path)
	if e != nil {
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
		if err := s.discardObject(h, true); err != nil {
			return err
		}
	}
	return s.files.Remove(path)
}

func (s *Store) recoverIntake() error {
	if !s.plainDir("staging") {
		return Damaged
	}
	dir, err := s.files.Open("staging")
	if err != nil {
		return Damaged
	}
	defer dir.Close()
	list, err := dir.ReadDir(-1)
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
		return dir.Sync()
	}
	return nil
}
