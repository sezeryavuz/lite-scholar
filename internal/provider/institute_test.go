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

func TestInstituteQueries(t *testing.T) {
	for _, op := range []string{"identify", "sets", "pages", "resolve"} {
		tm := fixtureTemplate(t, "oai_demo", op)
		if tm.Host != instituteHost || tm.Path != "/oai" || tm.Cadence != 5*time.Second || tm.Cap != 4 || tm.MaxBytes != library.MiB || tm.File || tm.Credits != 0 || strings.Contains(tm.URL(), "shade") {
			t.Fatal("scope", op)
		}
		edits := []func(*Query){
			func(q *Query) { q.Language = "tr" }, func(q *Query) { q.Tag = "unrelated" },
			func(q *Query) { q.Terms = "private" }, func(q *Query) { q.Page++ }, func(q *Query) { q.Cursor = instituteCursor },
			func(q *Query) { q.ID = "oai:example.org:701" }, func(q *Query) { q.Clock = "updated" }, func(q *Query) { q.To = "2026-12-31" },
			func(q *Query) { q.From = "2026-12-01T12:00:00Z" }, func(q *Query) { q.Provider = "oai" },
		}
		for i, edit := range edits {
			q := tm.Query
			edit(&q)
			if _, e := Translate(q); e == nil {
				t.Error("selection applied outside scope", op, i)
			}
		}
		next, e := Follow(tm, instituteCursor)
		if op == "pages" {
			if e != nil || next.URL() != instituteBase+"?resumptionToken=field%2B2%2F&verb=ListRecords" || next.Query.From != tm.Query.From || next.Query.To != tm.Query.To || next.Query.Terms != instituteFilter {
				t.Fatal("continuation authority", e)
			}
			for _, bad := range []string{"", "field", "https://example.org/wrong", "field+2/\n", "catalogue+2/", "//host", "newtoken"} {
				if _, err := Follow(tm, bad); err == nil {
					t.Error("unissued continuation")
				}
			}
		} else if e == nil {
			t.Error("unexpected continuation")
		}
	}
	for _, bad := range []Scenario{
		{Sources: []string{"oai_demo"}, Collection: "field:other"},
		{Sources: []string{"oai_demo"}, Collection: "record", TwoPages: true, PageGap: "oai_demo"},
		{Sources: []string{"doaj"}, Collection: "record"},
		{Sources: []string{"oai"}},
	} {
		if _, e := bad.Preview(); e == nil {
			t.Error("scope")
		}
	}
}

