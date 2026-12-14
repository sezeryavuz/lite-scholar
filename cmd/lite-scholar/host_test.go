// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMountIdentity(t *testing.T) {
	const good = "71 19 0:105 / /data rw,noexec - tmpfs tmpfs rw,size=4194304k"
	if id, e := mountIdentity([]byte(good), "/data"); e != nil || id != "71/0:105" {
		t.Fatal(id, e)
	}
	for _, bad := range []string{good + "\n" + good, "", "71 19 0:105 / /data rw", strings.ReplaceAll(good, "rw,", "ro,"), strings.Replace(good, "rw,", "rwbackup,", 1), strings.Replace(good, "rw,", "ro,rw,", 1), strings.Replace(good, "/data", "/data-old", 1), strings.Replace(good, "rw,size", "ro,size", 1)} {
		if _, e := mountIdentity([]byte(bad), "/data"); e == nil {
			t.Fatal("unverified identity")
		}
	}
}
func TestUntrustedBootstrap(t *testing.T) {
	value := strings.Repeat("x", 32)
	for _, ok := range []string{value, value + "\n", value + "\r\n", strings.Repeat("x", 128) + "\n"} {
		if v, e := readCode(strings.NewReader(ok)); e != nil || len(v) != len(strings.TrimSpace(ok)) {
			t.Fatal("valid runtime input")
		}
	}
	for _, bad := range []string{"", value[:31], value + "\nnext", value + "\x00", value + "\t", strings.Repeat("x", 129), value + strings.Repeat(" ", 98) + "tail"} {
		if v, e := readCode(strings.NewReader(bad)); e == nil || v != "" || strings.Contains(e.Error(), value) {
			t.Fatal("unverified runtime input")
		}
	}
}
func TestVolumeGuardLatchesAfterChange(t *testing.T) {
	for _, item := range []string{"mount", "marker", "linked marker", "linked database", "directory", ".volume-id", "library.sqlite", "admission.sqlite", "writer.lock", "objects", "objects/sha256", "staging", "cache", "diagnostics"} {
		t.Run(item, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "volume")
			for _, name := range []string{"objects/sha256", "staging", "cache", "diagnostics"} {
				if os.MkdirAll(filepath.Join(root, name), 0700) != nil {
					t.Fatal("fixture directory")
				}
			}
			write := func(path, text string) {
				t.Helper()
				if os.WriteFile(path, []byte(text), 0600) != nil {
					t.Fatal("fixture input")
				}
			}
			info := filepath.Join(base, "mount-info")
			mount := "5 1 0:1 / " + root + " rw,nosuid - tmpfs tmpfs rw"
			write(info, mount)
			for _, name := range []string{"library.sqlite", "admission.sqlite", "writer.lock", ".volume-id"} {
				write(filepath.Join(root, name), "example-volume")
			}
			guard, e := volumeGuard(root, "example-volume", info)
			if e != nil || !guard() {
				t.Fatal("valid fixture", e)
			}
			path := filepath.Join(root, item)
			switch item {
			case "linked marker", "linked database":
				name := ".volume-id"
				if item == "linked database" {
					name = "library.sqlite"
				}
				if os.Link(filepath.Join(root, name), filepath.Join(base, "linked")) != nil {
					t.Fatal("fixture link")
				}
				if _, err := volumeGuard(root, "example-volume", info); err == nil {
					t.Fatal("shared file at startup")
				}
			case "mount":
				write(info, "2"+mount)
			case "marker":
				write(filepath.Join(root, ".volume-id"), "unrecognized")
			case "directory":
				if os.Chmod(root, 0755) != nil {
					t.Fatal("could not change fixture")
				}
			default:
				if os.Rename(path, filepath.Join(base, "original")) != nil {
					t.Fatal("could not move fixture")
				}
				write(path, "example-volume")
			}
			if guard() {
				t.Fatal("failed open")
			}
			switch item {
			case "linked marker", "linked database":
				if os.Remove(filepath.Join(base, "linked")) != nil {
					t.Fatal("restore fixture")
				}
			case "mount":
				write(info, mount)
			case "marker":
				write(filepath.Join(root, ".volume-id"), "example-volume")
			case "directory":
				if os.Chmod(root, 0700) != nil {
					t.Fatal("reset")
				}
			default:
				if os.Remove(path) != nil || os.Rename(filepath.Join(base, "original"), path) != nil {
					t.Fatal("reset fixture")
				}
			}
			if guard() {
				t.Fatal("old process revived")
			}
			next, e := volumeGuard(root, "example-volume", info)
			if e != nil || !next() {
				t.Fatal("verified replacement failed", e)
			}
		})
	}
}
