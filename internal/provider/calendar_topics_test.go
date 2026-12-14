// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"testing"
	"time"
)

func TestDailyCoverageComparison(t *testing.T) {
	for _, fault := range []bool{false, true} {
		sc := Scenario{Sources: []string{"hn_search"}, Bilingual: true}
		st, l, c, q := simulator(t, sc.Sources)
		q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"bilingual": "true"}
		q, e := st.Save(q)
		if e != nil {
			t.Fatal(e)
		}
		base, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil || !base.Complete {
			t.Fatal("base", e)
		}
		preview, e := (ScheduleRequest{Run: base.ID, Period: "daily", Hour: 8, Attempts: 8, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
		if e != nil {
			t.Fatal(e)
		}
		v, e := st.Register(preview.Proposed)
		if e != nil {
			t.Fatal(e)
		}
		// Move only the test clock. Calendar occurrences do not grant an
		// installation a fresh balance or alter its reset time.
		for i := range 14 {
			c.t = c.t.Add(24 * time.Hour)
			var down []string
			if i == 3 && fault {
				down = []string{"hn_search"}
			}
			r, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, down, c.advance)
			if e != nil || r.Complete != (down == nil) || len(r.Sources) != len(preview.Templates) {
				t.Fatalf("fault=%t i=%d err=%v complete=%t sources=%d", fault, i, e, r.Complete, len(r.Sources))
			}
			status, e := l.Status()
			if e != nil || status.Used.Auto == 0 || status.Used.Auto != status.Used.Attempts || status.Used.Files != 0 {
				t.Fatal(status.Used, e)
			}
			if i != 13 {
				continue
			}
			f, e := st.Findings(r, st.Revision())
			got := f.Attention
			if e != nil || got.Samples != 7 || (got.Reason != "") != fault || (got.Prior == 7) == fault {
				t.Fatalf("fault=%t err=%v current=%d previous=%d reason=%s", fault, e, got.Samples, got.Prior, got.Reason)
			}
		}
	}
}
