package validation

import (
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func report(t *testing.T, label string, times []time.Duration) {
	slices.Sort(times)
	n := len(times)
	t.Logf("%s n=%d p50=%v p95=%v max=%v", label, n, times[(n-1)/2], times[(95*n-1)/100], times[n-1])
}

type launch struct {
	Root string
	Q    library.Question
}

func peak(who int) int64 {
	var use syscall.Rusage
	if syscall.Getrusage(who, &use) != nil {
		return 0
	}
	if runtime.GOOS == "linux" {
		return use.Maxrss * 1024
	}
	return use.Maxrss
}

func sampleShelf(t *testing.T, s *library.Store) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var samples int
		var allocated, transient, rss int64
		for {
			select {
			case <-stop:
				t.Logf("import 1s samples=%d max allocated=%d transient=%d process high water=%d", samples, allocated, transient, rss)
				if allocated > 1280*library.MiB || rss > 512*library.MiB || rss == 0 {
					t.Error("import memory or storage limit")
				}
				return
			case <-ticker.C:
				v, e := s.Space()
				if e != nil {
					continue
				} // Another transaction may have finished its journal.
				samples++
				temp := v.Scratch + v.Diagnostics + v.Cache + v.Journal
				allocated = max(allocated, v.Saved-v.ReservedSaved+temp)
				transient = max(transient, temp)
				rss = max(rss, peak(syscall.RUSAGE_SELF))
			}
		}
	}()
	return sync.OnceFunc(func() { close(stop); <-done })
}

