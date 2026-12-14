// SPDX-License-Identifier: Apache-2.0
package library

import (
	"os"
	"syscall"
)

// SingleFile rejects aliases to mutable state. A second name for a database,
// object or receipt can outlive a withdrawal or share writes across libraries.
func SingleFile(info os.FileInfo) bool {
	if info == nil || !info.Mode().IsRegular() {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}

// Validate the actual descriptor and its pre-open identity. Keep non-regular
// entries out of the blocking read path even if a file changed since startup.
func openSingle(path string) (*os.File, error) {
	want, err := os.Lstat(path)
	if err != nil || !SingleFile(want) {
		return nil, Damaged
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, Damaged
	}
	return sameDescriptor(want, f)
}

func sameDescriptor(want os.FileInfo, f *os.File) (*os.File, error) {
	got, err := f.Stat()
	if err != nil || !SingleFile(want) || !SingleFile(got) || !os.SameFile(want, got) {
		f.Close()
		return nil, Damaged
	}
	return f, nil
}

// The descriptor is opened once after the writer lock. os.Root constrains
// relative object and intake paths even if a directory entry changes during
// a call. The component checks also reject links that stay inside the tree.
func (s *Store) plainDir(name string) bool {
	info, err := s.files.Lstat(name)
	return err == nil && info.IsDir()
}

func (s *Store) syncDir(name string) error {
	want, err := s.files.Lstat(name)
	if err != nil || !want.IsDir() {
		return Damaged
	}
	d, err := s.files.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Damaged
	}
	defer d.Close()
	got, err := d.Stat()
	if err != nil || !os.SameFile(want, got) {
		return Damaged
	}
	return d.Sync()
}

func (s *Store) localFile(name string) (*os.File, error) {
	want, err := s.files.Lstat(name)
	if err != nil || !SingleFile(want) {
		return nil, Damaged
	}
	f, err := s.files.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, Damaged
	}
	return sameDescriptor(want, f)
}

func (s *Store) objectPath(h string, create bool) (string, error) {
	const base = "objects/sha256"
	if len(h) != 64 || !s.plainDir("objects") || !s.plainDir(base) {
		return "", Damaged
	}
	dir := base + "/" + h[:2]
	name := dir + "/" + h
	if !inventoryName(name) {
		return "", Damaged
	}
	info, err := s.files.Lstat(dir)
	if create && os.IsNotExist(err) {
		if err = s.files.Mkdir(dir, 0700); err != nil {
			return "", Damaged
		}
		if err = s.syncDir(base); err != nil {
			return "", err
		}
		info, err = s.files.Lstat(dir)
	}
	if err != nil || !info.IsDir() {
		return "", Damaged
	}
	return name, nil
}

func (s *Store) openObject(h string) (*os.File, error) {
	path, err := s.objectPath(h, false)
	if err != nil {
		return nil, err
	}
	return s.localFile(path)
}

func (s *Store) discardObject(h string, uncommitted bool) error {
	path, err := s.objectPath(h, false)
	if err != nil {
		return err
	}
	info, err := s.files.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !SingleFile(info) {
		return Damaged
	}
	if uncommitted {
		// An uncommitted object must still match the intent. An explicit
		// rights withdrawal may also require removing a damaged local copy.
		if _, err = s.object(h); err != nil {
			return err
		}
	}
	if err = s.files.Remove(path); err != nil {
		return Damaged
	}
	return s.syncDir("objects/sha256/" + h[:2])
}
