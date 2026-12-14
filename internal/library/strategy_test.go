// SPDX-License-Identifier: Apache-2.0
package library

import (
	"slices"
	"strings"
	"testing"
)

func strategyLibrary(t *testing.T) *Store {
	t.Helper()
	s := setup(t)
	data := `[
	  {"id":"p1","type":"article-journal","title":"Coastal shade and urban heat island","language":"en","issued":{"date-parts":[[2025,2,1]]},"author":[{"given":"Alex","family":"River"},{"literal":"Open Canopy Group"}],"keyword":"outdoor plots; soil moisture"},
	  {"id":"p2","type":"article-journal","title":"Kıyıdaki ISI ADASI ve gölge","language":"tr","issued":{"date-parts":[[2025]]},"author":[{"family":"IŞIK","given":"İpek"}],"subject":["açık alan","ısı adası"]},
	  {"id":"p3","type":"article-journal","title":"Shade over an urban island with heat, simulation","language":"en-GB","issued":{"date-parts":[[2025,2,2]]},"author":[{"literal":"Island Group"}],"keyword":"outdoors,soil chemistry"},
	  {"id":"p4","type":"dataset","title":"Shade sensors","abstract":"urban heat island","language":"en","author":[{"literal":"Alex River"}]},
	  {"id":"p5","type":"news","title":"Shade on an island","issued":{"date-parts":[[2024,11]]}},
	  {"id":"p6","type":"comment","title":"Shade question","issued":{"date-parts":[[2025,2,2]]}}
	]`
	if result, e := s.CSL([]byte(data), ExampleRights()); e != nil || len(result) != 6 {
		t.Fatal(e)
	}
	return s
}

func matchEditions(t *testing.T, s *Store, q Question, expected ...string) []Hit {
	t.Helper()
	got, e := s.Search(q, 30)
	if e != nil {
		t.Fatal(e, q)
	}
	var ids []string
	for _, h := range got {
		ids = append(ids, h.Native)
	}
	slices.Sort(ids)
	if !slices.Equal(expected, ids) {
		t.Fatalf("found %v want %v with %s %v", ids, expected, q.Query, q.Filters)
	}
	return got
}

func TestBibliographicFields(t *testing.T) {
	s := strategyLibrary(t)
	q := Question{Mode: "ranked", Language: "en", Original: "Find metadata", Variants: []Variant{{Field: "author", Query: `"Alex River"`}}}
	found := matchEditions(t, s, q, "p1", "p4")
	a, _ := s.Edition(found[0].Edition)
	if a.Source != "csl" || !strings.Contains(found[0].Why, "author") {
		t.Fatal("missing field evidence")
	}
	q.Variants[0] = Variant{Field: "author", Query: `"River Open"`}
	matchEditions(t, s, q)
	q.Variants[0] = Variant{Field: "author", Query: `"Open Canopy Group"`}
	matchEditions(t, s, q, "p1")
	q.Variants[0] = Variant{Field: "author", Query: `"İPEK IŞIK"`, Language: "tr"}
	matchEditions(t, s, q, "p2")
	q.Variants[0] = Variant{Field: "subject", Concepts: [][]string{{"soil moisture", "açık alan"}}, Exclude: []string{"chemistry"}}
	matchEditions(t, s, q, "p1", "p2")
	q.Variants[0] = Variant{Field: "subject", Query: "Alex"}
	matchEditions(t, s, q)
	q.Variants = nil
	q.Query = "shade"
	q.Filters = &Filters{Author: "River", Subject: "outdoor plots"}
	matchEditions(t, s, q, "p1")
	q.Filters = &Filters{Author: "River Open"}
	matchEditions(t, s, q)
	if e := s.Revoke(a.ID); e != nil {
		t.Fatal(e)
	}
	q.Filters = nil
	q.Variants = []Variant{{Field: "author", Query: "River"}}
	remaining, e := s.Search(q, 30)
	if e != nil || len(remaining) != 1 || remaining[0].Edition == a.ID {
		t.Fatal("revoked CSL", e, remaining)
	}
	if s.DB.QueryRow("select name from sqlite_schema where name='names'").Scan(new(string)) == nil {
		t.Fatal("persistent second index")
	}
}

