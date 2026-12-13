// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestProjectRecheck(t *testing.T) {
	sc := Scenario{Sources: []string{"github"}, Project: "pin"}
	st, l, c, q := simulator(t, sc.Sources)
	run := func() library.Run {
		t.Helper()
		start := c.now()
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil || c.now().Sub(start) > time.Minute {
			t.Fatal("deadline", e)
		}
		c.t = c.t.Add(121 * time.Second)
		return r
	}
	pair := func(label string) library.Run {
		t.Helper()
		partial := run()
		if partial.Complete || len(partial.Hits) != 1 || len(partial.Observations) != 1 || len(partial.Sources) != 2 ||
			partial.Sources[0].Operation != "releases" || partial.Sources[0].Attempts != 1 || partial.Sources[0].Validator == "" ||
			partial.Sources[1].Operation != "tag" || partial.Sources[1].Attempts != 0 || partial.Sources[1].Status == "ok" {
			t.Fatal("expected pending tag", partial.Sources)
		}
		obs := partial.Observations[0]
		if obs.Fields["commit"] != "" || obs.Fields["target"] == "" || obs.Fields["project_id"] != "32" || obs.Basis != "publication" || obs.Assertions["date"].Path != "/published_at" || obs.Rank != 1 {
			t.Fatal("unverified target or unclear release date")
		}
		sc.Base, sc.Resume = partial.ID, true
		bound, e := sc.ForRecovery(st)
		if e != nil {
			t.Fatal("resume", e)
		}
		pending, preserved, e := bound.Pending()
		if e != nil || len(pending) != 1 || pending[0].Query.Op != "tag" || preserved != 1 {
			t.Fatal("wrong continuation", e)
		}
		result := run()
		if !result.Complete || len(result.Hits) != 1 || len(result.Observations) != 2 || !result.Sources[0].Preserved || result.Sources[1].Attempts != 1 {
			t.Fatal("tag receipt", result.Status, len(result.Hits), len(result.Observations), result.Sources)
		}
		release, tag := result.Observations[0], result.Observations[1]
		if tag.Edition != release.Edition || tag.Kind != "tag" || tag.Fields["commit"] != strings.Repeat(label, 40) || tag.Rank != 0 || tag.Assertions["commit"].Path != "/object/sha" || tag.Fields["tag"] != demoTag {
			t.Fatal("independent tag binding", tag.Kind, tag.Rank)
		}
		m, e := st.Edition(tag.Edition)
		if e != nil || m.Rights.Quote || m.Rights.Retrieve || m.DOI != "" || m.Original != "" || m.Hash != "" || m.Kind != "releases" {
			t.Fatal("rights or identity", e)
		}
		sc.Base, sc.Resume = result.ID, false
		return result
	}
	first := pair("a")
	changed := pair("b")
	same := pair("b")
	if first.Observations[0].Fields["target"] != "main" || changed.Observations[0].Fields["target"] != "stable" || first.Hits[0].Edition != changed.Hits[0].Edition || changed.Sources[0].HTTP != 200 {
		t.Fatal("original release identity")
	}
	if same.Sources[0].HTTP != 304 || same.Observations[0].ID != changed.Observations[0].ID || same.Observations[0].Captured != changed.Observations[0].Captured {
		t.Fatal("304 did not reuse only checked pointer", same.Sources[0].HTTP)
	}
	changes := library.Diff(first, changed)
	if len(changes) != 2 || changes[0].Kind != "release target changed" || changes[1].Kind != "release tag moved" || changes[1].From != strings.Repeat("a", 40) || changes[1].To != strings.Repeat("b", 40) {
		t.Errorf("unreported reference change %v", changes)
	}
	partial, e := st.Run(changed.Base)
	adjacent, e2 := st.Compare(partial, changed)
	if e != nil || e2 != nil || len(adjacent) != 2 || adjacent[0].Kind != "release tag moved" || adjacent[1].Kind != "coverage recovered" {
		t.Errorf("resume must compare only the missing tag %v", adjacent)
	}
	if len(library.Diff(changed, same)) != 0 {
		t.Error("unchanged GitHub page produced an update")
	}
	old, e := st.Run(first.ID)
	if e != nil || library.Digest(old) != library.Digest(first) {
		t.Error("earlier release drift")
	}
	if status, e := l.Status(); e != nil || status.Used.Attempts != 6 || status.Used.Files != 0 {
		t.Error("wrong attempt count")
	}
	for _, audience := range []string{"share", "local"} {
		bundle, e := st.Bundle(library.Export{Run: first.ID, Revision: st.Revision(), Audience: audience})
		data := string(library.JSON(bundle))
		if e != nil || strings.Contains(data, "Additional release") || strings.Contains(data, "assets/1") || strings.Contains(data, "Archive DOI: ") || strings.Contains(data, "If-Modified-Since") ||
			strings.Contains(data, strings.Repeat("a", 40)) != (audience == "local") {
			t.Fatal("unexpected handoff", audience, e)
		}
	}
}

