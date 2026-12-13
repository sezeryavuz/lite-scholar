package validation

import (
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func report(t *testing.T, label string, times []time.Duration) {
	slices.Sort(times)
	n := len(times)
	t.Logf("%s n=%d p50=%v p95=%v max=%v", label, n, times[(n-1)/2], times[(95*n-1)/100], times[n-1])
}
func TestShelf(t *testing.T) {
	if os.Getenv("LITE_SHELF") != "1" {
		t.Skip("set LITE_SHELF=1 on a measurement host")
	}
	for trial := 1; trial <= 3; trial++ {
		s := db(t)
		root := s.Root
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
		q := func(i int) library.Question {
			return library.Question{Original: fmt.Sprintf("field%03d", i), Query: fmt.Sprintf("field%03d", i), Mode: "ranked", Language: "en"}
		}
		for i := 0; i < 100; i++ {
			v, e := s.Save(q(i))
			if e != nil {
				t.Fatal(e)
			}
			r, e := s.Local(v.ID, "")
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
			reopened, e := library.Open(root, false)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = reopened.Search(q(i), 25); e != nil {
				t.Fatal(e)
			}
			cold = append(cold, time.Since(t0))
			reopened.Close()
		}
		report(t, "reopen including digest checks", cold)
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
