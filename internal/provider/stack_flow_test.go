// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestStackStudy(t *testing.T) {
	for _, mode := range []string{"", "title", "answers"} {
		t.Run("mode-"+mode, func(t *testing.T) {
			sc := Scenario{Sources: []string{"stack"}, Stack: mode}
			st, l, c, q := simulator(t, sc.Sources)
			q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"stack": mode}
			q, e := st.Save(q)
			if e != nil {
				t.Fatal(e)
			}
			run := func() library.Run {
				t.Helper()
				r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil || len(r.Sources) != 1 || r.Sources[0].Attempts != 1 {
					t.Fatal("run", e, r.Status)
				}
				sc.Base = r.ID
				c.t = c.t.Add(3 * time.Minute)
				return r
			}
			before := run()
			if !before.Complete || len(before.Hits) != 1 || len(before.Observations) != 1 || before.Hits[0].Lane != "discussion" {
				t.Fatal("community lead", before.Status, len(before.Hits))
			}
			first := before.Observations[0]
			m, e := st.Edition(first.Edition)
			if e != nil || m.Rights.Quote || m.Rights.Retrieve || m.Work != "stack:stackoverflow:103" || !strings.HasPrefix(m.Link, "https://example.org/stackoverflow/") || !strings.Contains(m.Rights.Attribution, "Stack Exchange Network") || m.Bytes != 0 {
				t.Fatal("discussion rights", e)
			}
			if first.Basis != "creation" || first.Precision != "timestamp" || first.Fields["site"] != "stackoverflow" || first.Fields["question_id"] != "103" || first.Assertions["date"].Path != "/items/creation_date" || first.Assertions["updated"].Path != "/items/last_activity_date" || first.Assertions["title"].Raw == "" || first.Assertions["site"].Path != "request/site" {
				t.Fatal("source provenance")
			}
			if strings.Contains(string(library.JSON(before)), "Shade canopy temperature in Python") {
				t.Fatal("retained title")
			}
			if mode == "title" && (before.Windows[0].Hi != m.Date || before.Windows[0].Basis != "creation") {
				t.Fatal("wrong creation watermark")
			}
			if mode == "" && (before.Windows[0].Hi != first.Updated || before.Windows[0].Basis != "updated") {
				t.Fatal("wrong activity watermark")
			}
			sc.Offline = []string{"stack"}
			missed := run()
			if missed.Complete || len(missed.Observations) != 0 || missed.Sources[0].Checkpoint != "unchanged" {
				t.Fatal("outage lost")
			}
			sc.Offline = nil
			after := run()
			if !after.Complete || len(after.Observations) < 1 {
				t.Fatal("recovery", after.Status, after.Sources[0].Reason)
			}
			if mode == "answers" {
				if first.Rank != 0 || first.Fields["answer_id"] != "511" || first.Fields["is_accepted"] != "false" || len(after.Observations) != 2 || len(after.Hits) != 2 || after.Hits[0].Family != after.Hits[1].Family || after.Observations[0].Fields["is_accepted"] != "true" || after.Observations[0].Fields["answer_id"] != "512" {
					t.Fatal("answer context", len(after.Hits))
				}
			} else {
				latest := after.Observations[0]
				if first.Rank != 1 || first.Edition != latest.Edition || first.Fields["answers"] != "1" || latest.Fields["answers"] != "2" || first.Fields["accepted_answer"] != "" || latest.Fields["accepted_answer"] != "512" || latest.Fields["last_edit"] == "" {
					t.Fatal("reported selection")
				}
				delta, e := st.Compare(missed, after)
				if e != nil {
					t.Fatal(e)
				}
				for _, kind := range []string{"answer count changed", "answered flag changed", "reported accepted answer changed", "reported edit time changed"} {
					if !slices.ContainsFunc(delta, func(d library.Change) bool { return d.Kind == kind }) {
						t.Error("missing independent change", kind, delta)
					}
				}
				if diff := library.Diff(after, after); len(diff) != 0 {
					t.Error("duplicate change", diff)
				}
			}
			saved, e := st.Run(before.ID)
			if e != nil || library.Digest(before) != library.Digest(saved) {
				t.Error("original changed", e)
			}
			if state, e := l.Status(); e != nil || state.Used.Attempts != 3 || state.Used.Files != 0 {
				t.Error("debit")
			}
		})
	}
}

func TestStackWindow(t *testing.T) {
	for _, mode := range []string{"", "title", "answers"} {
		sc := Scenario{Sources: []string{"stack"}, Stack: mode}
		st, l, c, q := simulator(t, sc.Sources)
		q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"stack": mode}
		q, e := st.Save(q)
		if e != nil {
			t.Fatal(e)
		}
		before, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		preview, e := (ScheduleRequest{Run: before.ID, Period: "daily", Hour: 8, Attempts: 2, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
		if mode == "answers" {
			if e == nil {
				t.Error("unattended answers")
			}
			continue
		}
		if e != nil || len(preview.Templates) != 1 {
			t.Fatal("preview", e)
		}
		req := preview.Templates[0].Query
		if req.Clock != "updated" || req.To != "2026-12-13" || mode == "" && req.From != "2026-12-08" || mode == "title" && (req.Op != "title" || req.From != "2026-11-14") {
			t.Error("reused creation watermark", req)
		}
		v, e := st.Register(preview.Proposed)
		if e != nil {
			t.Fatal(e)
		}
		c.t = c.t.Add(3 * time.Minute)
		first, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
		if e != nil || !first.Complete || len(first.Observations) != 1 || first.Observations[0].Fields["accepted_answer"] != "512" || first.Windows[0].Hi != "2026-12-09T11:10:00Z" {
			t.Fatal("missing activity", e)
		}
		c.t = c.t.Add(3 * time.Minute)
		later, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
		if e != nil || !later.Complete || len(later.Hits) != 0 || later.Sources[0].From != "2026-12-11" || later.Sources[0].To != "2026-12-14" {
			t.Fatal("activity overlap", e)
		}
		diff, e := st.Compare(first, later)
		if e != nil || !slices.ContainsFunc(diff, func(d library.Change) bool { return d.Kind == "not observed this run" }) {
			t.Fatal("absence", e)
		}
		if state, e := l.Status(); e != nil || state.Used.Attempts != 3 || state.Automatic != 94 || state.Used.Files != 0 {
			t.Error("calendar accounting")
		}
	}
}