func TestProjectRevalidationScope(t *testing.T) {
	sc := Scenario{Sources: []string{"github"}, Project: "releases"}
	st, ledger, c, q := simulator(t, sc.Sources)
	original, e := sc.Discover(t.Context(), st, ledger, q, c.now, c.advance)
	if e != nil || !original.Complete || len(original.Hits) != 1 {
		t.Fatal("saved pointer", e)
	}
	tm := fixtureTemplate(t, "github", "releases")
	stored := releaseTime(tm, original)
	x := simulationState{store: st, now: c.now, lists: map[string][]library.Hit{}, release: stored}
	if x.checkRelease(tm).IsZero() {
		t.Fatal("legitimate condition")
	}
	tag := fixtureTemplate(t, "github", "tag")
	if !x.checkRelease(tag).IsZero() || !releaseTime(tag, original).at.IsZero() {
		t.Fatal("validator changed operation")
	}
	if _, e := x.selectedRelease(tag.Query); e == nil {
		t.Fatal("missing release")
	}
	before := c.now()
	valid := http.Header{"Last-Modified": []string{stored.at.Format(http.TimeFormat)}}
	if releaseValidator(tm, valid, before) != stored.validator() {
		t.Fatal("date validation")
	}
	for _, h := range []http.Header{
		{}, {"Last-Modified": {"bad"}}, {"Last-Modified": {before.Add(time.Hour).Format(http.TimeFormat)}},
		{"Last-Modified": {stored.at.Format(http.TimeFormat), stored.at.Format(http.TimeFormat)}},
		{"Cache-Control": {"no-store"}}, {"Cache-Control": {"Private"}}, {"Vary": {"Accept"}},
		{"Set-Cookie": {"not-a-credential"}},
	} {
		if len(h) > 0 && h.Get("Last-Modified") == "" {
			h.Set("Last-Modified", valid.Get("Last-Modified"))
		}
		if releaseValidator(tm, h, before) != "" {
			t.Error("invalid date, retention or visibility")
		}
	}
	for _, edit := range []func(*library.Run){
		func(r *library.Run) { r.Sources[0].Next = "2" },
		func(r *library.Run) { r.Sources[0].Observed = 2 },
		func(r *library.Run) { r.Sources[0].Status = "partial" },
		func(r *library.Run) { r.Sources[0].Validator = "different" },
		func(r *library.Run) { r.Observations[0].Fields["project"] = "other/missing" },
		func(r *library.Run) { r.Observations[0].Updated = "2026-12-01T04:08:00Z" },
		func(r *library.Run) { r.Hits = nil },
	} {
		snapshot, e := st.Run(original.ID)
		if e != nil {
			t.Fatal(e)
		}
		edit(&snapshot)
		if !releaseTime(tm, snapshot).at.IsZero() {
			t.Error("stale or mismatched condition")
		}
	}
	c.t = c.t.Add(3 * time.Minute)
	denied := library.Coverage{HTTP: 304, Status: "partial", Validator: "wrong"}
	if x.reuseRelease(tm, denied).Status != "partial" {
		t.Fatal("mismatched response")
	}
	denied.Validator = stored.validator()
	if e := st.Revoke(original.Hits[0].Edition); e != nil {
		t.Fatal(e)
	}
	if !x.checkRelease(tm).IsZero() || x.reuseRelease(tm, denied).Status != "partial" || len(x.run.Observations) != 0 || len(x.lists) != 0 {
		t.Fatal("resurrected release")
	}
	sc.Base = original.ID
	next, e := sc.Discover(t.Context(), st, ledger, q, c.now, c.advance)
	if e != nil || next.Complete || len(next.Hits) != 0 || next.Sources[0].HTTP == 304 {
		t.Error("rights withdrawal", e, next.Status)
	}
}

