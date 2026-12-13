package provider

import (
	"slices"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestGraphAdmissionAndProvenance(t *testing.T) {
	for _, name := range []string{"openalex", "opencitations"} {
		for _, hops := range []int{1, 2} {
			sc := Scenario{Sources: []string{"openalex", "crossref"}}
			st, l, c, q := simulator(t, sc.Sources)
			original, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil {
				t.Fatal(e)
			}
			var seeds []string
			for _, h := range original.Hits {
				if h.Native == "W100" || name == "opencitations" && h.Native == "10.0000/plot-a" {
					seeds = append(seeds, h.Edition)
				}
			}
			spec := Expansion{Run: original.ID, Provider: name, Seeds: seeds, Hops: hops}
			plan, e := spec.Preview(st, l)
			if e != nil || len(plan.Identities) != 1 {
				t.Fatal(e, plan)
			}
			before, _ := l.Status()
			start := c.now()
			r, e := plan.Read(t.Context(), st, l, c.advance)
			if e != nil {
				t.Fatal(e)
			}
			after, _ := l.Status()
			g := r.Graph
			if g == nil || g.Attempts != after.Used.Attempts-before.Used.Attempts || g.Attempts > plan.Max || g.Attempts > 20 || c.now().Sub(start) > time.Minute || len(g.Edges) < 2 || library.Digest(r.Hits) != library.Digest(original.Hits) {
				t.Fatal(name, hops, g)
			}
			if name == "openalex" {
				if len(g.Pool) < 3 || g.Pool[0].ID != "W102" || g.Pool[1].ID != "W101" || hops == 1 && slices.Contains(g.Nodes, "W104") {
					t.Fatal(g.Pool)
				}
				if !slices.Contains(g.Edges, library.Edge{Source: "W100", Target: "W101", Via: "related", Relation: "similar"}) || !slices.Contains(g.Edges, library.Edge{Source: "W103", Target: "W100", Via: "incoming", Relation: "cites"}) {
					t.Fatal(g.Edges)
				}
			}
			for _, edge := range g.Edges {
				if edge.Source == edge.Target || edge.Via == "related" && edge.Relation == "cites" {
					t.Fatal(edge)
				}
			}
			persisted, _ := st.Run(r.ID)
			if library.Digest(persisted.Graph) != library.Digest(g) {
				t.Fatal("lost path")
			}
			spec.Seeds = []string{"not-approved"}
			if _, e := spec.Preview(st, l); e == nil {
				t.Fatal("arbitrary seed")
			}
			if e := l.SetRoute(name, true, 0); e != nil {
				t.Fatal(e)
			}
			if _, e := plan.Read(t.Context(), st, l, c.advance); e == nil {
				t.Fatal("revocation")
			}
			t.Logf("%s hops=%d attempts=%d nodes=%d edges=%d gaps=%d", name, hops, g.Attempts, len(g.Nodes), len(g.Edges), len(g.Frontier))
		}
	}
}
