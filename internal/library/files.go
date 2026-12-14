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
