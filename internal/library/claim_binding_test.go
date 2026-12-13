// SPDX-License-Identifier: Apache-2.0
package library

import "testing"

func TestClaimBinding(t *testing.T) {
	s := setup(t)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, run, edition, stance, claim, why string
		links                                  []string
	}{
		{"empty run", "", "e2", "supports", "Scope", "Words", []string{"ev1"}},
		{"missing edition", "s1", "", "unresolved", "Scope", "Words", []string{"ev1"}},
		{"empty statement", "s1", "e2", "supports", " \t", "Words", []string{"ev1"}},
		{"empty reason", "s1", "e2", "supports", "Scope", " \n", []string{"ev1"}},
		{"missing abstract", "s1", "e2", "abstract only", "Scope", "Words", nil},
		{"abstract with body", "s1", "e2", "abstract only", "Scope", "Words", []string{"ev1"}},
		{"article as discussion", "s1", "e2", "discussion", "Scope", "Words", nil},
		{"unsourced discussion", "s1", "", "discussion", "Scope", "Words", nil},
		{"unsourced abstract", "s1", "", "abstract only", "Scope", "Words", nil},
		{"different run", "s0", "e2", "supports", "Scope", "Words", []string{"ev1"}},
		{"different edition", "s1", "eb", "supports", "Scope", "Words", []string{"ev1"}},
		{"non evidence", "s1", "e2", "supports", "Scope", "Words", []string{"c1"}},
		{"same link twice", "s1", "e2", "supports", "Scope", "Words", []string{"ev1", "ev1"}},
	}
	for _, bad := range cases {
		t.Run(bad.name, func(t *testing.T) {
			before := s.Revision()
			_, err := s.Record(Event{Kind: "claim", Run: bad.run, Edition: bad.edition, Stance: bad.stance, Claim: bad.claim, Reason: bad.why, Evidence: bad.links, Reviewer: "assessor"})
			if err == nil || s.Revision() != before {
				t.Fatal("accepted invalid claim")
			}
		})
	}
}

func TestHistoricalClaimRecheck(t *testing.T) {
	for _, change := range []string{"whitespace", "unbound", "wrong source", "repeated citation", "missing abstract"} {
		t.Run(change, func(t *testing.T) {
			s := setup(t)
			r, e := s.Example()
			if e != nil {
				t.Fatal(e)
			}
			c, e := s.Event("c1")
			if e != nil {
				t.Fatal(e)
			}
			switch change {
			case "whitespace":
				c.Reason = "\t"
			case "unbound":
				c.Run = ""
			case "wrong source":
				c.Stance = "discussion"
			case "repeated citation":
				c.Evidence = []string{"ev1", "ev1"}
			case "missing abstract":
				c.Stance = "abstract only"
				c.Evidence = nil
			}
			// Reopen an older development record without rewriting the source or
			// suppressing the problem in the researcher's history.
			if _, e = s.DB.Exec("update event set content=? where id=?", JSON(c), c.ID); e != nil {
				t.Fatal(e)
			}
			rev := s.Revision()
			report, e := s.Findings(r, rev)
			if e != nil || len(report.Cards) != 4 {
				t.Fatal(e)
			}
			card := report.Cards[0]
			if Digest(card.Claim) != Digest(c) || card.BindingIssue == "" || len(card.Verified) != 0 {
				t.Fatal("incorrectly presented historical claim")
			}
			b, e := s.CompileBrief(t.Context(), r.ID, rev)
			if e != nil || len(b.Statements) != 0 || b.Outcome != "insufficient evidence" {
				t.Fatal("elevated an unbound claim", e)
			}
			prior, e := s.Event("c1")
			if e != nil || Digest(prior) != Digest(c) || s.Revision() != rev {
				t.Fatal("history changed", e)
			}
		})
	}
}

func TestClaimKinds(t *testing.T) {
	s := setup(t)
	if _, err := s.Example(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		edition, stance string
		links           []string
	}{
		{"eb", "abstract only", nil}, {"h7", "discussion", nil}, {"n7", "discussion", nil}, {"", "unresolved", nil}, {"", "unsupported", nil},
		{"e2", "supports", []string{"ev1"}}, {"e2", "challenges", []string{"ev1"}}, {"e2", "mixed", []string{"ev1"}},
	} {
		v := Event{Kind: "claim", Run: "s1", Edition: tc.edition, Stance: tc.stance, Claim: "Fictional example", Reason: "One observation", Evidence: tc.links, Reviewer: "assessor"}
		if _, e := s.Record(v); e != nil {
			t.Fatal(tc.stance, e)
		}
	}
}