func TestShelf(t *testing.T) {
	if os.Getenv("LITE_SHELF") != "1" {
		t.Skip("set LITE_SHELF=1 on a measurement host")
	}
	if os.Getenv("LITE_SHELF_REOPEN") == "1" {
		var p launch
		if json.NewDecoder(os.Stdin).Decode(&p) != nil {
			t.Fatal("launch")
		}
		s, e := library.Open(p.Root, false)
		if e != nil {
			t.Fatal(e)
		}
		defer s.Close()
		l, e := policy.Open(p.Root, s.Now)
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		if h, e := s.Search(p.Q, 25); e != nil || len(h) != 25 {
			t.Fatal(e, len(h))
		}
		return
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	for trial := 1; trial <= 3; trial++ {
		s := db(t)
		root := s.Root
		ledger, e := policy.Open(root, s.Now)
		if e != nil {
			t.Fatal(e)
		}
		ledger.Close()
		finish := sampleShelf(t, s)
		t.Cleanup(finish)
		start := time.Now()
		for batch := 0; batch < 100; batch++ {
			rows := make([]library.Input, 100)
			for j := range rows {
				i := batch*100 + j
				id := fmt.Sprintf("sample%04d", i)
				rows[j].Meta = library.Edition{ID: id, Title: fmt.Sprintf("Shade temperature field%03d", j), Rights: library.ExampleRights(), Native: id, Source: "shelf", Language: "en", Abstract: strings.Repeat("outdoor ", 256)}
				if i%10 == 0 {
					rows[j].Text = []byte(id + strings.Repeat(" synthetic measurement. ", 5500))
					rows[j].Text = rows[j].Text[:128*1024]
				}
			}
			if _, e := s.Import(rows); e != nil {
				t.Fatal(e)
			}
		}
		elapsed := time.Since(start)
		finish()
		var last library.Run
		q := func(i int) library.Question {
			return library.Question{Original: fmt.Sprintf("field%03d", i), Query: fmt.Sprintf("field%03d", i), Mode: "ranked", Language: "en"}
		}
		for i := 0; i < 100; i++ {
			v, e := s.Save(q(i))
			if e != nil {
				t.Fatal(e)
			}
			r, e := s.Local(v.ID, "")
			last = r
			if e != nil || len(r.Hits) != 100 {
				t.Fatal(len(r.Hits), e)
			}
		}
		usage, e := s.Space()
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("Shelf trial %d input %v saved=%d, objects=%d, database=%d", trial, elapsed, usage.Saved, usage.Objects, usage.Database)
		if elapsed > 120*time.Second || usage.Saved > 750*library.MiB {
			t.Error("Shelf resource target missed")
		}
		if trial < 3 {
			s.Close()
			continue
		}
		var warm, cold, passages []time.Duration
		for i := 0; i < 500; i++ {
			t0 := time.Now()
			h, e := s.Search(q(i%100), 25)
			if e != nil || len(h) != 25 {
				t.Fatal(e)
			}
			warm = append(warm, time.Since(t0))
			t0 = time.Now()
			_, e = s.Passage(fmt.Sprintf("sample%04d", i*10), "", 0, 40)
			if e != nil {
				t.Fatal(e)
			}
			passages = append(passages, time.Since(t0))
		}
		report(t, "warm", warm)
		report(t, "passage", passages)
		s.Close()
		for i := 0; i < 20; i++ {
			t0 := time.Now()
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestShelf$")
			cmd.Env = append(os.Environ(), "LITE_SHELF_REOPEN=1")
			cmd.Stdin = strings.NewReader(string(library.JSON(launch{root, q(i)})))
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("cold launch %v %s", e, out)
			}
			cold = append(cold, time.Since(t0))
		}
		report(t, "fresh process including digest checks", cold)
		t.Logf("launch child OS high water=%d", peak(syscall.RUSAGE_CHILDREN))
		dir := t.TempDir()
		backup, restore := filepath.Join(dir, "snapshot"), filepath.Join(dir, "restored")
		s, e = library.Open(root, false)
		if e != nil {
			t.Fatal(e)
		}
		t0 := time.Now()
		digest, e := s.Backup(backup)
		if e != nil {
			t.Fatal(e)
		}
		s.Close()
		t.Logf("offline coordinated backup %v", time.Since(t0))
		t0 = time.Now()
		if e = library.Restore(backup, restore, digest, nil); e != nil {
			t.Fatal(e)
		}
		s, e = library.Open(restore, false)
		if e != nil {
			t.Fatal(e)
		}
		defer s.Close()
		ledger, e = policy.Open(restore, s.Now)
		if e != nil {
			t.Fatal(e)
		}
		defer ledger.Close()
		var editions, runs int
		if s.DB.QueryRow("select (select count(*) from edition),(select count(*) from run)").Scan(&editions, &runs) != nil || editions != 10000 || runs != 100 {
			t.Fatal("row counts", editions, runs)
		}
		if r, e := s.Run(last.ID); e != nil || library.Digest(r) != library.Digest(last) {
			t.Fatal("snapshot drift", e)
		}
		if hits, e := s.Search(q(99), 100); e != nil || len(hits) != 100 {
			t.Fatal("index drift", e)
		}
		recovered := time.Since(t0)
		t.Logf("restore to verified read %v, editions=%d, snapshots=%d, maximum RSS=%d", recovered, editions, runs, peak(syscall.RUSAGE_SELF))
		if recovered > 30*time.Minute || peak(syscall.RUSAGE_SELF) > 512*library.MiB || peak(syscall.RUSAGE_CHILDREN) > 512*library.MiB {
			t.Error("restore time or memory target missed")
		}
		if warm[474] > 200*time.Millisecond || cold[18] > time.Second || passages[474] > 150*time.Millisecond {
			t.Error("latency target missed")
		}
	}
}
func TestMixed(t *testing.T) {
	if os.Getenv("LITE_MIXED") != "1" {
		t.Skip("set LITE_MIXED=1 for ten minutes of local contention")
	}
	s := db(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	var readers [5][]time.Duration
	var writes []time.Duration
	end := time.Now().Add(10 * time.Minute)
	for i := 0; i < 5; i++ {
		wg.Go(func() {
			for time.Now().Before(end) {
				t0 := time.Now()
				_, e := s.Search(library.Question{Query: "shade", Mode: "ranked"}, 25)
				if e != nil {
					t.Error(e)
					return
				}
				readers[i] = append(readers[i], time.Since(t0))
				time.Sleep(time.Second)
			}
		})
	}
	wg.Go(func() {
		for time.Now().Before(end) {
			t0 := time.Now()
			_, e := s.Record(library.Event{Reviewer: "reviewer", Kind: "decision", Edition: "e2", Stage: "title", Rule: "3", Action: "uncertain", Reason: "independent review pending"})
			if e != nil {
				t.Error(e)
				return
			}
			writes = append(writes, time.Since(t0))
			time.Sleep(2 * time.Second)
		}
	})
	wg.Wait()
	all := slices.Concat(readers[:]...)
	report(t, "mixed reads", all)
	report(t, "commits", writes)
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("Go runtime system bytes %d", m.Sys)
	if all[len(all)*95/100] > 500*time.Millisecond || writes[len(writes)*95/100] > time.Second {
		t.Error("contention target missed")
	}
}
