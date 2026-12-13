// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func TestInstituteClock(t *testing.T) {
	for _, mode := range []string{"record", ""} {
		t.Run("mode-"+mode, func(t *testing.T) {
			sc := Scenario{Sources: []string{"oai_demo"}, Collection: mode}
			st, l, c, q := simulator(t, sc.Sources)
			q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"collection": mode}
			q, err := st.Save(q)
			if err != nil {
				t.Fatal(err)
			}
			first, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if err != nil || !first.Complete || len(first.Sources) != 3 || len(first.Hits) != map[string]int{"record": 1, "": 2}[mode] {
				t.Fatal("initial routes", err, first.Status, len(first.Hits))
			}
			if mode == "record" && (first.Observations[0].Native != instituteRecord || first.Observations[0].Fields["local_match"] != "identifier" || first.Observations[0].Assertions["date"].Path != "GetRecord/record/metadata/oai_dc:dc/dc:date") {
				t.Error("cross-record resolution")
			}
			preview, err := (ScheduleRequest{Run: first.ID, Period: "daily", Hour: 8, Attempts: 3, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
			if err != nil || len(preview.Templates) != 3 {
				t.Fatal("calendar", err)
			}
			v, err := st.Register(preview.Proposed)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				c.t = c.t.Add(6 * time.Minute)
				r, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
				if e != nil || !r.Complete || len(r.Sources) != 3 {
					t.Fatal("step", i, e, r.Status)
				}
				receipt := r.Sources[2]
				if mode == "record" {
					if receipt.Operation != "resolve" || len(r.Hits) != 1 || r.Hits[0].Edition != first.Hits[0].Edition {
						t.Error("different authority")
					}
				} else {
					if receipt.From != []string{"2026-12-08", "2026-12-11"}[i] || receipt.To != []string{"2026-12-13", "2026-12-14"}[i] || receipt.Clock != "datestamp" || receipt.Status != []string{"ok", "empty"}[i] || len(receipt.CatalogRecords) != 1-i || len(r.Hits) > 0 {
						t.Error("date overlap", receipt.From, receipt.To, receipt.Status)
					}
				}
			}
			balance, e := l.Status()
			if e != nil || balance.Used.Attempts != 9 || balance.Automatic != 90 || balance.Used.Files != 0 {
				t.Error("debits")
			}
			if l.SetOperator(policy.Bound{Routes: map[string]policy.Rule{"oai_demo": {Disabled: true}}}) != nil {
				t.Fatal("off switch")
			}
			c.t = c.t.Add(time.Hour)
			r, e := Step(t.Context(), st, l, v.ID, "owner", time.Time{}, nil, c.advance)
			if e == nil && r.Complete {
				t.Error("unreported policy change")
			}
			final, e := l.Status()
			if e != nil || final.Used.Attempts != 9 {
				t.Error("off switch charged")
			}
		})
	}
}
