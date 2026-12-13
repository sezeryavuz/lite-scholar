// SPDX-License-Identifier: Apache-2.0
package library

import (
	"fmt"
	"slices"
	"testing"
)

func TestCandidateOnlyBM25(t *testing.T) {
	s := setup(t)
	data := []Input{}
	for i, name := range []string{"Ölçüm", "Gölgede ISI", "Another title", "Forum question", "Restricted", "Report with [markers]"} {
		m := Edition{ID: fmt.Sprintf("c%d", i), Title: name, Kind: "article", Source: "fixture", Native: fmt.Sprint(i), Language: "tr", Rights: ExampleRights()}
		if i == 0 || i == 1 {
			m.Work = "related"
		}
		if i == 0 {
			m.Abstract = "ISI ve sıcaklık"
		}
		if i == 3 {
			m.Kind = "comment"
		}
		if i == 4 {
			m.Rights.Index = false
		}
		in := Input{Meta: m}
		if i < 5 {
			in.Text = []byte("Heat and measurements.")
		}
		data = append(data, in)
	}
	if _, e := s.Import(data); e != nil {
		t.Fatal(e)
	}
	ids := []string{"c0", "c1", "c2", "c3", "c4", "c5", "c1"}
	q := Question{Mode: "ranked", Variants: []Variant{{Language: "en", Query: "heat"}, {Language: "tr", Query: "ISI"}}}
	before, e := s.CandidateMatches(q, ids)
	if e != nil {
		t.Fatal(e)
	}
	if len(before) != 5 || before["c4"] != nil || before["c0"].Rank != before["c1"].Rank || before["c3"].Rank != 1 {
		t.Fatal("candidate scope, family, lane or rights")
	}
	for id, want := range map[string][]string{"c0": {"abstract", "body"}, "c1": {"title", "body"}, "c2": {"body"}, "c3": {"body"}, "c5": {}} {
		if !slices.Equal(before[id].Fields, want) {
			t.Error(id, before[id], want)
		}
	}
	if !slices.Equal(before["c5"].Absent, []string{"abstract", "body"}) || before["c5"].Score != "" || before["c5"].Rank != 0 {
		t.Fatal("unmatched field")
	}
	var other []Input
	for i := range 601 {
		other = append(other, Input{Meta: Edition{Title: "Heat heat heat", Source: "unrelated", Native: fmt.Sprint(i), Rights: ExampleRights()}})
	}
	if _, e = s.Import(other); e != nil {
		t.Fatal(e)
	}
	slices.Reverse(ids)
	after, e := s.CandidateMatches(q, ids)
	if e != nil || Digest(after) != Digest(before) {
		t.Fatal("unrelated records or input order changed ranking", e)
	}
	if _, e = s.CandidateMatches(q, make([]string, 601)); e != Invalid {
		t.Fatal("candidate cap")
	}
	if e = s.Revoke("c1"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CandidateMatches(q, ids); e != Denied {
		t.Fatal("withdrawn edition scored")
	}
}

func TestFuseBestIndependentRanks(t *testing.T) {
	a := Hit{Family: "A", Edition: "a1", Lane: "research"}
	a2 := a
	a2.Edition = "a2"
	b := Hit{Family: "B", Edition: "b1", Lane: "research"}
	c := Hit{Family: "A", Edition: "c", Lane: "discussion"}
	rows := []RankedHit{{a, "first", 26}, {a2, "first", 3}, {a, "first", 9}, {a2, "local", 1}, {a, "mirror lookup", 0}, {b, "local", 1}, {b, "second", 3}, {c, "thread", 1}}
	got := FuseRanked(rows)
	slices.Reverse(rows)
	if len(got) != 4 || Digest(got) != Digest(FuseRanked(rows)) {
		t.Fatal("unstable order")
	}
	if got[0].Edition != "c" || len(got[0].Votes) != 1 || got[0].Votes["thread"] != 1 {
		t.Fatal("lane leak")
	}
	if got[1].Edition != "a1" || got[2].Edition != "a2" || got[3].Edition != "b1" || got[1].Score != got[3].Score {
		t.Fatal("tie order")
	}
	for _, h := range got[1:3] {
		if len(h.Votes) != 2 || h.Votes["first"] != 3 || h.Votes["local"] != 1 || h.Score != fmt.Sprintf("%.12f", 1.0/61+1.0/63) {
			t.Fatal(h)
		}
	}
}