func TestInstituteHistory(t *testing.T) {
	for _, delay := range []int{120, 301} {
		t.Run(fmt.Sprint(delay), func(t *testing.T) {
			sc := Scenario{Sources: []string{"oai_demo"}, TwoPages: true, PageGap: "oai_demo"}
			st, l, c, q := simulator(t, sc.Sources)
			run := func() library.Run {
				t.Helper()
				r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil || len(r.Sources) != 4 {
					t.Fatal("four routes", e, r.Status, len(r.Sources))
				}
				sc.Base = r.ID
				for _, denied := range []string{"CANARY", "example.invalid", "ignored.pdf", "Shade over orchards", "Öğle ölçümleri", "Silt transport", "Excluded collection"} {
					if strings.Contains(string(library.JSON(r)), denied) {
						t.Error("retained field", denied)
					}
				}
				return r
			}
			first := run()
			if first.Complete || len(first.Hits) != 1 || len(first.Observations) != 1 || len(first.Windows) != 3 || first.Sources[3].HTTP != 429 || first.Sources[2].Observed != 2 || first.Sources[2].Skipped != 1 || first.Sources[3].Checkpoint != "unchanged" {
				for _, s := range first.Sources {
					t.Log(s.Operation, s.HTTP, s.Attempts, s.Observed, s.Skipped, s.Status, s.Reason)
				}
				t.Fatal("unreported gap", len(first.Hits), len(first.Observations), len(first.Windows))
			}
			for i, v := range []string{"identify", "sets", "pages", "pages"} {
				s := first.Sources[i]
				if s.Operation != v || s.Attempts != 1 || s.Source != "oai_demo" {
					t.Error("receipt", i)
				}
			}
			if !strings.HasSuffix(first.Sources[2].Request, "?from=2026-12-01&metadataPrefix=oai_dc&set=field%3Acanopy&until=2026-12-10&verb=ListRecords") {
				t.Error("set/date request")
			}
			c.t = c.t.Add(time.Duration(delay) * time.Second)
			sc.Resume, sc.PageGap = true, ""
			later, e := sc.ForRecovery(st)
			if e != nil {
				t.Fatal(e)
			}
			next, previous, e := later.Pending()
			if e != nil || len(next) != 1 || previous != map[int]int{120: 3, 301: 2}[delay] || (next[0].Query.Page == 1) != (delay < 300) {
				t.Fatal("recovery preview", e, previous, len(next))
			}
			after := run()
			if !after.Complete || len(after.Hits) != 2 || len(after.Observations) != 2 || after.Sources[0].Attempts+after.Sources[1].Attempts != 0 || after.Sources[3].Attempts != 1 || after.Sources[2].Attempts != map[int]int{120: 0, 301: 1}[delay] {
				t.Fatal("repeat or loss", after.Status, len(after.Hits), after.Sources[2].Attempts, after.Sources[3].Reason)
			}
			if after.Sources[3].Request != instituteBase+"?resumptionToken=field%2B2%2F&verb=ListRecords" {
				t.Fatal("mixed arguments", after.Sources[3].Request)
			}
			for i, o := range after.Observations {
				m, e := st.Edition(o.Edition)
				if e != nil || m.Rights.Quote || m.Rights.Retrieve || m.Bytes != 0 || m.DOI != "" || o.Fields["set"] != instituteSet || o.Fields["institution"] != instituteName || o.Fields["reported_doi"] == "" || o.Fields["local_match"] != []string{"title", "subject"}[i] || o.Fields["date"] != "2024-03" || o.Fields["language"] != []string{"en", "tr"}[i] || o.Fields["oai_id"] != o.Native || o.Assertions["datestamp"].Path != "ListRecords/record/header/datestamp" || o.Fields["datestamp"] != []string{"2026-12-01", "2026-12-10"}[i] || !strings.HasPrefix(m.Link, "https://archive.example.org/handle/0000/") {
					t.Fatal("identity, date or permission", e, i)
				}
			}
			scope := after.Windows[2]
			if scope.Hi != "2026-12-10" || scope.Through != "2026-12-10" || len(scope.IDs) != 3 || scope.Gap != "" {
				t.Fatal("incomplete watermark", scope.Hi, scope.Through, len(scope.IDs), scope.Gap)
			}
			sc.Resume = false
			c.t = c.t.Add(2 * time.Minute)
			// After interruption the comparison uses the last successful record,
			// while preserving the original and the failed snapshot.
			sc.Offline = sc.Sources
			gap, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || gap.Complete || len(gap.Sources) != 3 || gap.Sources[0].HTTP != 429 || gap.Sources[1].Attempts+gap.Sources[2].Attempts != 0 {
				t.Fatal("unverified collection read", e, len(gap.Sources))
			}
			sc.Offline, sc.Base = nil, gap.ID
			c.t = c.t.Add(2 * time.Minute)
			updated := run()
			if !updated.Complete || len(updated.Hits) != 1 || len(updated.Sources[3].CatalogRecords) != 1 || !updated.Sources[3].CatalogRecords[0].Deleted || updated.Windows[2].Hi != "2026-12-10" || len(updated.Windows[2].IDs) != 3 {
				t.Fatal("lost deleted header", updated.Status, len(updated.Hits))
			}
			changes, e := st.Compare(gap, updated)
			if e != nil || len(changes) != 2 || !slices.ContainsFunc(changes, func(v library.Change) bool {
				return v.Kind == "catalog entry removed" && v.Edition == after.Observations[1].Edition
			}) {
				t.Error("deletion meaning", e, changes)
			}
			m, e := st.Edition(after.Observations[1].Edition)
			if e != nil || m.Status != "unchecked" || !slices.ContainsFunc(after.Hits, func(h library.Hit) bool { return h.Edition == m.ID && h.Status == m.Status }) {
				t.Fatal("prior status changed", e, m.Status)
			}
			if earlier, e := st.Run(after.ID); e != nil || library.Digest(earlier) != library.Digest(after) {
				t.Error("damaged earlier run")
			}
			state, e := l.Status()
			if e != nil || state.Used.Attempts != map[int]int{120: 10, 301: 11}[delay] || state.Used.Files != 0 {
				t.Error("balance", state.Used.Attempts)
			}
		})
	}
}
