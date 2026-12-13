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
		st := db(t)
		q, e := st.Save(library.Question{Original: "Synthetic change stream", Mode: "any"})
		if e != nil {
			t.Fatal(e)
		}
		start := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
		var prev library.Run
		var hours []int
		applied := map[string]bool{}
		var hit []library.Hit
		for _, v := range data.Events {
			if v.Kind != "new publication" && v.Kind != "older newly found" {
				hit = append(hit, library.Hit{Edition: "v1-" + v.ID, Family: v.ID, Status: "unchecked", Lane: "research"})
			}
		}
		var expected = map[string]string{}
		var imported []library.Input
		for _, v := range data.Events {
			for _, prefix := range []string{"v1-", "v2-"} {
				imported = append(imported, library.Input{Meta: library.Edition{ID: prefix + v.ID, Native: prefix + v.ID, Source: "watch", Title: v.ID, Work: v.ID, Rights: library.ExampleRights()}})
			}
		}
		if _, e = st.Import(imported); e != nil {
			t.Fatal(e)
		}
		for day, state := range data.States {
			if outage && (state.Failed || state.Truncated) {
				continue
			}
			at := start.Add(time.Duration(day) * 24 * time.Hour)
			for _, v := range data.Events {
				if applied[v.ID] || v.Day > day {
					continue
				}
				applied[v.ID] = true
				hours = append(hours, day*24-v.Available)
				expected[v.ID] = v.Kind
				switch v.Kind {
				case "new publication", "older newly found":
					date := "2025-01-01"
					if v.Kind == "new publication" {
						date = at.Format(time.DateOnly)
					}
					hit = append(hit, library.Hit{Edition: "v1-" + v.ID, Family: v.ID, Date: date, Lane: "research"})
				case "new edition":
					hit = append(hit, library.Hit{Edition: "v2-" + v.ID, Family: v.ID, Lane: "research"})
				default:
					for i := range hit {
						if hit[i].Family == v.ID {
							hit[i].Status = v.Kind
						}
					}
				}
			}
			snap := library.Run{Created: at.Format(time.RFC3339), Base: prev.ID, Hits: slices.Clone(hit), Sources: []library.Coverage{{Source: "fixture", Status: "ok"}}}
			next, e := st.Freeze(q, snap)
			if e != nil {
				t.Fatal(e)
			}
			// Overlap checks compare identical state. No status change is permitted.
			if len(library.Diff(next, next)) != 0 {
				t.Fatal("overlap alert")
			}
			prev = next
		}
		rows, e := st.DB.Query("select json_extract(cast(content as text),'$.change.family'),json_extract(cast(content as text),'$.change.kind') from alert")
		if e != nil {
			t.Fatal(e)
		}
		correct, total := 0, 0
		for rows.Next() {
			var id, kind string
			if rows.Scan(&id, &kind) != nil {
				t.Fatal("alert")
			}
			total++
			if expected[id] == kind {
				correct++
				delete(expected, id)
			}
		}
		rows.Close()
		slices.Sort(hours)
		p95 := hours[(len(hours)*95-1)/100]
		t.Logf("faults=%v · alert precision %d/%d recall %d/120, p95 %dh from availability, simulated", outage, correct, total, correct, p95)
		if total != 120 || correct != 120 || !outage && p95 > 26 {
			t.Fatal(expected)
		}
	}
}
