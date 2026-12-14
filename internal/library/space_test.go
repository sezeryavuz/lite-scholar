package library

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPressure(t *testing.T) {
	for _, n := range []int64{7999, 8000, 8001, 9499, 9500, 9501, 9999, 10000, 10001} {
		v := Footprint{Saved: n, Quota: 10000, Free: 3072 * MiB}
		want := "normal"
		if n >= 8000 {
			want = "warning"
		}
		if n >= 9500 {
			want = "critical"
		}
		if n >= 10000 {
			want = "quota"
		}
		if v.class() != want || (v.Admit(Growth{Saved: 1}) != nil) != (n >= 10000) {
			t.Fatal(n, v.class())
		}
	}
	v := Footprint{Free: (3072 - 1024 - 16 - 10) * MiB}
	for _, n := range []int64{101, 102, 103} {
		e := v.Admit(Growth{Migration: 1024 * MiB, Journal: 128 * MiB, Scratch: 256 * MiB, Backup: n * MiB})
		if (e == nil) != (n <= 102) {
			t.Fatal(n, e)
		}
	}
	if v.Admit(Growth{Saved: -1}) == nil {
		t.Fatal("negative")
	}
	s := setup(t)
	u, _ := s.Space()
	s.Profile.Saved = u.Saved + MiB
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 20 {
		wg.Go(func() {
			if _, e := s.Reserve(Growth{Saved: MiB}); e == nil {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
}
func TestCleanup(t *testing.T) {
	s := setup(t)
	s.Profile = Defaults(true)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	before, e := s.Bundle(Export{"s1", "local", s.Revision(), Capture})
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s.Now = func() time.Time { return now }
	put := func(dir, name string, age time.Duration, n int) {
		t.Helper()
		p := filepath.Join(s.Root, dir, name)
		if os.WriteFile(p, []byte(strings.Repeat("a", n)), 0600) != nil || os.Chtimes(p, now.Add(-age), now.Add(-age)) != nil {
			t.Fatal("write")
		}
	}
	put("cache", "cache-old", 6*time.Hour, 1024)
	put("cache", "cache-safe", time.Hour, 1024)
	put("diagnostics", "event-old", 72*time.Hour, 512)
	put("staging", "draft-1", 7*time.Hour, 1024)
	p, e := s.Clean("")
	if e != nil || len(p.Items) != 3 {
		t.Fatal(p, e)
	}
	put("staging", "download-old", 6*time.Hour, 1024)
	if _, e = s.Clean(p.Digest); e != Conflict {
		t.Fatal("stale consent")
	}
	p, _ = s.Clean("")
	if len(p.Items) != 4 {
		t.Fatal(p)
	}
	if _, e = s.Clean(p.Digest); e != nil {
		t.Fatal(e)
	}
	s.Profile.Cache = 0
	p, _ = s.Clean("")
	if len(p.Items) != 1 || p.Items[0].Reason != "size" {
		t.Fatal(p)
	}
	if _, e = s.Clean(p.Digest); e != nil {
		t.Fatal(e)
	}
	after, e := s.Bundle(before.Request)
	if e != nil || before.Manifest != after.Manifest {
		t.Fatal("cleanup drift", e)
	}
}
