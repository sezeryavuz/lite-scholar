// SPDX-License-Identifier: Apache-2.0
package library

import (
	"slices"
	"sync"
	"testing"
)

func TestReviewStagesAndRevisions(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	base := Event{Run: r.ID, Edition: "e2", Kind: "decision", Reviewer: "owner", Rule: "3", Stage: "title", Action: "include"}
	check := func(v Event, want error) Event {
		t.Helper()
		before := s.Revision()
		out, err := s.Record(v)
		if err != want || err != nil && s.Revision() != before {
			t.Fatalf("decision state %v want %v", err, want)
		}
		return out
	}
	title := check(base, nil)
	check(base, Conflict)
	full := base
	full.Stage = "full text"
	full.Action = "uncertain"
	full.Prior = title.ID
	check(full, Conflict)
	full.Prior = ""
	full.Rule = "2"
	check(full, Conflict)
	full.Rule = "3"
	later := check(full, nil)
	base.Prior = title.ID
	base.Action = "awaiting text"
	newer := check(base, nil)
	check(base, Conflict)
	full.Prior = later.ID
	full.Action = "include"
	result := check(full, nil)
	if result.Prior != later.ID || newer.Prior != title.ID {
		t.Fatal("review stages crossed")
	}
	for _, item := range []Event{title, later, newer, result} {
		saved, e := s.Event(item.ID)
		if e != nil || Digest(saved) != Digest(item) {
			t.Fatal("mutated prior choice")
		}
	}
}

func TestNoAutomaticRebinding(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	original := s.Revision()
	quote, _ := s.Event("ev1")
	quote.ID = ""
	quote.Prior = "ev1"
	quote.Scope = "Plot A at noon"
	update, err := s.Record(quote)
	if err != nil {
		t.Fatal(err)
	}
	if _, e = s.Record(quote); e != Conflict {
		t.Fatal("forked prior")
	}
	claim, _ := s.Event("c1")
	claim.ID = ""
	claim.Prior = "c1"
	if _, err = s.Record(claim); err != Conflict {
		t.Fatal("replaced citation reused")
	}
	claim.Evidence = []string{update.ID, update.ID}
	if _, err = s.Record(claim); err != Conflict {
		t.Fatal("citation double-counted")
	}
	altered, err := s.Findings(r, s.Revision())
	if err != nil || len(altered.Cards[0].Verified) != 0 || !slices.Equal(altered.Cards[0].Claim.Evidence, []string{"ev1"}) {
		t.Fatal("stale quotation promoted")
	}
	if v, e := s.CompileBrief(t.Context(), r.ID, s.Revision()); e != nil || len(v.Statements) > 0 || v.Stop == "" {
		t.Fatal("stale quotation in summary")
	}
	prior, err := s.Findings(r, original)
	if err != nil || !slices.Equal(prior.Cards[0].Verified, []string{"ev1"}) {
		t.Fatal("history lost")
	}
	claim.Evidence = []string{update.ID}
	if _, err = s.Record(claim); err != nil {
		t.Fatal(err)
	}
	current, e := s.CompileBrief(t.Context(), r.ID, s.Revision())
	if e != nil || len(current.Statements) != 1 || current.Statements[0].Citations[0].Evidence != update.ID {
		t.Fatal("new binding not checked")
	}
}

func TestConcurrentReviewCorrection(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	prev, _ := s.Event("c1")
	prev.Prior = prev.ID
	prev.ID = ""
	var wg sync.WaitGroup
	done := make(chan error, 12)
	for range cap(done) {
		wg.Go(func() { _, err := s.Record(prev); done <- err })
	}
	wg.Wait()
	close(done)
	won := 0
	for err := range done {
		if err == nil {
			won++
		} else if err != Conflict {
			t.Fatal(err)
		}
	}
	if won != 1 || s.Revision() != 16 {
		t.Fatalf("%d winners, revision %d", won, s.Revision())
	}
}
