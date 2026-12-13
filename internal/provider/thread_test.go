package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"testing"
	"time"
)

func TestThreadRestartAndDailyBalance(t *testing.T) {
	for _, mode := range []string{"thread", "recent"} {
		t.Run(mode, func(t *testing.T) {
			sc := Scenario{Sources: []string{"hn_search", "trt"}}
			if mode == "recent" {
				sc.Offline = []string{"hn_search"}
			}
			st, l, c, q := simulator(t, sc.Sources)
			first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil {
				t.Fatal(e)
			}
			req := ThreadRequest{Run: first.ID, Mode: mode}
			if mode == "thread" {
				req.Root = "701"
			}
			view, e := req.Preview(st, l, c.now())
			if e != nil || view.Starts != 12 {
				t.Fatal(e, view)
			}
			base, _ := l.Status()
			start := c.now()
			partial, e := req.Read(t.Context(), st, l, view, c.now, c.advance)
			if e != nil || partial.Status != "partial" || len(partial.Context.Pending) == 0 || c.now().Sub(start) > time.Minute {
				t.Fatal(e, partial.Status)
			}
			during, _ := l.Status()
			if during.Used.Attempts-base.Used.Attempts != 12 {
				t.Fatal("wrong number of starts", during.Used)
			}
			path := st.Root
			st.Close()
			st, e = library.Open(path, false)
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			st.Now = c.now
			c.t = c.t.Add(6 * time.Second)
			req.Run = partial.ID
			req.Continue = true
			if _, err := req.Read(t.Context(), st, l, view, c.now, c.advance); err == nil {
				t.Fatal("stale preview")
			}
			view, e = req.Preview(st, l, c.now())
			if e != nil {
				t.Fatal(e)
			}
			final, e := req.Read(t.Context(), st, l, view, c.now, c.advance)
			if e != nil || len(final.Context.Pending) > 0 {
				t.Fatal("resume", e)
			}
			after, _ := l.Status()
			if mode == "thread" {
				if !final.Complete || len(final.Context.Visited) != 16 || after.Used.Attempts-during.Used.Attempts != 4 {
					t.Fatal("context", final.Context)
				}
			} else {
				if final.Complete || len(final.Context.Visited) != 12 || after.Used.Attempts-during.Used.Attempts != 1 || final.Context.Omitted != 3 || final.Context.From == "" || final.Context.To == "" {
					t.Fatal("sample", final.Context)
				}
			}
			req.Run = final.ID
			if _, e := req.Preview(st, l, c.now()); e == nil {
				t.Fatal("exhausted frontier")
			}
		})
	}
}
