package library

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWithdrawSharedObject(t *testing.T) {
	s := setup(t)
	now := s.Now()
	s.Now = func() time.Time { return now }
	secret := []byte("Authored confidential fixture string υ")
	meta := Edition{Title: "North test", Source: "local", Native: "one", Rights: ExampleRights()}
	in := Input{Text: secret, Meta: meta}
	a, e := s.Import([]Input{in})
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.Root, "objects", "sha256", a[0].Hash[:2], a[0].Hash)
	now = now.Add(time.Hour)
	in.Meta.Rights.Reviewed = s.Time()
	again, e := s.Import([]Input{in})
	if e != nil || a[0].ID != again[0].ID {
		t.Fatal("duplicate after time change", e)
	}
	in.Meta.Native = "two"
	b, e := s.Import([]Input{in})
	if e != nil || b[0].ID == a[0].ID {
		t.Fatal("incorrect merge")
	}
	if e = s.Revoke(a[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Read(a[0].ID, false); e != Denied {
		t.Fatal(e)
	}
	if got, e := s.Read(b[0].ID, false); e != nil || !bytes.Equal(got, secret) {
		t.Fatal("shared content lost")
	}
	if e = s.Revoke(b[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("unreferenced bytes remain", e)
	}
	if e = s.Check(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Example(); e == nil {
		t.Fatal("fixture replaced withdrawn library")
	}
}
func TestNoticePreviewAndExpiry(t *testing.T) {
	s := setup(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	n := s.Revision()
	head := "edition,action,date,reporter,link\n"
	row := "e2,no notice found,2026-12-09,Example register,\n"
	for _, bad := range []string{head + row + row, head + row + "eb,unknown,1999,example,\n", head + "e2,corrected,2035-02-01,example,\n", head + "e2,corrected,2026-12-08,example,http://127.0.0.1\n", head + "e1,no notice found,2026-12-10,example,\n"} {
		if _, e := s.NoticeCSV(bad, "owner", ""); e == nil {
			t.Fatal("invalid CSV")
		}
	}
	preview, e := s.NoticeCSV(head+row, "owner", "")
	if e != nil || preview.Applied || s.Revision() != n {
		t.Fatal("preview mutation")
	}
	if _, e = s.NoticeCSV(head+row, "owner", "wrong"); e != Conflict {
		t.Fatal(e)
	}
	if result, e := s.NoticeCSV(head+row, "owner", preview.Digest); e != nil || !result.Applied {
		t.Fatal(e)
	}
	m, _ := s.Edition("e2")
	now = now.Add(30 * 24 * time.Hour)
	if m.Warning(now) == "stale" {
		t.Fatal("early")
	}
	now = now.Add(time.Second)
	if m.Warning(now) != "stale" {
		t.Fatal("late")
	}
	for _, action := range []string{"retracted", "reinstated", "no notice found", "corrected"} {
		if _, e = s.Record(Event{Edition: "e2", Kind: "notice", Action: action, Reviewer: "owner", Reporter: "fixture"}); e != nil {
			t.Fatal(e)
		}
		if action == "no notice found" {
			continue
		}
		if _, e = s.Record(Event{Edition: "e2", Kind: "decision", Rule: "3", Stage: "title", Action: "include", Reviewer: "owner"}); e == nil {
			t.Fatal("included with active adverse notice")
		}
		if action == "retracted" {
			if _, e = s.Record(Event{Edition: "e2", Kind: "notice", Action: "no notice found", Reviewer: "owner", Reporter: "fixture"}); e == nil {
				t.Fatal("overwrote retraction")
			}
		}
	}
}
func TestNoForwardedFieldInjection(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	for i, ev := range []Event{
		{Kind: "relation", Target: "ej", Action: "same_study", Reason: "one", Claim: "unapproved field"},
		{Kind: "notice", Action: "corrected", Reporter: "fixture", QuoteHash: "payload"},
		{Kind: "decision", Action: "include", Stage: "title", Rule: "3", Confirm: true},
		{Kind: "decision", Action: "exclude", Stage: "title", Rule: "3", Reason: "   "},
		{Kind: "claim", Claim: "b", Stance: "supports", Reason: "stolen", Evidence: []string{"ev1"}, Edition: "eb"},
	} {
		if ev.Edition == "" {
			ev.Edition = "e2"
		}
		ev.Run = "s1"
		ev.Reviewer = fmt.Sprintf("r%d", i)
		if _, e := s.Record(ev); e == nil {
			t.Fatal(i)
		}
	}
}
