// SPDX-License-Identifier: Apache-2.0
package library

import (
	"slices"
	"testing"
	"time"
)

func registryExample(t *testing.T) (*Store, []Edition) {
	t.Helper()
	s := setup(t)
	s.Now = func() time.Time { return time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC) }
	a := Edition{Source: "crossref", Native: "10.0000/a", DOI: "10.0000/A", Title: "Affected", Rights: ExampleRights()}
	b := a
	b.Native, b.DOI, b.Title = "10.0000/notice", "10.0000/notice", "Notice"
	c := a
	c.Source, c.Native = "openalex", "W100"
	local := a
	local.Source, local.Native = "local", "upload"
	rows, e := s.Import([]Input{{Meta: a}, {Meta: b}, {Meta: c}, {Meta: local, Text: []byte("A copy")}})
	if e != nil {
		t.Fatal(e)
	}
	return s, rows
}

func TestDepositNoticeChronology(t *testing.T) {
	s, rows := registryExample(t)
	correction := DepositChange{Notice: "10.0000/notice", Action: "corrected", Occurred: "2026-12-01", Reporter: "publisher", Relation: "updated-by"}
	retraction := DepositChange{Notice: "10.0000/pulled", Action: "retracted", Occurred: "2026-12-02", Reporter: "retraction-watch", Relation: "update-to"}
	previous := []DepositChange{retraction, correction, correction}
	frozen := slices.Clone(previous)
	check := func(action string, n int) {
		t.Helper()
		for i, prior := range rows {
			m, e := s.Edition(prior.ID)
			if e != nil || i == 0 && m.Status != action || i != 0 && Digest(m) != Digest(prior) {
				t.Fatal("wrong notice target", i, m.Status, e)
			}
		}
		if s.Revision() != n {
			t.Fatal("wrong review count", s.Revision())
		}
	}
	if matched, e := s.CheckDeposit("crossref", "10.0000/a", previous); e != nil || !matched || !slices.Equal(previous, frozen) {
		t.Fatal(e)
	}
	check("retracted", 2)
	if matched, e := s.CheckDeposit("crossref", "10.0000/a", previous); e != nil || !matched {
		t.Fatal(e)
	}
	check("retracted", 2)
	reinstate := DepositChange{Notice: "10.0000/restored", Action: "reinstated", Reporter: "publisher", Relation: "updated-by"}
	for _, day := range []string{"", "2026", "2026-12", "2026-12-01", "2026-12-02", "2026-12-12"} {
		reinstate.Occurred = day
		if _, e := s.CheckDeposit("crossref", "10.0000/a", []DepositChange{reinstate}); e == nil {
			t.Fatal("reinstated with date", day)
		}
		check("retracted", 2)
	}
	reinstate.Occurred = "2026-12-09"
	if _, e := s.CheckDeposit("crossref", "10.0000/a", []DepositChange{reinstate}); e != nil {
		t.Fatal(e)
	}
	check("reinstated", 3)
	if _, e := s.CheckDeposit("crossref", "10.0000/a", previous); e != nil {
		t.Fatal(e)
	}
	check("reinstated", 3)
}

func TestDepositNoticeInterrupted(t *testing.T) {
	s, rows := registryExample(t)
	changes := []DepositChange{
		{Notice: "10.0000/x", Action: "concern", Occurred: "2026-12-01", Reporter: "publisher", Relation: "updated-by"},
		{Notice: "10.0000/y", Action: "retracted", Occurred: "2026-12-02", Reporter: "publisher", Relation: "updated-by"},
	}
	if _, e := s.DB.Exec(`create trigger injected_failure before insert on event when (select count(*) from event)=1 begin select raise(abort,'interrupted');end;`); e != nil {
		t.Fatal(e)
	}
	if matched, e := s.CheckDeposit("crossref", "10.0000/a", changes); matched || e == nil {
		t.Fatal("missing failure")
	}
	m, e := s.Edition(rows[0].ID)
	if e != nil || m.Status != "unchecked" || s.Revision() != 0 {
		t.Fatal("partial batch survived")
	}
	if _, e = s.DB.Exec("drop trigger injected_failure"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CheckDeposit("crossref", "10.0000/a", changes); e != nil || s.Revision() != 2 {
		t.Fatal(e)
	}
}

func TestDepositAmbiguity(t *testing.T) {
	s, rows := registryExample(t)
	ref := "10.0000/a"
	event := []DepositChange{{Notice: "10.0000/notice", Action: "retracted", Reporter: "publisher", Relation: "updated-by"}}
	if _, e := s.CheckDeposit("openalex", ref, event); e != Invalid {
		t.Fatal(e)
	}
	if matched, e := s.CheckDeposit("crossref", "10.0000/other", event); e != nil || matched {
		t.Fatal("guessed target", e)
	}
	other := rows[0]
	other.ID, other.Version = "", "2"
	if _, e := s.Import([]Input{{Meta: other}}); e != nil {
		t.Fatal(e)
	}
	if matched, e := s.CheckDeposit("crossref", ref, event); e != Conflict || matched || s.Revision() != 0 {
		t.Fatal("inferred edition", e)
	}
}

func TestDepositNegativeResultAge(t *testing.T) {
	s, rows := registryExample(t)
	ref := "10.0000/a"
	none := []DepositChange{{Relation: "lookup", Action: "no notice found", Reporter: "unspecified"}}
	if _, e := s.CheckDeposit("crossref", ref, none); e != nil {
		t.Fatal(e)
	}
	m, e := s.Edition(rows[0].ID)
	if e != nil || m.Checked != s.Time() || m.Warning(s.Now().Add(31*24*time.Hour)) != "stale" {
		t.Fatal("missing check age", e)
	}
	if _, e = s.CheckDeposit("crossref", ref, []DepositChange{{Notice: "10.0000/notice", Action: "retracted", Reporter: "publisher", Relation: "updated-by"}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CheckDeposit("crossref", ref, none); e != Conflict {
		t.Fatal("empty result overwrote retraction", e)
	}
}
