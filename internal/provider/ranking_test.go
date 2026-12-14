// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"slices"
	"strings"
	"testing"
)

func TestReviewedLocalFusion(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "crossref", "pmc", "trdizin", "trt"}, Bilingual: true, Copy: true}
	st, l, c, q := simulator(t, sc.Sources)
	q, err := st.Save(library.Question{Original: "Which records mention both topics?", Query: "shade", Sources: q.Sources, Mode: "ranked", Variants: []library.Variant{{Language: "en", Query: "shade"}, {Language: "tr", Query: "yaprak sıcaklığı"}}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !run.Complete || run.Recipe != library.CandidateRecipe {
		t.Fatal(err, run.Status)
	}
	var tr, body, variants int
	for _, h := range run.Hits {
		if h.Source == "trdizin" && h.Local != nil && h.Local.Rank != 0 && slices.Contains(h.Local.Fields, "title") {
			tr++
		}
		if h.Source == "pmc" && h.Local != nil && slices.Contains(h.Local.Fields, "body") {
			body++
		}
		if h.Family == "sim-A" {
			if len(h.Votes) != 3 || h.Votes["local"] == 0 || h.Votes["openalex"] != 1 || h.Votes["crossref"] != 1 || h.Votes["pmc"] != 0 {
				t.Fatal("lookup or translation voted twice", h.Votes)
			}
		}
	}
	for _, o := range run.Observations {
		if o.Provider == "openalex" && o.Rank == 1 {
			variants++
		}
	}
	if tr != 1 || body != 1 || variants != 2 {
		t.Fatal(tr, body, variants)
	}
	// Successful pages can be replayed without another dispatch. Their old
	// fused score and presentation text have no effect on the next ranking.
	sc.Resume = true
	sc.Base = run.ID
	next, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || library.Digest(next.Hits) != library.Digest(run.Hits) {
		t.Fatal("unstable resume", err)
	}
	for _, h := range next.Hits {
		if strings.Count(h.Why, "RRF") != 1 {
			t.Fatal("stacked explanation")
		}
	}
	for _, c := range next.Sources {
		if c.Attempts != 0 {
			t.Fatal("repeated dispatch")
		}
	}
}
