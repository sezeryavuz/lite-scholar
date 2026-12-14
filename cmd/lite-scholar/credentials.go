// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// The unit manager owns encryption and rotation. Never consult an arbitrary
// directory or a provider environment variable. Only accept a dedicated
// read-only, unswappable mount. A weaker host retains the session-only UI.
func protectedMount(path string, info []byte) bool {
	if filepath.Dir(path) != "/run/credentials" || filepath.Clean(path) != path || !strings.HasSuffix(path, ".service") {
		return false
	}
	count := 0
	for _, line := range strings.Split(string(info), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[4] != path {
			continue
		}
		count++
		i := slices.Index(f, "-")
		if i < 6 || len(f) <= i+3 || f[i+1] != "ramfs" {
			return false
		}
		opts := strings.Split(f[5], ",")
		for _, v := range []string{"ro", "nosuid", "nodev", "noexec"} {
			if !slices.Contains(opts, v) {
				return false
			}
		}
	}
	return count == 1
}

func runtimeInput(libraryID, providerID string) ([]byte, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if os.Geteuid() == 0 || !safeComponent.MatchString(libraryID) || !safeComponent.MatchString(providerID) {
		return nil, library.Denied
	}
	path, err := filepath.EvalSymlinks(dir)
	if err != nil || path != dir {
		return nil, library.Denied
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil || !protectedMount(dir, data) {
		return nil, library.Denied
	}
	f, err := os.OpenFile(filepath.Join(dir, libraryID+"."+providerID), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, library.Denied
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !library.SingleFile(info) || info.Mode().Perm() != 0400 || info.Size() < 1 || info.Size() > 193 {
		return nil, library.Denied
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() {
		return nil, library.Denied
	}
	b, err := io.ReadAll(io.LimitReader(f, 194))
	if err != nil || int64(len(b)) != info.Size() {
		clear(b)
		return nil, library.Denied
	}
	return bytes.TrimSuffix(b, []byte("\n")), nil
}
