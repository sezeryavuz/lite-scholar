// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var pairFailed = errors.New("could not save both files, check the private directory and choose two unused names")
var pairUncertain = errors.New("incomplete save, inspect the output directory before using any files")

// Prepare two complete private files on the destination filesystem. An
// exclusive link publishes each name without replacing an existing entry.
// A crash can still separate these two operations. Require the digest check
// before using a pair, including one recovered after interruption.
func writePair(name string, body, sidecar []byte) error {
	root, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return pairFailed
	}
	defer root.Close()
	return publishPair(root, filepath.Base(name), body, sidecar, root.Link)
}

func publishPair(root *os.Root, base string, body, sidecar []byte, link func(string, string) error) (err error) {
	names := [2]string{base, base + ".json"}
	for _, name := range names {
		if _, e := root.Lstat(name); !errors.Is(e, os.ErrNotExist) {
			return pairFailed
		}
	}
	var temp [2]string
	var identities [2]os.FileInfo
	owned := func(name string, i int) bool {
		info, e := root.Lstat(name)
		return e == nil && identities[i] != nil && os.SameFile(info, identities[i])
	}
	for i, data := range [2][]byte{body, sidecar} {
		temp[i] = "." + library.ID("lite-scholar")
		f, e := root.OpenFile(temp[i], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return pairFailed
		}
		defer func() {
			if !owned(temp[i], i) || root.Remove(temp[i]) != nil {
				err = pairUncertain
			}
		}()
		if identities[i], e = f.Stat(); e == nil {
			_, e = f.Write(data)
		}
		if e == nil {
			e = f.Sync()
		}
		if closeErr := f.Close(); e != nil || closeErr != nil {
			return pairFailed
		}
	}
	if link(temp[0], names[0]) != nil {
		return pairFailed
	}
	if link(temp[1], names[1]) != nil {
		// Keep the first inode pinned until this check is complete.
		if !owned(names[0], 0) || root.Remove(names[0]) != nil {
			return pairUncertain
		}
		return pairFailed
	}
	if !owned(names[0], 0) || !owned(names[1], 1) {
		return pairUncertain
	}
	return nil
}
