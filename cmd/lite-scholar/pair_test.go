// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func TestPublishPair(t *testing.T) {
	const file = "example.ris"
	for _, which := range []string{"main", "companion", "symlink", "race", "replacement", "unsupported"} {
		t.Run(which, func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			place := func(name string) {
				if e := root.WriteFile(name, []byte("existing"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			expected := file
			switch which {
			case "main":
				place(file)
			case "companion":
				expected = file + ".json"
				place(expected)
			case "race":
				expected = file + ".json"
			case "symlink":
				if e := root.Symlink("still-missing", file); e != nil {
					t.Fatal(e)
				}
			}
			e := publishPair(root, file, []byte("new"), []byte("details"), func(from, to string) error {
				if which == "unsupported" {
					return os.ErrPermission
				}
				if to == file+".json" {
					if which == "race" {
						place(to)
					}
					if which == "replacement" {
						if e := root.Remove(file); e != nil {
							t.Fatal(e)
						}
						place(file)
						return os.ErrPermission
					}
				}
				return root.Link(from, to)
			})
			if !errors.Is(e, pairFailed) && !(which == "replacement" && errors.Is(e, pairUncertain)) {
				t.Fatal(e)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if which == "unsupported" {
				if len(entries) != 0 {
					t.Fatal("incomplete cleanup")
				}
				return
			}
			if len(entries) != 1 || entries[0].Name() != expected {
				t.Fatal("unpaired output")
			}
			if which == "symlink" {
				if dest, err := root.Readlink(file); err != nil || dest != "still-missing" {
					t.Error("link replaced")
				}
			} else if b, e := root.ReadFile(expected); e != nil || string(b) != "existing" {
				t.Error("existing file modified")
			}
		})
	}
}
func TestConcurrentPairs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "kayıt.ris")
	var wg sync.WaitGroup
	won := make(chan string, 16)
	for i := range 16 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			if err := writePair(file, []byte("main-"+id), []byte("meta-"+id)); err == nil {
				won <- id
			} else if !errors.Is(err, pairFailed) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(won) != 1 {
		t.Fatalf("%d successes", len(won))
	}
	id := <-won
	for name, want := range map[string]string{file: "main-" + id, file + ".json": "meta-" + id} {
		b, e := os.ReadFile(name)
		if e != nil || string(b) != want {
			t.Fatal("pair mismatch")
		}
		if st, e := os.Stat(name); e != nil || st.Mode().Perm() != 0600 {
			t.Fatal("permissions")
		}
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 2 {
		t.Fatal("left files")
	}
}

func TestReplacedNames(t *testing.T) {
	for _, temporary := range []bool{false, true} {
		dir := t.TempDir()
		r, e := os.OpenRoot(dir)
		if e != nil {
			t.Fatal(e)
		}
		replacement := ""
		err := publishPair(r, "file", []byte("input"), []byte("details"), func(from, to string) error {
			if err := r.Link(from, to); err != nil {
				return err
			}
			if to == "file" {
				replacement = to
				if temporary {
					replacement = from
				}
				if e := r.Remove(replacement); e != nil {
					t.Fatal(e)
				}
				if e := r.WriteFile(replacement, []byte("unrelated"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			return nil
		})
		if !errors.Is(err, pairUncertain) {
			t.Fatal("unreported substitution", err)
		}
		if b, e := r.ReadFile(replacement); e != nil || string(b) != "unrelated" {
			t.Fatal("replacement lost")
		}
		r.Close()
	}
}
