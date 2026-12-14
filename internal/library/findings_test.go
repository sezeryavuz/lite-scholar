package library

import (
	"fmt"
	"slices"
	"testing"
)

func TestFindingsPreserveBoundaries(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	rev := s.Revision()
	first, e := s.Findings(r, rev)
	if e != nil || first.StudyCount != 1 || first.Independent != 0 || len(first.Cards) != 4 || len(first.Families) != 7 || first.Attention.Reason == "" {
		t.Fatal(e, first.StudyCount, first.Independent, len(first.Cards), len(first.Families))
	}
	if !slices.Equal(first.Cards[0].Verified, []string{"ev1"}) || first.Cards[1].Claim.Stance != "abstract only" || first.Cards[2].Claim.Stance != "discussion" || first.Cards[3].Claim.Stance != "unsupported" {
		t.Fatal("lost adverse or unsupported evidence")
	}
	link := func(a, b, kind string) error {
		_, e := s.Record(Event{Kind: "relation", Reviewer: "reviewer", Run: r.ID, Edition: a, Target: b, Action: kind, Reason: "Authored relation test"})
		return e
	}
	if link("e2", "h7", "same_study") == nil || link("d2", "e2", "independent_replication") == nil || link("e2", "ej", "independent_replication") == nil {
		t.Fatal("invalid replication")
	}
	if e = link("e2", "ej", "prefer"); e != nil {
		t.Fatal(e)
	}
	preferred, _ := s.Findings(r, s.Revision())
	if preferred.Families[0].Preferred != "e2" {
		t.Fatal("preference lost")
	}
	if e = link("ej", "e2", "split"); e != nil {
		t.Fatal(e)
	}
	split, _ := s.Findings(r, s.Revision())
	if len(split.Families) != 8 || split.StudyCount != 1 {
		t.Fatal("failed to split", len(split.Families))
	}
	again, _ := s.Findings(r, rev)
	if Digest(first) != Digest(again) {
		t.Fatal("edited old revision")
	}
	if e = link("e2", "eb", "independent_replication"); e != nil {
		t.Fatal(e)
	}
	linked, _ := s.Findings(r, s.Revision())
	if linked.Independent != 1 || linked.StudyCount != 2 || linked.PairedUnits != 2 || !linked.Cards[0].Paired || !linked.Cards[1].Paired || linked.Cards[2].Paired {
		t.Fatal("missed judgment")
	}
	if e = link("e2", "eb", "same_study"); e != nil {
		t.Fatal(e)
	}
	linked, _ = s.Findings(r, s.Revision())
	if linked.Independent != 0 || linked.StudyCount != 1 {
		t.Fatal("inflated count")
	}
	saved, _ := s.Run(r.ID)
	if Digest(saved) != Digest(r) {
		t.Fatal("changed underlying result")
	}
}
func TestAttentionThreads(t *testing.T) {
	s := setup(t)
	q, _ := s.Save(Question{Original: "Synthetic discussions"})
	var v []Input
	for i := 0; i < 13; i++ {
		date := "2026-12-09"
		if i == 0 {
			date = "2026-12-01"
		}
		v = append(v, Input{Meta: Edition{Source: "topic", Native: fmt.Sprint(i), Title: "Shade sensor shielding", Kind: "story", Work: fmt.Sprint(min(i, 3)), Date: date, Rights: ExampleRights()}})
	}
	eds, e := s.Import(v)
	if e != nil {
		t.Fatal(e)
	}
	var hits []Hit
	for _, m := range eds {
		hits = append(hits, HitFor(m, "", "", s.Now()))
	}
	sample := []Coverage{{Source: "topic", Status: "ok"}}
	a, _ := s.Freeze(q, Run{Created: "2026-12-04T12:00:00Z", Sources: sample, Hits: hits[:1]})
	b, _ := s.Freeze(q, Run{Created: "2026-12-11T12:00:00Z", Sources: sample, Base: a.ID, Hits: hits[1:]})
	theme := s.attention(b)
	if theme.Current != 3 || theme.Previous != 1 || theme.Reason != "" || theme.Phrases[0].State != "increasing" {
		t.Fatal(theme)
	}
	b.Complete = false
	if s.attention(b).Phrases[0].State != "comparison suppressed" {
		t.Fatal("missing days")
	}
}
func TestSharedDOIRemainsTentative(t *testing.T) {
	s := setup(t)
	a := Edition{Source: "article", Native: "one", Title: "Synthetic shade field", DOI: "10.0000/candidate", Rights: ExampleRights()}
	b := a
	b.Native = "two"
	b.Title = "Synthetic shade revision"
	papers, e := s.Import([]Input{{Meta: a, Text: []byte("one")}, {Meta: b, Text: []byte("two")}})
	if e != nil {
		t.Fatal(e)
	}
	q, _ := s.Save(Question{Original: "synthetic"})
	r, e := s.Local(q.ID, "")
	if e != nil {
		t.Fatal(e)
	}
	view, e := s.Findings(r, s.Revision())
	if e != nil || len(view.Suggestions) != 1 || len(view.Families) != 2 || papers[0].Work == papers[1].Work {
		t.Fatal("silent DOI merge", e)
	}
}

func TestPassageDoesNotCrossPhysicalPage(t *testing.T) {
	s := setup(t)
	data := []byte("Previous sheet\fResults\nExact words\nExplanation\fNext sheet")
	items, e := s.Import([]Input{{Meta: Edition{Source: "sample", Title: "Page boundaries", Native: "p", Rights: ExampleRights()}, Text: data}})
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Passage(items[0].ID, "Results", -1, 0)
	if e != nil || p.Locator.Page != 2 || p.Quote != "Exact words" || p.ContextBefore != "Results\n" || p.ContextAfter != "\nExplanation" {
		t.Fatal(p, e)
	}
}
