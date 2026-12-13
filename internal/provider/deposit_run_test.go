// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestDepositRefresh(t *testing.T) {
	for _, id := range []string{"datacite", "zenodo"} {
		t.Run(id, func(t *testing.T) {
			sc := Scenario{Sources: []string{id}, Bilingual: true}
			st, l, c, q := simulator(t, sc.Sources)
			discover := func() library.Run {
				r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil {
					t.Fatal(e)
				}
				return r
			}
			base := discover()
			if !base.Complete || len(base.Hits) != 1 || len(base.Sources) != 2 || len(base.Observations) != 2 || base.Hits[0].Lane != "data" || base.Hits[0].Votes[id] != 1 {
				t.Fatal("duplicate or missing edition", len(base.Hits), base.Status)
			}
			original := base.Hits[0].Edition
			v2, e := st.Edition(original)
			if e != nil || v2.Version != "2" || v2.DOI == "" || v2.Hash != "" || v2.Rights.Retrieve || v2.Rights.Quote {
				t.Fatal("unearned permission", e)
			}
			want := 2
			if id == "zenodo" {
				want = 4
			}
			sc.Base, sc.AttemptLimit = base.ID, 1
			cut := discover()
			if cut.Complete || len(cut.Sources) != 1+want || cut.Sources[0].Operation != "resolve" || cut.Sources[0].Attempts != 1 || cut.Sources[1].Attempts != 0 || len(cut.Hits) != 1 || cut.Hits[0].Edition != original {
				t.Fatal("pinned lookup", len(cut.Sources), len(cut.Hits), cut.Status)
			}
			sc.Base, sc.AttemptLimit, sc.Resume = cut.ID, 0, true
			bound, e := sc.ForRecovery(st)
			if e != nil {
				t.Fatal(e)
			}
			pending, kept, e := bound.Pending()
			if e != nil || kept != 1 || len(pending) != want {
				t.Fatal("pending", kept, len(pending), e)
			}
			for _, x := range pending {
				if x.Query.Op != "search" || x.File {
					t.Fatal("unexpected recovery route")
				}
			}
			after := discover()
			if !after.Complete || !after.Sources[0].Preserved || len(after.Hits) != 2 {
				t.Fatal("retry", len(after.Hits), after.Status)
			}
			for _, h := range after.Hits {
				m, e := st.Edition(h.Edition)
				if e != nil || h.Lane != "data" || m.Work != v2.Work || m.Hash != "" || m.Original != "" || h.Edition != original && (m.DOI == v2.DOI || m.Version != "3") {
					t.Fatal("version collapse", e)
				}
			}
			report, e := st.Findings(after, st.Revision())
			if e != nil || len(report.Dates) != 2 || len(report.Families) != 1 || report.Independent != 0 || report.StudyCount != 0 {
				t.Fatal("study accounting", e, len(report.Dates), len(report.Families), report.StudyCount)
			}
			for _, row := range report.Dates {
				if row.Changed == "" || row.Publication == "" || row.Changed == row.Publication || id == "datacite" && (row.Publication != "2024" || row.Registered != "2026-12-05T10:30:00Z") {
					t.Fatal("timeline", row)
				}
			}
			state, e := l.Status()
			if e != nil || state.Used.Attempts != 3+want || state.Used.Files != 0 || state.Used.Credits != 0 {
				t.Fatal("debits", state.Used, e)
			}
			old, e := st.Run(base.ID)
			if e != nil || library.Digest(old) != library.Digest(base) {
				t.Fatal("changed prior snapshot", e)
			}
		})
	}
}

func TestDepositCalendar(t *testing.T) {
	sc := Scenario{Sources: []string{"datacite", "zenodo"}}
	st, l, c, q := simulator(t, sc.Sources)
	base, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !base.Complete {
		t.Fatal(e, base.Status)
	}
	request := ScheduleRequest{Run: base.ID, Hour: 9, Zone: "UTC", Period: "daily", Attempts: 6}
	preview, e := request.Preview(st, l, "owner", c.now())
	if e != nil || len(preview.Templates) != 3 {
		t.Fatal("templates", e, len(preview.Templates))
	}
	sub, e := st.Register(preview.Proposed)
	if e != nil {
		t.Fatal(e)
	}
	tick := func(unavailable ...string) library.Run {
		r, e := Step(t.Context(), st, l, sub.ID, "owner", time.Time{}, unavailable, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	first := tick()
	if !first.Complete || len(first.Windows) != 3 {
		t.Fatal(first.Status, len(first.Windows))
	}
	for _, p := range first.Windows {
		if p.Basis == "updated" && (p.From != "2026-11-14" || p.Through != "2026-12-13" || !strings.HasPrefix(p.Hi, "2026-12-")) {
			t.Fatal("update clock", p)
		}
		if p.Basis == "publication" && (p.Source != "zenodo" || p.From != "2026-12-07" || p.Hi != "2026-12-11") {
			t.Fatal("recent clock", p)
		}
	}
	gap := tick("datacite")
	if gap.Complete {
		t.Fatal("missing update became complete")
	}
	hold := tick()
	if hold.Complete || hold.Sources[0].Source != "datacite" || hold.Sources[0].Reason != "cooldown" || hold.Sources[0].Attempts != 0 {
		t.Fatal("calendar advanced trusted clock")
	}
	if e := c.advance(t.Context(), 2*time.Minute); e != nil {
		t.Fatal(e)
	}
	next := tick()
	if !next.Complete || len(next.Windows) != 3 {
		for _, v := range next.Sources {
			t.Log(v.Source, v.Status, v.Reason, v.From, v.To)
		}
		t.Fatal("recovery", next.Status)
	}
	for _, p := range next.Windows {
		if p.Through != "2026-12-16" || p.Source == "datacite" && (p.From != "2026-12-11" || p.Previous != first.ID || p.Hi != "2026-12-12T08:00:00Z") || p.Source == "zenodo" && p.Basis == "updated" && (p.From != "2026-12-13" || p.Previous != hold.ID || p.Hi != "") {
			t.Fatal("overlap", p)
		}
	}
}

func TestDepositBilingualCeiling(t *testing.T) {
	sc := Scenario{Sources: []string{"zenodo"}, Bilingual: true}
	st, l, c, q := simulator(t, sc.Sources)
	step := func() library.Run {
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	initial := step()
	sc.Base = initial.ID
	first := step()
	if first.Complete || len(first.Sources) != 5 || first.Sources[4].Attempts != 0 || first.Sources[4].Status != "partial" {
		t.Fatal("uncovered Turkish update must remain a gap", first.Status, len(first.Sources))
	}
	sc.Base, sc.Resume = first.ID, true
	bound, e := sc.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	work, kept, e := bound.Pending()
	if e != nil || kept != 4 || len(work) != 1 || work[0].Query.Language != "tr" || work[0].Query.Clock != "updated" {
		t.Fatal("wrong pending route", e, kept, len(work))
	}
	last := step()
	if !last.Complete || len(last.Hits) != 2 || len(last.Observations) != 9 || len(last.Sources) != 5 {
		t.Fatal(last.Status, len(last.Hits), len(last.Observations))
	}
	for i, v := range last.Sources {
		if (v.Attempts == 1) != (i == 4) || v.Preserved != (i < 4) {
			t.Fatal("unexpected debit or preservation", i, v.Attempts, v.Preserved)
		}
	}
	if state, e := l.Status(); e != nil || state.Used.Attempts != 7 || state.Used.Files != 0 {
		t.Fatal("repeated successful request", e)
	}
}
