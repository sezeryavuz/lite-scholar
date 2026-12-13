package library

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// Emergency capacity is real allocated storage, included in saved usage.
// Only a withdrawal may release it. SQLite still writes its own transaction
// journal. We never fabricate, truncate or delete SQLite's journal.
const recoverySize int64 = 8 * MiB
const recoveryName = "recovery.pad"

func (s *Store) validatePad() (os.FileInfo, error) {
	name := filepath.Join(s.Root, recoveryName)
	info, e := os.Lstat(name)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() != recoverySize || info.Mode().Perm()&0077 != 0 {
		return nil, Damaged
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 || int(stat.Uid) != os.Geteuid() {
		return nil, Damaged
	}
	f, e := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return nil, Damaged
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	zeros := make([]byte, len(buf))
	for i := int64(0); i < recoverySize; i += int64(len(buf)) {
		if _, e := io.ReadFull(f, buf); e != nil || !bytes.Equal(buf, zeros) {
			return nil, Damaged
		}
	}
	if current, e := f.Stat(); e != nil || !os.SameFile(info, current) {
		return nil, Damaged
	}
	return info, nil
}

func (s *Store) prepareRecovery() error {
	if s.Profile.Version != "hosted-small/1" {
		return nil
	}
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	if info, err := s.validatePad(); err != nil || info != nil {
		return err
	}
	usage, err := s.measure()
	if err != nil {
		return err
	}
	// A restored or oversized installation can still be read and exported.
	// Never evict saved materials to rebuild headroom.
	if usage.Admit(Growth{Saved: recoverySize}) != nil {
		return nil
	}
	f, e := os.CreateTemp(filepath.Join(s.Root, "staging"), "intake-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	block := make([]byte, 64<<10)
	for i := int64(0); i < recoverySize; i += int64(len(block)) {
		if Free(s.Root)-int64(len(block)) < 512*MiB {
			f.Close()
			return Capacity
		}
		if _, err = f.Write(block); err != nil {
			f.Close()
			return err
		}
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	dest := filepath.Join(s.Root, recoveryName)
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return Damaged
	}
	if err = os.Rename(f.Name(), dest); err != nil {
		return err
	}
	return flushDir(s.Root)
}

func flushDir(path string) error {
	dir, e := os.Open(path)
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Store) reserveWithdrawal() (func(), error) {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	usage, e := s.measure()
	if e != nil {
		return nil, e
	}
	fi, e := os.Lstat(filepath.Join(s.Root, "library.sqlite"))
	if e != nil || !fi.Mode().IsRegular() || fi.Size() > 1<<50 {
		return nil, Damaged
	}
	journal := 2*fi.Size() + MiB
	room := usage.Free - usage.Pending - 512*MiB
	if usage.Recovery > 0 && s.Profile.Version == "hosted-small/1" && (room < journal || usage.QuotaHeadroom < MiB) {
		info, err := s.validatePad()
		if err != nil || info == nil {
			return nil, Damaged
		}
		if room+allocated(info) < journal {
			return nil, Capacity
		}
		if err = os.Remove(filepath.Join(s.Root, recoveryName)); err != nil {
			return nil, err
		}
		if err = flushDir(s.Root); err != nil {
			return nil, err
		}
		room = Free(s.Root) - usage.Pending - 512*MiB
	}
	if room < journal {
		return nil, Capacity
	}
	// An explicit withdrawal may need space even when ordinary saved growth
	// is suspended. Never spend the protected disk floor.
	return s.reserveLocked(Growth{Journal: journal}, journal), nil
}

func (s *Store) capacityBeforeCommit(g Growth) error {
	if s.Profile.Saved == 0 {
		return nil
	}
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	now, e := s.measure()
	if e != nil {
		return e
	}
	total, e := g.total()
	if e != nil || now.Saved-g.Saved > now.Quota || now.Free-(now.Pending-total) < 512*MiB {
		return Capacity
	}
	return nil
}

// Recheck the actual filesystem during intake. A lease cannot assume that
// another writer on the volume has held its own usage constant.
func writeBounded(f *os.File, root string, b []byte) error {
	for len(b) > 0 {
		n := min(256<<10, len(b))
		if Free(root)-int64(n) < 512*MiB {
			return Capacity
		}
		wrote, e := f.Write(b[:n])
		if e != nil {
			return e
		}
		if wrote != n {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