func TestProjectCoverage(t *testing.T) {
	for _, mode := range []string{"issues", "since", "", "releases"} {
		t.Run("case"+mode, func(t *testing.T) {
			sc := Scenario{Sources: []string{"github"}, Project: mode}
			st, l, c, q := simulator(t, sc.Sources)
			initial, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !initial.Complete || len(initial.Hits) != 1 {
				t.Fatal("initial", e)
			}
			sc.Base = initial.ID
			c.t = c.t.Add(3 * time.Minute)
			current, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !current.Complete || len(current.Hits) != 1 || initial.Hits[0].Edition != current.Hits[0].Edition {
				t.Fatal("unnecessary edition", e)
			}
			changes := library.Diff(initial, current)
			expect := map[string]string{"issues": "issue state changed", "since": "issue state changed", "": "repository state changed", "releases": "release target changed"}[mode]
			if len(changes) != 1 || changes[0].Kind != expect {
				t.Fatal("missed edit", changes)
			}
			if mode == "since" && (current.Sources[0].Skipped != 1 || current.Sources[0].Observed != 2) {
				t.Error("raw counts")
			}
			absent := current
			absent.Hits = nil
			absent.Observations = nil
			gone := library.Diff(initial, absent)
			if len(gone) != 1 || gone[0].Kind != "not observed this run" {
				t.Error("deletion inferred")
			}
			if state, e := l.Status(); e != nil || state.Used.Attempts != 2 {
				t.Fatal("wrong debits")
			}
		})
	}
	for _, sc := range []Scenario{{Project: "pin", Sources: []string{"github"}, Scheduled: true}, {Project: "issues", Sources: []string{"crossref"}}, {Project: "other/repo", Sources: []string{"github"}}} {
		if _, e := sc.Preview(); e == nil {
			t.Fatal("unauthorized project")
		}
	}
}

func TestProjectCalendar(t *testing.T) {
	for _, mode := range []string{"since", "pin"} {
		sc := Scenario{Sources: []string{"github"}, Project: mode}
		st, l, c, q := simulator(t, sc.Sources)
		q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"project": mode}
		q, e := st.Save(q)
		if e != nil {
			t.Fatal(e)
		}
		before, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		preview, e := (ScheduleRequest{Run: before.ID, Period: "daily", Hour: 8, Attempts: 3, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
		if mode == "pin" {
			if e == nil {
				t.Fatal("unattended tag read")
			}
			continue
		}
		if e != nil || len(preview.Templates) != 1 || preview.Templates[0].Query.Op != "since" || preview.Templates[0].Query.From != "2026-12-08" || preview.Templates[0].Query.To != "2026-12-13" {
			t.Fatal("missing two-day overlap", e, preview.Templates)
		}
		v, e := st.Register(preview.Proposed)
		if e != nil {
			t.Fatal(e)
		}
		c.t = c.t.Add(3 * time.Minute)
		first, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
		if e != nil || !first.Complete || first.Observations[0].Fields["project_state"] != "closed" || first.Sources[0].Skipped != 1 || first.Sources[0].Clock != "updated" {
			t.Fatal("issue update", e, first.Sources)
		}
		c.t = c.t.Add(3 * time.Minute)
		gone, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
		if e != nil || !gone.Complete || len(gone.Hits) != 0 || gone.Sources[0].From != "2026-12-11" || gone.Sources[0].To != "2026-12-14" {
			t.Fatal("stale activity", e, gone.Sources)
		}
		if state, e := l.Status(); e != nil || state.Used.Attempts != 3 || state.Used.Files != 0 || state.Automatic != 94 {
			t.Error("calendar allowance")
		}
	}
}
