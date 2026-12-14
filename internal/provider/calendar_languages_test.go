// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"testing"
	"time"
)

func TestCalendarLanguageCoverage(t *testing.T) {
	for _, source := range []string{"openaire", "stack"} {
		for _, period := range []string{"daily", "weekly"} {
			t.Run(source+"/"+period, func(t *testing.T) {
				sc := Scenario{Sources: []string{source}, Bilingual: true}
				st, l, c, q := simulator(t, sc.Sources)
				q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"bilingual": "true"}
				q, e := st.Save(q)
				if e != nil {
					t.Fatal(e)
				}
				before, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil {
					t.Fatal(e)
				}
				preview, e := (ScheduleRequest{Run: before.ID, Period: period, Hour: 8, Attempts: 3, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
				if e != nil || len(preview.Templates) != 2 {
					t.Fatal("preview", e)
				}
				v, e := st.Register(preview.Proposed)
				if e != nil {
					t.Fatal(e)
				}
				en, _ := routeKey(preview.Templates[0])
				tr, _ := routeKey(preview.Templates[1])
				if en == tr || preview.Templates[0].Query.Language != "en" || preview.Templates[1].Query.Language != "tr" {
					t.Fatal("pair")
				}
				var selected []string
				for i := 0; i < 4; i++ {
					if i == 1 {
						missing, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
						if e != nil || missing.Complete || len(missing.Sources) != 2 || missing.Sources[0].Attempts != 0 || missing.Sources[1].Attempts != 0 || missing.Sources[0].Route != tr {
							t.Fatal("empty step", e, missing.Sources)
						}
					}
					c.t = c.t.Add(3 * time.Minute)
					now := c.now()
					r, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
					if e != nil || r.Complete || len(r.Sources) != 2 || c.now().Sub(now) > time.Minute {
						t.Fatal("pace", e, r.Status)
					}
					if source == "openaire" && period == "weekly" && i >= 2 && (len(r.Observations) != 1 || r.Observations[0].Fields["date"] != "2025-10" || r.Sources[0].From != "2025-01-01") {
						t.Fatal("year rollover")
					}
					if r.Sources[1].Attempts != 0 || r.Sources[1].Checkpoint != "unchanged" || r.Sources[1].Status == "empty" {
						t.Fatal("missing gap")
					}
					for _, a := range r.Sources {
						if a.Attempts == 1 && a.Status != "ok" && a.Status != "empty" {
							t.Fatal("scheduled selection", a.Status, a.Reason)
						}
						if a.Attempts == 1 {
							selected = append(selected, a.Route)
						}
					}
				}
				if state, e := l.Status(); e != nil || state.Used.Attempts != 5 || state.Automatic != 92 || state.Used.Files != 0 {
					t.Error("shared allowance", e)
				}
				if len(selected) != 4 || selected[0] != en || selected[1] != tr || selected[0] == selected[1] || selected[0] != selected[2] || selected[1] != selected[3] {
					t.Error("starved language", len(selected))
				}
			})
		}
	}
}

func TestCalendarLanguageOrder(t *testing.T) {
	sc := Scenario{Sources: []string{"stack", "crossref", "openaire"}, Scheduled: true, Bilingual: true, due: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	first, e := sc.Preview()
	if e != nil || len(first) != 6 {
		t.Fatal("initial order", e, len(first))
	}
	sc.lastAttempt = map[string]string{}
	for _, i := range []int{0, 2, 5} {
		sc.lastAttempt[first[i].Query.Provider], _ = routeKey(first[i])
	}
	second, e := sc.Preview()
	if e != nil || len(first) != len(second) {
		t.Fatal("rotated order", e)
	}
	for i, index := range []int{1, 0, 2, 3, 4, 5} {
		if first[index].URL() != second[i].URL() {
			t.Error("source priority or terms changed", i)
		}
	}
	sc.Scheduled = false
	manual, e := sc.Preview()
	if e != nil || manual[0].Query.Language != "en" || manual[4].Query.Language != "en" {
		t.Fatal("changed manual priorities")
	}
}