func TestLanguageAndClockFilters(t *testing.T) {
	s := strategyLibrary(t)
	q := Question{Query: "shade", Mode: "ranked", Filters: &Filters{Focus: "developments"}}
	matchEditions(t, s, q, "p5", "p6")
	q.Filters = &Filters{Focus: "research", Language: "en"}
	matchEditions(t, s, q, "p1", "p3", "p4")
	q.Filters = &Filters{Language: "und"}
	matchEditions(t, s, q, "p5", "p6")
	q.Filters = &Filters{DateBasis: "publication", Undated: "only"}
	matchEditions(t, s, q, "p4", "p6")
	q.Filters = &Filters{DateBasis: "event", Undated: "exclude"}
	matchEditions(t, s, q, "p6")
	q.Filters = &Filters{DateBasis: "first_seen", Undated: "exclude"}
	h := matchEditions(t, s, q, "p1", "p3", "p4", "p5", "p6")
	for _, item := range h {
		if item.MatchedDate == "" || item.DateBasis != "first_seen" {
			t.Fatal("clock")
		}
	}
	q.Filters = &Filters{Kinds: []string{"article-journal"}, Source: "csl"}
	q.From, q.To = "2025-02-02", "2025-02-02"
	matchEditions(t, s, q, "p3")
	q.Query = "gölge"
	h = matchEditions(t, s, q, "p2")
	if h[0].DateReview == "" || h[0].Date != "2025" {
		t.Fatal("false precision")
	}
	q.Filters.Source = "another"
	matchEditions(t, s, q)
	for _, tc := range []struct {
		date     string
		included bool
	}{
		{"2025-02-02T01:00:00+03:00", false}, {"2025-02-02T12:23:00Z", true},
		{"2025-02-03T01:00:00+03:00", true}, {"2025-02-03T00:00:00Z", false},
	} {
		q.Filters = nil
		ok, _, _ := q.accepts(Edition{Date: tc.date})
		if ok != tc.included {
			t.Error(tc.date)
		}
	}
}

func TestSourceDatePrecision(t *testing.T) {
	s := strategyLibrary(t)
	q := Question{Original: "test", From: "2025-01-31", To: "2025"}
	if _, e := s.Save(q); e != nil {
		t.Fatal(e)
	}
	q.From = "2025-01-01T02:00:00+03:00"
	q.To = "2024-12-31T23:00:00.002Z"
	if _, e := s.Save(q); e != nil {
		t.Fatal(e)
	}
	date := "2025-01-01T01:00:00.001+02:00"
	if ok, d, review := q.accepts(Edition{Date: date}); !ok || d != date || review != "" {
		t.Fatal(ok, d, review)
	}
	if ok, _, _ := q.accepts(Edition{Date: "2024-12-31T23:00:00.003Z"}); ok {
		t.Fatal("fractional second beyond upper bound")
	}
	q.From = "2024-12-31T23:00:00.003Z"
	if _, e := s.Save(q); e == nil {
		t.Fatal("reverse UTC range")
	}
}
func TestReviewedVariantsAreImmutable(t *testing.T) {
	s := strategyLibrary(t)
	q := Question{Mode: "ranked", Query: "shade", Original: "Where is it warmer?", Turkish: "Neresi daha sıcak?",
		Protocol: map[string]string{"population": "outdoor plots", "outcome": "heat", "intervention": "shade", "uncertainty": "equipment unknown", "glossary": "en-tr/1"},
		Variants: []Variant{
			{Language: "en", Field: "title", Query: `"urban heat island"`, Exclude: []string{"simulation"}},
			{Language: "tr", Field: "title", Concepts: [][]string{{"ISI ADASI"}, {"gölge", "gölgeleme"}}},
		}}
	first, e := s.Save(q)
	if e != nil {
		t.Fatal(e)
	}
	got := matchEditions(t, s, first, "p1", "p2")
	step, e := s.Local(first.ID, "")
	if e != nil || len(step.Hits) != 2 || !slices.EqualFunc(got, step.Hits, func(a, b Hit) bool { return a.Edition == b.Edition && a.Score == b.Score }) {
		t.Fatal("ordering", e)
	}
	changed := q
	changed.Previous = first.ID
	changed.Variants = nil
	changed.Query = "shade"
	second, e := s.Save(changed)
	if e != nil || second.Revision != first.Revision+1 {
		t.Fatal(e)
	}
	reopened, e := s.Question(first.ID)
	if e != nil || Digest(first) != Digest(reopened) {
		t.Fatal("rewrote strategy")
	}
	matchEditions(t, s, reopened, "p1", "p2")
	matchEditions(t, s, second, "p1", "p3", "p4", "p5", "p6")
	q.Mode = "literal"
	q.Query = "ISI ADASI"
	matchEditions(t, s, q, "p2")
	q.Query = "ısı adası"
	matchEditions(t, s, q)
}

func TestRestrictedGrammar(t *testing.T) {
	s := strategyLibrary(t)
	for _, v := range []Variant{{Query: `"unterminated`}, {Query: `""`}, {Query: strings.Repeat("a-", 33)}, {Query: "one", Exclude: []string{" "}}, {Concepts: [][]string{{"shade"}, {}}}, {Field: "title OR subject", Query: "shade"}} {
		if _, e := s.Save(Question{Original: "Example", Mode: "ranked", Variants: []Variant{v}}); e == nil {
			t.Error("unsafe strategy", v)
		}
	}
	q := Question{Original: "Example", Mode: "ranked", Query: strings.Repeat("a ", 32)}
	if _, e := s.Save(q); e != nil {
		t.Fatal("inclusive ceiling", e)
	}
	q.Filters = &Filters{Author: "one"}
	if _, e := s.Save(q); e == nil {
		t.Fatal("term cap")
	}
	q.Query = "shade"
	q.Filters = &Filters{DateBasis: "guess"}
	if _, e := s.Save(q); e == nil {
		t.Fatal("invalid clock")
	}
	if _, _, r := (Question{Filters: &Filters{DateBasis: "first_seen"}}).accepts(Edition{Retrieved: "2025-06-02T10:12:11Z"}); r != "" {
		t.Fatal(r)
	}
}
