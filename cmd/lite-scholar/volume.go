// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var lostVolume = errors.New("data volume changed or unavailable, stop and verify before restarting")

// Match a single writable mount, including both the VFS and superblock
// options. A second mount over the original path requires an operator check.
func mountIdentity(data []byte, root string) (string, error) {
	id := ""
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[4] != root {
			continue
		}
		split := slices.Index(f, "-")
		if split < 6 || split+3 >= len(f) || id != "" {
			return "", lostVolume
		}
		if _, err := strconv.ParseUint(f[0], 10, 64); err != nil {
			return "", lostVolume
		}
		for _, opts := range []string{f[5], f[split+3]} {
			flags := strings.Split(opts, ",")
			if !slices.Contains(flags, "rw") || slices.Contains(flags, "ro") {
				return "", lostVolume
			}
		}
		id = f[0] + "/" + f[2]
	}
	if id == "" {
		return "", lostVolume
	}
	return id, nil
}

func volumeIdentity(root, expected, infoPath string) (string, error) {
	if expected == "" || len(expected) > 100 || strings.TrimSpace(expected) != expected {
		return "", lostVolume
	}
	stat, err := os.Lstat(root)
	if err != nil || !stat.IsDir() || stat.Mode().Perm()&0077 != 0 {
		return "", lostVolume
	}
	mount, err := os.ReadFile(infoPath)
	if err != nil {
		return "", lostVolume
	}
	id, err := mountIdentity(mount, root)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(filepath.Join(root, ".volume-id"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", lostVolume
	}
	defer file.Close()
	marker, err := file.Stat()
	if err != nil || !library.SingleFile(marker) || marker.Size() > 128 {
		return "", lostVolume
	}
	value, err := io.ReadAll(io.LimitReader(file, 129))
	if err != nil || len(value) > 128 || strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r") != expected {
		return "", lostVolume
	}
	return id, nil
}

// Pin the mounted filesystem and file identities at startup. Once a
// discrepancy is seen, restoring the marker alone cannot revive the session.
func volumeGuard(root, expected, infoPath string) (func() bool, error) {
	return guardAt(root, root, expected, infoPath)
}
func guardAt(root, study, expected, infoPath string) (func() bool, error) {
	id, err := volumeIdentity(root, expected, infoPath)
	if err != nil {
		return nil, err
	}
	pinned := map[string]os.FileInfo{}
	for _, name := range []string{".", ".volume-id", "writer.lock", "library.sqlite", "admission.sqlite", "objects", "objects/sha256", "cache", "diagnostics", "staging"} {
		path := filepath.Join(study, name)
		if name == ".volume-id" {
			path = filepath.Join(root, name)
		}
		fi, err := os.Lstat(path)
		dir := name == "." || name == "objects" || name == "objects/sha256" || name == "cache" || name == "diagnostics" || name == "staging"
		if err != nil || dir && !fi.IsDir() || !dir && !library.SingleFile(fi) {
			return nil, lostVolume
		}
		pinned[path] = fi
	}
	var lost atomic.Bool
	return func() bool {
		if lost.Load() {
			return false
		}
		now, err := volumeIdentity(root, expected, infoPath)
		if err != nil || id != now {
			lost.Store(true)
			return false
		}
		for path, original := range pinned {
			current, err := os.Lstat(path)
			if err != nil || !os.SameFile(original, current) || !original.IsDir() && !library.SingleFile(current) {
				lost.Store(true)
				return false
			}
		}
		return !lost.Load()
	}, nil
}
