package validation

import (
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"slices"
	"testing"
	"time"
)

func TestWindows(t *testing.T) {
	now := time.Date(2026, 11, 2, 16, 0, 0, 0, time.UTC)
	s := library.Schedule{Owner: "one", Library: "l", Lineage: "q", Zone: "America/Chicago", Period: "daily", Next: now.Add(-5 * 24 * time.Hour), Expires: now.AddDate(0, 0, 30), Grant: "g", Attempts: 48}
	if n, e := s.Due(now, "one", "l", "g", 4); n != 4 || e != nil {
		t.Fatal(n, e)
	}
	if n, e := s.Due(now, "one", "l", "g", 4); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	s.Grant = ""
	if _, e := s.Due(now.AddDate(0, 0, 1), "one", "l", "g", 48); e == nil {
		t.Fatal("revocation")
	}
	old := library.Window{Source: "a", Query: "q", Until: now, Checked: now, IDs: []string{"x"}}
	next := library.Window{Source: "a", Query: "q", Until: now.AddDate(0, 0, 1), Checked: now.AddDate(0, 0, 1), IDs: []string{"y"}}
	if old.Commit(next, "ok", true) || !old.Until.Equal(now) {
		t.Fatal("rollover")
	}
	next.Cursor = "next"
	next.CursorExpiry = now.Add(time.Hour)
	if old.Commit(next, "partial", false) || !old.Until.Equal(now) {
		t.Fatal("partial")
	}
	f, c := old.Resume(now.Add(2*time.Hour), "index")
	if c != "" || !f.Equal(now.Add(-48*time.Hour)) {
		t.Fatal("expired cursor")
	}
	if library.Attention(nil, []string{"x", "x", "x"}, 10, true).State != "insufficient" || library.Attention(nil, []string{"x", "y", "z"}, 10, false).State != "comparison suppressed" {
		t.Fatal("attention")
	}
}
func TestGraph(t *testing.T) {
	nodes := []string{}
	for i := 0; i < 60; i++ {
		nodes = append(nodes, fmt.Sprintf("n%d", i))
	}
	seen := map[string]bool{}
	graph, e := library.Expand([]string{"n0", "alias", "n4"}, 2, map[string]string{"alias": "n0"}, 20, time.Now, func(id, d string) ([]string, error) {
		k := id + d
		if seen[k] {
			t.Fatal(k)
		}
		seen[k] = true
		var list []string
		for i := 1; i <= 12; i++ {
			list = append(list, nodes[(slices.Index(nodes, id)+i)%59])
		}
		return append(list, "alias"), nil
	})
	if e != nil || len(graph.Frontier) == 0 || len(graph.Edges) != 100 || graph.Requests > 20 || len(graph.Nodes) > 50 || slices.Contains(graph.Nodes, "n59") {
		t.Fatal(e, graph)
	}
	for _, edge := range graph.Edges {
		if edge.Source == edge.Target || edge.Via == "related" && edge.Relation == "cites" {
			t.Fatal(edge)
		}
	}
}
func TestWatch(t *testing.T) {
	data, _ := load(t)
	for _, outage := range []bool{false, true} {
		t.Run(fmt.Sprintf("outage=%v", outage), func(t *testing.T) {
			st := db(t)
			start := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
			at := start
			st.Now = func() time.Time { return at }
			q, e := st.Save(library.Question{Original: "Synthetic change stream", Mode: "any"})
			if e != nil {
				t.Fatal(e)
			}
			var prev library.Run
			var hit []library.Hit
			expected := map[string]transition{}
			var imported []library.Input
			for _, v := range data.Events {
				if v.Kind != "new publication" && v.Kind != "older newly found" {
					hit = append(hit, library.Hit{Edition: "v1-" + v.ID, Family: v.ID, Source: "fixture", Status: "unchecked", Lane: "research"})
				}
				for _, prefix := range []string{"v1-", "v2-"} {
					imported = append(imported, library.Input{Meta: library.Edition{ID: prefix + v.ID, Native: prefix + v.ID, Source: "fixture", Title: v.ID, Work: v.ID, Rights: library.ExampleRights()}})
				}
				if _, ok := expected[v.ID]; ok {
					t.Fatal("duplicate transition key")
				}
				expected[v.ID] = v
			}
			if _, e = st.Import(imported); e != nil {
				t.Fatal(e)
			}
			seen := map[string]time.Time{}
			controls := map[string]bool{}
			var completed string
			var through time.Time
			var manual []time.Duration
			alertCount := func() int {
				var n int
				if err := st.DB.QueryRow("select count(*) from alert").Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			for day, state := range data.States {
				at = start.Add(time.Duration(day) * 24 * time.Hour)
				if at.Format(time.DateOnly) != state.Cutoff {
					t.Fatal("clock drift")
				}
				c := library.Coverage{Source: "fixture", Route: "daily", Fingerprint: state.Etag, Validator: state.Etag, Clock: "index", Status: "ok", To: at.Format(time.RFC3339)}
				if completed != "" {
					c.From = through.Add(-48 * time.Hour).Format(time.RFC3339)
				}
				if outage && state.Failed {
					c.Status = "unavailable"
					c.Reason = "no response"
				}
				if outage && state.Truncated {
					c.Status = "truncated"
					c.Reason = "page cap"
					c.Next = "pending"
				}
				save := func(h []library.Hit) library.Run {
					initial := time.Now()
					snap := library.Run{Mode: "simulation", Base: prev.ID, Hits: slices.Clone(h), Sources: []library.Coverage{c}}
					next, err := st.Freeze(q, snap)
					if err != nil {
						t.Fatal(err)
					}
					if len(library.Diff(next, next)) != 0 {
						t.Fatal("self diff")
					}
					if len(next.Windows) != 1 {
						t.Fatal("missing window")
					}
					row, err := st.Progress(next.Lineage, c.Route)
					if err != nil {
						t.Fatal(err)
					}
					if c.Status != "ok" {
						if next.Complete || row.Run != completed || next.Windows[0].Gap == "" {
							t.Fatal("coverage advanced on error")
						}
					} else {
						if !next.Complete || row.Run != next.ID || row.Validator != state.Etag {
							t.Fatal("missing checkpoint")
						}
						completed = next.ID
						through = at
					}
					alertCount()
					manual = append(manual, time.Since(initial))
					return next
				}
				if c.Status != "ok" {
					prev = save(nil)
					continue
				}
				for _, v := range data.Events {
					if _, ok := seen[v.ID]; ok || v.Day > day {
						continue
					}
					seen[v.ID] = at
					switch v.Kind {
					case "new publication", "older newly found":
						date := "2025-01-01"
						if v.Kind == "new publication" {
							date = start.AddDate(0, 0, v.Day).Format(time.DateOnly)
						}
						hit = append(hit, library.Hit{Edition: "v1-" + v.ID, Family: v.ID, Source: "fixture", Date: date, Lane: "research"})
					case "new edition":
						hit = append(hit, library.Hit{Edition: "v2-" + v.ID, Family: v.ID, Source: "fixture", Lane: "research"})
					default:
						for i := range hit {
							if hit[i].Family == v.ID {
								hit[i].Status = v.Kind
							}
						}
					}
				}
				prev = save(hit)
				before := alertCount()
				// Replay each frozen non-event in its overlap pass. Route rank and
				// capture order can change while the observations remain identical.
				for round := 0; round < 2; round++ {
					replay := slices.Clone(hit)
					if round == 1 {
						slices.Reverse(replay)
					}
					for _, negative := range data.NonEvents {
						if negative.Overlap != round || negative.Day > day {
							continue
						}
						key := fmt.Sprintf("%s/%d", negative.ID, round)
						if controls[key] {
							continue
						}
						if v, ok := expected[negative.ID]; !ok || v.Day != negative.Day {
							t.Fatal("orphan control")
						}
						matched := false
						for i := range replay {
							if replay[i].Family == negative.ID {
								matched = true
								replay[i].Score = fmt.Sprint(i + 1)
								replay[i].Why = fmt.Sprintf("overlap %d", round)
							}
						}
						if !matched {
							t.Fatal("unexercised non-event")
						}
						controls[key] = true
					}
					prev = save(replay)
					if alertCount() != before {
						t.Fatal("repeat from unchanged overlap", day, round)
					}
				}
			}
			if len(controls) != 240 || len(seen) != 120 {
				t.Fatal("incomplete exercise", len(controls), len(seen))
			}
			correct, total, notices, retractions, gaps, recovered := 0, 0, 0, 0, 0, 0
			var lag, indexToSeen, seenToInbox, full []time.Duration
			before := 0
			ids := map[string]bool{}
			for {
				items, next, err := st.AlertPage(before, 23)
				if err != nil {
					t.Fatal(err)
				}
				for _, a := range items {
					if ids[a.ID] || a.Observation == "" {
						t.Fatal("alert replay or missing evidence")
					}
					ids[a.ID] = true
					k := a.Change.Kind
					if k == "coverage gap" {
						gaps++
						continue
					}
					if k == "coverage recovered" {
						recovered++
						continue
					}
					total++
					v, ok := expected[a.Change.Family]
					if !ok || v.Kind != k {
						t.Errorf("unexpected %s for %s, expected %s", k, a.Change.Family, v.Kind)
						continue
					}
					if k == "retracted" {
						retractions++
					}
					if slices.Contains([]string{"corrected", "retracted", "reinstated", "concern", "superseded"}, k) {
						notices++
					}
					when, err := time.Parse(time.RFC3339, a.At)
					if err != nil {
						t.Fatal(err)
					}
					available := start.Add(time.Duration(v.Available) * time.Hour)
					if when.Before(available) || when.Before(seen[v.ID]) {
						t.Fatal("impossible timing")
					}
					lag = append(lag, time.Duration(v.Lag)*time.Hour)
					indexToSeen = append(indexToSeen, seen[v.ID].Sub(available))
					seenToInbox = append(seenToInbox, when.Sub(seen[v.ID]))
					full = append(full, when.Sub(available))
					due := v.Day
					if outage {
						for due < len(data.States) && (data.States[due].Failed || data.States[due].Truncated) {
							due++
						}
					}
					if when != start.AddDate(0, 0, due) {
						t.Error("missed first complete interval", v.ID)
					}
					correct++
					delete(expected, v.ID)
				}
				if next == 0 {
					break
				}
				before = next
			}
			if len(ids) != alertCount() {
				t.Fatal("history incomplete")
			}
			if total != 120 || correct != 120 || notices != 30 || retractions != 6 || len(expected) != 0 {
				t.Fatalf("correct %d/%d, notices %d, retractions %d, missed %d", correct, total, notices, retractions, len(expected))
			}
			if outage && (gaps != 2 || recovered != 2) || !outage && gaps+recovered != 0 {
				t.Fatal("coverage transitions", gaps, recovered)
			}
			report(t, "event to deposit", lag)
			report(t, "availability to observation", indexToSeen)
			report(t, "observation to inbox (synthetic clock)", seenToInbox)
			report(t, "availability to inbox", full)
			report(t, "freeze to visible inbox (elapsed)", manual)
			if !outage && full[113] > 26*time.Hour || manual[len(manual)-1] > 2*time.Minute {
				t.Fatal("timing")
			}
			t.Logf("Precision %d/%d recall %d/120. Notices %d/30, retractions %d/6. Non-events %d/240, false alerts 0/12 topic-weeks. Gaps %d, recoveries %d, censored 0.", correct, total, correct, notices, retractions, len(controls), gaps, recovered)
		})
	}
}
