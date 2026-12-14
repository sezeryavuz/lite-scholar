//go:build ignore

// SPDX-License-Identifier: Apache-2.0
// Extra checks for the disposable Linux driver, after the service has stopped.
// A private copy of the generated fixture stands in for a second device.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Never copy the mount marker, disposable cache, diagnostics, bootstrap or
// operator test inputs. Verify each copied file before using the replica.
func replica(dst string) {
	must(os.Mkdir(dst, 0700))
	for _, name := range []string{"library.sqlite", "admission.sqlite", "objects"} {
		must(filepath.Walk(filepath.Join("/data", name), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel("/data", path)
			if err != nil {
				return err
			}
			target := filepath.Join(dst, rel)
			if info.IsDir() {
				return os.Mkdir(target, 0700)
			}
			if !library.SingleFile(info) || info.Size() > 32*library.MiB {
				return library.Damaged
			}
			original, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checkPrivate(original)
			if err = os.WriteFile(target, original, 0600); err != nil {
				return err
			}
			copy, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(copy, original) {
				return library.Damaged
			}
			return nil
		}))
	}
}

// Approximate the prior-only blocks at matching filenames and 4 KiB offsets.
// No knowledge of platform compression or the underlying snapshot algorithm.
func priorOnly(before, after string) (blocks, changed int64) {
	must(filepath.Walk(before, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(before, path)
		if err != nil {
			return err
		}
		old, err := os.Open(path)
		if err != nil {
			return err
		}
		defer old.Close()
		current, err := os.Open(filepath.Join(after, rel))
		if err != nil {
			return err
		}
		defer current.Close()
		var a, b [4096]byte
		for {
			n, err := io.ReadFull(old, a[:])
			if err == io.EOF {
				break
			}
			if err != nil && err != io.ErrUnexpectedEOF {
				return err
			}
			m, err := io.ReadFull(current, b[:])
			if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
				return err
			}
			blocks++
			if !bytes.Equal(a[:n], b[:m]) {
				changed++
			}
		}
		return nil
	}))
	if blocks == 0 || changed == 0 || changed > blocks {
		panic("missing backup comparison")
	}
	return
}

func offline(success bool, args ...string) []byte {
	job := exec.Command(executable, args...)
	var diagnostic bytes.Buffer
	job.Stderr = &diagnostic
	body, err := job.Output()
	checkPrivate(body)
	checkPrivate(diagnostic.Bytes())
	if (err == nil) != success || !success && !bytes.Contains(diagnostic.Bytes(), []byte(library.Damaged.Error())) {
		panic("unexpected offline result for " + args[0])
	}
	return body
}

func ledgerState(dir string, restoreAt time.Time) policy.Status {
	s, err := library.Open(dir, false)
	must(err)
	defer s.Close()
	if s.Profile != library.Defaults(true) {
		panic("changed hosted limits")
	}
	l, err := policy.Open(s.Root, s.Now)
	must(err)
	defer l.Close()
	view, err := l.Status()
	must(err)
	if !restoreAt.IsZero() {
		var active int
		must(s.DB.QueryRow("select count(*) from exports where expires>0").Scan(&active))
		if active != 0 {
			panic("old export grant survived")
		}
		if view.Hold < restoreAt.Truncate(time.Second).Add(48*time.Hour).UnixMilli() {
			panic("missing hold")
		}
		_, err = l.Reserve(policy.Request{Run: "restore", Host: "example.org", Route: "crossref", Start: s.Now(),
			Max: policy.Default(), RouteCap: 1, Bytes: 1, Interval: time.Second, Manual: true, Free: true})
		if err == nil || err.Error() != "history unresolved" {
			panic("provider hold was ineffective")
		}
		after, err := l.Status()
		must(err)
		if view.Used != after.Used {
			panic("blocked attempt debited")
		}
	}
	return view
}

func stoppedRecovery(digest string) {
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		panic("coordinator must be stopped")
	}
	dir, err := os.MkdirTemp("/data", "drill-")
	must(err)
	defer os.RemoveAll(dir)
	src, a, b, restored := dir+"/copy", dir+"/first", dir+"/second", dir+"/restored"
	replica(src)
	before := ledgerState(src, time.Time{})
	start := time.Now()
	first := strings.TrimSpace(string(offline(true, "backup", "--data", src, "--destination", a)))
	ta := time.Now()
	offline(true, "check", "--data", src)
	second := strings.TrimSpace(string(offline(true, "backup", "--data", src, "--destination", b)))
	tb := time.Now()
	if len(first) != 64 || len(second) != 64 || first == second {
		panic("backup receipt")
	}
	blocks, changed := priorOnly(a, b)
	offline(false, "restore", "--source", b, "--digest", first, "--data", restored)
	if _, err := os.Lstat(restored); !os.IsNotExist(err) {
		panic("partial restore")
	}
	restoreAt := time.Now()
	offline(true, "restore", "--source", b, "--digest", second, "--data", restored)
	offline(true, "check", "--data", restored)
	if _, err := os.Lstat(restored + "/.volume-id"); !os.IsNotExist(err) {
		panic("revived mount identity")
	}
	if library.Hash(offline(true, "example", "--data", restored)) != digest {
		panic("restored export changed")
	}
	verified := time.Now()
	after := ledgerState(restored, restoreAt)
	if before.Limits != after.Limits || library.Digest(before.Operator) != library.Digest(after.Operator) ||
		library.Digest(before.Preferences) != library.Digest(after.Preferences) ||
		before.Reset == after.Reset && (before.Used != after.Used || library.Digest(before.Providers) != library.Digest(after.Providers)) {
		panic("changed usage or policy")
	}
	if verified.Sub(restoreAt) > 30*time.Minute {
		panic("recovery delay")
	}
	if before.Reset != after.Reset {
		fmt.Println("UTC rollover during recovery, same-window debit comparison unavailable")
	}
	checkFiles()
	end := time.Now()
	fraction := end.Sub(tb).Seconds() / end.Sub(start).Seconds()
	fmt.Printf("restored profile %s, counters %d starts %d bytes %d files, expired export grants checked\n", library.Defaults(true).Version, after.Used.Attempts, after.Used.Bytes, after.Used.Files)
	fmt.Printf("stopped backup %.4fs both %.4fs restore to digest %.4fs, hold and no debit checked\n",
		ta.Sub(start).Seconds(), tb.Sub(start).Seconds(), verified.Sub(restoreAt).Seconds())
	fmt.Printf("backup comparison %d prior-only of %d blocks, %d bytes held %.4fs over %.4fs, weighted %.0f bytes\n",
		changed, blocks, 4096*changed, end.Sub(tb).Seconds(), end.Sub(start).Seconds(), float64(4096*changed)*fraction)
}
