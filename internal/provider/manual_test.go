// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestManualPageCeiling(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(fmt.Sprint(expired), func(t *testing.T) {
			sc := Scenario{Sources: []string{"crossref", "trt", "pmc"}, Extended: true, Copy: true}
			st, l, c, q := simulator(t, sc.Sources)
			prev, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || prev.Complete || len(prev.Hits) != 52 || !capped(prev.Sources[0]) || prev.Sources[0].Page != 1 || prev.Manual == nil {
				t.Fatal("first page", e, prev.Status, len(prev.Hits), prev.Sources)
			}
			status, _ := l.Status()
			if status.Used.Files != 1 {
				t.Fatal("no confirmed copy")
			}
			sc.Copy = false
			sc.Action = "continue"
			sc.Resume = true
			for depth := 2; depth <= 4; depth++ {
				sc.Base = prev.ID
				c.t = c.t.Add(30 * time.Second)
				repeated := 0
				if expired {
					c.t = c.t.Add(301 * time.Second)
					repeated = depth - 1
				}
				p, e := sc.ForRecovery(st)
				if e != nil {
					t.Fatal(e)
				}
				tasks, kept, e := p.Pending()
				if e != nil || len(tasks) != 1 || tasks[0].Query.Page != depth-1-repeated || tasks[0].Query.Provider != "crossref" || p.Depth() != depth || kept != len(prev.Sources)-repeated {
					t.Fatal("preview", e, len(tasks), p.Depth(), kept)
				}
				next, e := p.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil || next.Complete || len(next.Hits) != depth*50+2 || next.Manual.Depth != depth || next.Base != prev.ID || next.Lineage != prev.Lineage {
					t.Fatal("next page", e, next.Status, len(next.Hits))
				}
				var requests int
				for _, v := range next.Sources {
					requests += v.Attempts
					if v.Source != "crossref" && v.Attempts > 0 {
						t.Fatal("repeated a file or feed")
					}
				}
				if requests != repeated+1 || len(next.Observations) != len(next.Hits) {
					t.Fatal("duplicates", requests, len(next.Observations))
				}
				src := next.Sources[depth-1]
				if !capped(src) || src.Total == nil || *src.Total != 201 || src.Page != depth || next.Windows[0].Gap == "" || next.Windows[0].Run != "" {
					t.Fatal("false completion", src)
				}
				if depth == 4 && (src.Reason != pageStop || src.Next != "result-5") {
					t.Fatal("page ceiling")
				}
				old, e := st.Run(prev.ID)
				if e != nil || library.Digest(old) != library.Digest(prev) {
					t.Fatal("rewrote base")
				}
				prev = next
			}
			sc.Base = prev.ID
			if _, e = sc.ForRecovery(st); e == nil {
				t.Fatal("fifth page")
			}
			for _, o := range prev.Observations {
				if o.Rank > 200 || o.Native == "10.0000/beyond" {
					t.Fatal("beyond boundary")
				}
			}
			sc.Action = ""
			sc.Copy = true
			c.t = c.t.Add(301 * time.Second)
			closed, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || closed.Complete || slices.ContainsFunc(closed.Sources, func(c library.Coverage) bool { return c.Attempts > 0 }) {
				t.Fatal("recovery bypassed cap", e)
			}
			status, _ = l.Status()
			if status.Used.Files != 1 {
				t.Fatal("repeat transfer")
			}
		})
	}
}

func TestManualEarlierSlice(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "crossref", "hn_search", "trt"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !first.Complete {
		t.Fatal("first", e)
	}
	c.t = c.t.Add(30 * time.Second)
	sc.Resume = true
	sc.Base = first.ID
	sc.Action = "older"
	p, e := sc.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	plan, kept, e := p.Pending()
	if e != nil || kept != len(first.Sources) || len(plan) != 4 {
		t.Fatal(kept, len(plan), e)
	}
	for _, tgt := range plan {
		if tgt.Query.From != "2023-01-01" || tgt.Query.To != "2023-12-31" || tgt.Query.Clock != "older" || tgt.File || !strings.Contains(tgt.URL(), "2023-12-31") {
			t.Fatal("bounds")
		}
	}
	next, e := p.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !next.Complete || len(next.Hits) != len(first.Hits)+2 || next.Base != first.ID || !next.Manual.Older {
		t.Fatal(e, next.Status, len(first.Hits), len(next.Hits), next.Sources)
	}
	for _, w := range next.Windows {
		if w.Basis == "older" {
			if w.Run != next.ID {
				t.Fatal("no new historical checkpoint")
			}
			continue
		}
		state, e := st.Progress(next.Lineage, w.Route)
		if e != nil || state.Run != first.ID || w.Checked == "" || w.Checked >= next.Created || w.Run == next.ID {
			t.Fatal("advanced preserved checkpoint", e, w.Basis, w.Checked, state.Run)
		}
	}
	var n int
	for _, h := range next.Hits {
		if h.Family == "sim-orchard" {
			n++
			if h.Study != "" || h.Date != "2023-06-03" || h.Votes["openalex"] != 1 || h.Votes["crossref"] != 1 {
				t.Fatal("old family", h)
			}
		}
	}
	if n != 2 {
		t.Fatal("missing older records")
	}
	for _, v := range next.Sources {
		if v.Attempts > 0 && v.Clock != "older" {
			t.Fatal("repeated work")
		}
	}
	sc.Base = next.ID
	if _, e = sc.ForRecovery(st); e == nil {
		t.Fatal("repeated earlier interval")
	}
	if _, e = (ScheduleRequest{Run: next.ID, Period: "daily", Zone: "UTC", Hour: 10, Days: 7, Attempts: 5}).Preview(st, l, "fixture", c.now()); e == nil {
		t.Fatal("broader schedule")
	}
}

func TestManualExpansionDenied(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref"}, Extended: true}
	st, l, c, q := simulator(t, sc.Sources)
	first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil {
		t.Fatal(e)
	}
	sc.Resume = true
	sc.Action = "continue"
	sc.Base = first.ID
	before, _ := l.Status()
	for i, alter := range []func(*Scenario){
		func(x *Scenario) { x.Action = "other" }, func(x *Scenario) { x.Resume = false },
		func(x *Scenario) { x.Copy = true }, func(x *Scenario) { x.CloudCopy = true },
		func(x *Scenario) { x.ChangedPDF = true }, func(x *Scenario) { x.Cache = true },
		func(x *Scenario) { x.Extended = false }, func(x *Scenario) { x.Scheduled = true },
		func(x *Scenario) { x.Offline = x.Sources }, func(x *Scenario) { x.Sources = []string{"openalex"} },
	} {
		trial := sc
		alter(&trial)
		if _, e := trial.Discover(t.Context(), st, l, q, c.now, c.advance); e == nil {
			t.Fatal("accepted altered scope", i)
		}
	}
	after, _ := l.Status()
	if after.Used != before.Used {
		t.Fatal("unauthorized debit")
	}
}
