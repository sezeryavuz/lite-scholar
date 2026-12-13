// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestFirstOpportunityAndPageRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"crossref", "hn_search", "trt"}, TwoPages: true, PageGap: "crossref"}
	st, l, c, q := simulator(t, sc.Sources)
	var sequence []string
	var sizes []int
	sc = sc.OnPage(func(v library.Coverage, ids []string) {
		if v.Attempts == 0 {
			return
		}
		sequence = append(sequence, v.Source+string(library.JSON(v.Page)))
		sizes = append(sizes, len(ids))
	})
	first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || first.Complete || len(sequence) < 5 || !slices.Equal(sequence[:4], []string{"crossref1", "hn_search1", "hn_search1", "trt1"}) || sizes[0] != 50 {
		t.Fatal("first pass", e, sequence, sizes)
	}
	if first.Sources[0].Next == "" || first.Sources[1].HTTP != 429 || first.Sources[1].Page != 2 {
		t.Fatal("report order")
	}
	if first.Sources[1].Started < first.Sources[len(first.Sources)-1].Started {
		t.Fatal("hidden dispatch order")
	}
	sc.Resume = true
	sc.Base = first.ID
	sc.PageGap = ""
	c.t = c.t.Add(121 * time.Second)
	sequence = nil
	second, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !second.Complete || !slices.Equal(sequence, []string{"crossref2"}) || len(second.Hits) != len(first.Hits)+1 {
		t.Fatal("gap recovery", e, sequence)
	}
}

func TestOpportunityPriority(t *testing.T) {
	r := func(language string, page, added, order int) *searchPass {
		return &searchPass{current: Template{Query: Query{Language: language, Page: page}}, order: order, added: added}
	}
	a, b := r("en", 1, 12, 0), r("tr", 1, 1, 1)
	req := map[string]bool{"en/": true}
	if priority(a, b, req) <= 0 || priority(a, r("en", 0, 0, 2), req) <= 0 {
		t.Fatal("skipped new group")
	}
	req["tr/"] = true
	if priority(a, b, req) >= 0 {
		t.Fatal("ignored marginal yield")
	}
	b.added = a.added
	if priority(a, b, req) >= 0 {
		t.Fatal("unstable approved priority")
	}
}
