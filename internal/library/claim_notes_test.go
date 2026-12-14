// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestFindingNotesAndProvenance(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Passage("e2", "Results", 49, 52)
	if e != nil {
		t.Fatal(e)
	}
	excerpt, e := s.Record(Event{Kind: "evidence", Edition: "e2", Run: r.ID, Reviewer: "r1", Locator: &p.Locator, Quote: p.Quote, Hash: p.Hash, QuoteHash: p.QuoteHash, Confirm: true, Scope: "Plot A magnitude"})
	if e != nil {
		t.Fatal(e)
	}
	initial := s.Revision()
	old, e := s.Event("c1")
	if e != nil {
		t.Fatal(e)
	}
	edit := old
	edit.ID, edit.Prior, edit.At = "", "c1", ""
	edit.Evidence = []string{"ev1", excerpt.ID}
	edit.Conditions = "Öğle vaktinde, yalnız A parseli"
	edit.Methods = "Sensor calibration remains unresolved."
	edit.Note = "Check the field notebook."
	edit.Form = "paraphrase"
	other := edit
	other.Reviewer = "r2"
	if _, e = s.Record(other); e == nil {
		t.Fatal("rewrote another assessment")
	}
	updated, e := s.Record(edit)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Record(edit); e != Conflict {
		t.Fatal("branched history", e)
	}
	before, e := s.Findings(r, initial)
	if e != nil || len(before.Cards) != 4 || Digest(before.Cards[0].Claim) != Digest(old) {
		t.Fatal("changed old report", e)
	}
	current, e := s.Findings(r, s.Revision())
	if e != nil || len(current.Cards) != 4 || current.StudyCount != before.StudyCount || current.Independent != 0 || current.PairedUnits != 0 {
		t.Fatal("inflated counts", e)
	}
	card := current.Cards[3]
	if card.Kind != "preprint" || card.Version != "2" || card.Paired || card.Method != "reviewer method note" || !slices.Equal(card.Verified, edit.Evidence) || Digest(card.Claim) != Digest(updated) {
		t.Fatal("lost review or provenance")
	}
	summary, e := s.CompileBrief(t.Context(), r.ID, s.Revision())
	if e != nil || len(summary.Statements) != 1 || len(summary.Statements[0].Citations) != 2 {
		t.Fatal("missing citations", e)
	}
	line := summary.Statements[0]
	if line.Conditions != edit.Conditions || line.Methods != edit.Methods || line.Rationale != edit.Reason || bytes.Contains(JSON(summary), []byte(edit.Note)) {
		t.Fatal("incorrect context or private note")
	}
	for _, audience := range []string{"local", "share"} {
		b, e := s.Bundle(Export{Run: r.ID, Audience: audience, Revision: s.Revision()})
		if e != nil || !Verify(b, b.Manifest) {
			t.Fatal("export", audience, e)
		}
		raw := Canonical(b)
		if _, e = VerifyBytes(raw, Hash(raw)); e != nil {
			t.Fatal(e)
		}
		for _, value := range []string{edit.Conditions, edit.Methods, edit.Note} {
			if bytes.Contains(raw, []byte(value)) != (audience == "local") {
				t.Fatal("wrong audience", audience)
			}
		}
	}
}

func TestFindingFieldLimits(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	v := Event{Run: "s1", Edition: "eb", Kind: "claim", Reviewer: "owner", Stance: "abstract only", Claim: "A comparison", Reason: "Uncertain", Conditions: strings.Repeat("ç", 256), Methods: strings.Repeat("ç", 1024)}
	if _, e := s.Record(v); e != nil {
		t.Fatal(e)
	}
	rev := s.Revision()
	for _, modify := range []func(*Event){
		func(x *Event) { x.Methods += "x" }, func(x *Event) { x.Conditions += "x" },
		func(x *Event) { x.Methods = " " }, func(x *Event) { x.Conditions = "\n" },
		func(x *Event) { x.Methods = "x\x00" }, func(x *Event) { x.Conditions = "\xff" },
	} {
		bad := v
		modify(&bad)
		if _, e := s.Record(bad); e != Invalid {
			t.Fatal("invalid field", e)
		}
	}
	for _, id := range []string{"ev1", "dec1", "rel1"} {
		base, e := s.Event(id)
		if e != nil {
			t.Fatal(e)
		}
		for _, k := range []string{"conditions", "methods"} {
			bad := base
			bad.Prior, bad.ID = id, ""
			if k == "conditions" {
				bad.Conditions = "review"
			} else {
				bad.Methods = "review"
			}
			if _, e := s.Record(bad); e != Invalid {
				t.Fatal("wrong event type", k, id, e)
			}
		}
	}
	if s.Revision() != rev {
		t.Fatal("invalid event advanced revision")
	}
}

func TestCountIsAnObservation(t *testing.T) {
	ed := map[string]Edition{"x": {ID: "x", Source: "europepmc", Native: "MED:1"}}
	o := Observation{Edition: "x", Provider: "europepmc", Rights: "europepmc/authored-CC0", Native: "MED:1", Captured: "2026-01-05T00:00:00Z", Fields: map[string]string{"cited_by": "0"}}
	r := Run{Observations: []Observation{o, o}}
	for _, s := range []string{"", "-1", "0.5", "00", "1e6", "9007199254740992", "unknown"} {
		bad := o
		bad.Fields = map[string]string{"cited_by": s}
		r.Observations = append(r.Observations, bad)
	}
	for _, modify := range []func(*Observation){
		func(x *Observation) { x.Provider = "other" }, func(x *Observation) { x.Native = "MED:2" },
		func(x *Observation) { x.Edition = "y" }, func(x *Observation) { x.Rights = "unknown" }, func(x *Observation) { x.Captured = "2026-01" },
	} {
		bad := o
		modify(&bad)
		bad.Fields = map[string]string{"cited_by": "9"}
		r.Observations = append(r.Observations, bad)
	}
	later := o
	later.Captured = "2026-01-07T00:00:00Z"
	later.Fields = map[string]string{"cited_by": "2"}
	r.Observations = append(r.Observations, later)
	counts := citationCounts(r, ed)
	if len(counts) != 2 || counts[0].Count != 0 || counts[0].Captured != o.Captured || counts[1].Count != 2 || counts[1].Captured != later.Captured {
		t.Fatal("merged, missing or unbound count", counts)
	}
}
