// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestResumeWithExpiredSiblings(t *testing.T) {
	for _, gap := range []string{"crossref", "doaj"} {
		t.Run(gap, func(t *testing.T) {
			sc := Scenario{Sources: []string{"crossref", "hn_search", "doaj"}, TwoPages: true, PageGap: gap}
			st, l, c, q := simulator(t, sc.Sources)
			first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || first.Complete {
				t.Fatal("first", e)
			}
			c.t = c.t.Add(301 * time.Second)
			sc.Base = first.ID
			sc.Resume = true
			sc.PageGap = ""
			var called []string
			sc = sc.OnPage(func(v library.Coverage, ids []string) {
				if v.Attempts != 0 {
					called = append(called, v.Source)
				}
			})
			next, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !next.Complete || !slices.Equal(called, []string{gap, gap}) {
				t.Fatalf("expired window %v %v, calls %v", e, next.Status, called)
			}
			seen := map[string]bool{}
			for _, o := range next.Observations {
				k := o.Route + "/" + o.Native
				if seen[k] {
					t.Fatal("duplicate restarted observation", o.Provider)
				}
				seen[k] = true
				if o.Provider != gap && !slices.ContainsFunc(first.Observations, func(v library.Observation) bool { return o.ID == v.ID }) {
					t.Fatal("sibling observation changed", o.Provider)
				}
			}
			c.t = c.t.Add(time.Hour)
			called = nil
			sc.Base = next.ID
			same, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !same.Complete || len(called) != 0 || library.Digest(next.Observations) != library.Digest(same.Observations) {
				t.Fatal("completed chain changed", e, called)
			}
		})
	}
}

func TestResumeFailedNotice(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "crossref", "trt"}}
	st, l, c, q := simulator(t, sc.Sources)
	baseline, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !baseline.Complete {
		t.Fatal(e)
	}
	c.t = c.t.Add(24 * time.Hour)
	sc.Base = baseline.ID
	sc.Offline = []string{"crossref"}
	interrupted, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || interrupted.Complete || !slices.ContainsFunc(interrupted.Sources, func(v library.Coverage) bool { return v.Operation == "notices" && v.HTTP == 429 }) {
		t.Fatal("failed notice missing", e)
	}
	c.t = c.t.Add(180 * time.Second)
	sc.Base = interrupted.ID
	sc.Resume = true
	sc.Offline = nil
	var dispatch []string
	sc = sc.OnPage(func(v library.Coverage, ids []string) {
		if v.Attempts != 0 {
			dispatch = append(dispatch, v.Source+"/"+v.Operation)
		}
	})
	fixed, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !fixed.Complete || !slices.Equal(dispatch, []string{"crossref/notices", "crossref/search"}) {
		t.Fatal("incomplete restoration", e, fixed.Status, dispatch)
	}
	if !slices.ContainsFunc(fixed.Hits, func(v library.Hit) bool { return v.Source == "crossref" && v.Status == "corrected" }) {
		t.Fatal("lost notification")
	}
	old, e := st.Run(interrupted.ID)
	if e != nil || old.Complete || library.Digest(old.Sources) != library.Digest(interrupted.Sources) {
		t.Fatal("history changed")
	}
}
