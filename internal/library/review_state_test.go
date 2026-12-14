// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"slices"
	"testing"
)

func TestReviewIssueIsolation(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	original, e := s.Event("ev1")
	if e != nil {
		t.Fatal(e)
	}
	rev := s.Revision()
	healthy, e := s.ReviewView(r.ID, rev)
	if e != nil || len(healthy.Issues) > 0 || healthy.Withheld != 0 || len(healthy.Events) != 15 {
		t.Fatal(e, len(healthy.Events))
	}
	for _, field := range []string{"quote", "hash", "artifact", "locator", "confirmation", "identity", "kind", "edition", "malformed", "duplicate"} {
		t.Run(field, func(t *testing.T) {
			bad := original
			loc := *bad.Locator
			bad.Locator = &loc
			bad.Note = "suspect-marker"
			switch field {
			case "quote":
				bad.Quote = "altered"
			case "hash":
				bad.QuoteHash = Hash([]byte("altered"))
			case "artifact":
				bad.Original = Hash([]byte("missing artifact"))
			case "locator":
				bad.Locator.Bytes[0]++
			case "confirmation":
				bad.Confirm = false
			case "identity":
				bad.ID = "other"
			case "kind":
				bad.Kind = "decision"
			case "edition":
				bad.Edition = "e1"
			}
			body := JSON(bad)
			if field == "malformed" {
				body = body[:len(body)-2]
			}
			if field == "duplicate" {
				body = append([]byte(`{"id":"other",`), body[1:]...)
			}
			if _, e = s.DB.Exec("update event set content=? where id='ev1'", body); e != nil {
				t.Fatal(e)
			}
			if _, e = s.Event("ev1"); e == nil {
				t.Error("direct read")
			}
			if _, e = s.Events(r.ID, rev); e == nil {
				t.Error("strict history")
			}
			for _, aud := range []string{"local", "share"} {
				if _, e = s.Bundle(Export{Run: r.ID, Revision: rev, Audience: aud}); e == nil {
					t.Error("export", aud)
				}
			}
			view, e := s.ReviewView(r.ID, rev)
			if e != nil || len(view.Issues) != 1 || view.Issues[0].Edition != "e2" || view.Issues[0].Event != "ev1" || view.Withheld != 1 || len(view.Events) != 13 || s.Revision() != rev {
				t.Fatal(e, view.Issues, view.Withheld)
			}
			report, e := s.Findings(r, rev)
			if e != nil || report.Withheld != 1 || len(report.Cards) != 3 || !slices.Equal(view.Issues, report.Issues) {
				t.Fatal(e, len(report.Cards))
			}
			for _, v := range []any{view, report} {
				b := JSON(v)
				for _, marker := range []string{original.Quote, "suspect-marker", "In plot A the revised report"} {
					if bytes.Contains(b, []byte(marker)) {
						t.Error("unverified text visible")
					}
				}
				if !bytes.Contains(b, []byte("Plot B reported no noon difference.")) || !bytes.Contains(b, []byte("unsupported")) {
					t.Error("lost unrelated evidence")
				}
			}
		})
	}
	if _, e = s.DB.Exec("update event set content=? where id='ev1'", JSON(original)); e != nil {
		t.Fatal(e)
	}
	recovered, e := s.ReviewView(r.ID, rev)
	if e != nil || Digest(healthy) != Digest(recovered) || s.Revision() != rev {
		t.Fatal("recovery", e)
	}
}

func TestReviewIssueCorrection(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Event("ev1")
	if e != nil {
		t.Fatal(e)
	}
	v.ID, v.Prior = "replacement", "ev1"
	if _, e = s.Record(v); e != nil {
		t.Fatal(e)
	}
	v.Quote = "invalid"
	if _, e = s.DB.Exec("update event set content=? where id=?", JSON(v), v.ID); e != nil {
		t.Fatal(e)
	}
	current, e := s.ReviewView(r.ID, s.Revision())
	if e != nil || len(current.Issues) != 1 || current.Withheld != 1 {
		t.Fatal(e)
	}
	if slices.ContainsFunc(current.Events, func(v Event) bool { return v.ID == "ev1" || v.ID == "c1" }) {
		t.Fatal("superseded evidence revived")
	}
	prior, e := s.ReviewView(r.ID, 15)
	if e != nil || len(prior.Issues) > 0 || len(prior.Events) != 15 {
		t.Fatal("historical cutoff", e)
	}
	other, e := s.ReviewView("s0", s.Revision())
	if e != nil || len(other.Issues) != 0 || bytes.Contains(JSON(other), []byte("replacement")) {
		t.Fatal("another snapshot", e)
	}
	if e = s.Revoke("e2"); e != nil {
		t.Fatal(e)
	}
	closed, e := s.ReviewView(r.ID, s.Revision())
	if e != nil || len(closed.Issues) != 0 || bytes.Contains(JSON(closed), []byte("replacement")) || bytes.Contains(JSON(closed), []byte("In plot A the revised report")) {
		t.Fatal("withdrawn evidence exposed", e)
	}
}
