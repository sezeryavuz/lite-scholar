// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSixtyBriefs(t *testing.T) {
	s := setup(t)
	s.Now = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	// The expected outcomes and source bytes are assigned independently of
	// the assembler. The examples test binding, never semantic entailment.
	subjects := []string{"field shelter", "rural weather station", "canopy net", "sensör koruması", "ölçüm kabini", "ışık filtresi"}
	var timings []time.Duration
	supported, conflicts, abstentions, refs := 0, 0, 0, 0
	for i := range 60 {
		topic := subjects[i%len(subjects)]
		lang := "en"
		if i%6 >= 3 {
			lang = "tr"
		}
		expected := "support recorded"
		count := 1
		if i >= 30 {
			expected = "conflicting evidence"
			count = 2
		}
		if i >= 45 {
			expected = "insufficient evidence"
			count = 0
		}
		q, err := s.Save(Question{Original: fmt.Sprintf("%s %d", topic, i+1), Language: lang, Query: topic})
		if err != nil {
			t.Fatal(err)
		}
		var inputs []Input
		var gold []string
		for j := range max(count, 1) {
			change := i%5 + 1
			if j == 1 {
				change = 0
			}
			sentence := fmt.Sprintf("At site %d the difference was %d C.", i+1, change)
			if lang == "tr" {
				sentence = fmt.Sprintf("%d. istasyonda sıcaklık farkı %d C idi.", i+1, change)
			}
			if i >= 45 {
				sentence = "No comparison was available."
			}
			key := fmt.Sprintf("local-%02d-%d", i+1, j+1)
			inputs = append(inputs, Input{Meta: Edition{ID: key, Native: key, Version: fmt.Sprint(j + 1), Kind: "article", Source: "fixture", Language: lang, Title: topic, Rights: ExampleRights()}, Text: []byte("Results\n" + sentence + "\n\nUnrelated discussion.")})
			// Supply the stated source for the five abstract-only abstentions.
			// The body, expected sentences and labels stay fixed.
			if count == 0 && i%3 == 2 {
				inputs[len(inputs)-1].Meta.Abstract = sentence
			}
			gold = append(gold, sentence)
		}
		eds, err := s.Import(inputs)
		if err != nil {
			t.Fatal(err)
		}
		r := Run{Mode: "local", Sources: []Coverage{{Source: "local", Status: "ok"}}}
		for _, m := range eds {
			r.Hits = append(r.Hits, HitFor(m, "review", "", s.Now()))
		}
		r, err = s.Freeze(q, r)
		if err != nil {
			t.Fatal(err)
		}
		record := func(v Event) Event {
			v.Run = r.ID
			v.Reviewer = "fixture-reader"
			saved, e := s.Record(v)
			if e != nil {
				t.Fatal(e)
			}
			return saved
		}
		for j := range count {
			m := eds[j]
			p, e := s.Passage(m.ID, "Results", 8, 8+len(gold[j]))
			if e != nil {
				t.Fatal(e)
			}
			ev := record(Event{Kind: "evidence", Edition: m.ID, Scope: topic, Confirm: true, Locator: &p.Locator, Hash: p.Hash, QuoteHash: p.QuoteHash, Quote: p.Quote})
			stance := "supports"
			if j == 1 {
				stance = "challenges"
			}
			record(Event{Kind: "claim", Edition: m.ID, Claim: gold[j], Stance: stance, Form: "interpretation", Reason: "Fictional site only.", Evidence: []string{ev.ID}})
		}
		if count == 0 {
			stance := []string{"unsupported", "unresolved", "abstract only"}[i%3]
			record(Event{Kind: "claim", Edition: eds[0].ID, Stance: stance, Claim: "Unverified assertion", Reason: "No comparison."})
		}
		rev := s.Revision()
		start := time.Now()
		got, e := s.CompileBrief(t.Context(), r.ID, rev)
		timings = append(timings, time.Since(start))
		if e != nil || got.Outcome != expected || len(got.Statements) != count || got.Stop != "" || len(got.Digest) != 64 || got.Revision != rev || s.Revision() != rev {
			t.Fatalf("case %d outcome=%s stop=%s err=%v", i, got.Outcome, got.Stop, e)
		}
		if again, e := s.CompileBrief(t.Context(), r.ID, rev); e != nil || !bytes.Equal(Canonical(got), Canonical(again)) {
			t.Fatal("unstable binding")
		}
		for j, line := range got.Statements {
			if len(line.Citations) != 1 || line.Text != gold[j] {
				t.Fatal("uncited or invented assertion")
			}
			b := line.Citations[0]
			if b.Scope != topic || b.Edition != eds[j].ID || b.Hash != Hash(inputs[j].Text) || b.Quote != gold[j] || b.QuoteHash != Hash([]byte(gold[j])) || b.Locator.Bytes != [2]int{8, 8 + len(gold[j])} {
				t.Fatal("source drift")
			}
			if v, e := s.Event(b.Evidence); e != nil || v.Run != r.ID || s.CheckQuote(v) != nil {
				t.Fatal("unresolvable binding")
			}
			refs++
		}
		switch count {
		case 0:
			if len(got.Pending) != 1 || bytes.Contains(Canonical(got), []byte("Unverified assertion")) {
				t.Fatal("false assertion")
			}
			abstentions++
		case 2:
			if got.Statements[0].Stance != "supports" || got.Statements[1].Stance != "challenges" {
				t.Fatal("lost dissent")
			}
			conflicts++
		default:
			supported++
		}
	}
	slices.Sort(timings)
	if supported != 30 || conflicts != 15 || abstentions != 15 || refs != 60 {
		t.Fatal("denominators")
	}
	t.Logf("Supported %d/30, conflicts retained %d/15, abstained %d/15, bindings %d/60. Compilation p50 %v p95 %v max %v", supported, conflicts, abstentions, refs, timings[29], timings[56], timings[59])
}

func TestBriefRejectsInvalidBindings(t *testing.T) {
	for _, name := range []string{"withdrawn", "changed", "expired", "superseded event", "quote rights", "missing", "context", "tampered", "foreign", "cancelled", "hosted", "stale", "oversized", "irrelevant prior", "blank scope", "unknown form", "duplicate", "edited digest"} {
		t.Run(name, func(t *testing.T) {
			s := setup(t)
			r, err := s.Example()
			if err != nil {
				t.Fatal(err)
			}
			rev := s.Revision()
			v, err := s.CompileBrief(t.Context(), r.ID, rev)
			if err != nil || len(v.Statements) != 1 || len(v.Pending) != 3 || v.Coverage != "partial" {
				t.Fatal("incomplete base", err, v.Stop)
			}
			ev, e := s.Event("ev1")
			if e != nil {
				t.Fatal(e)
			}
			ctx := t.Context()
			switch name {
			case "withdrawn":
				err = s.Revoke("e2")
			case "changed":
				_, err = s.Record(Event{Kind: "notice", Reviewer: "manual", Edition: "e2", Action: "changed", Reporter: "fixture"})
			case "expired", "quote rights", "stale":
				m, _ := s.Edition("e2")
				if name == "stale" {
					m.Status = "no notice found"
					m.Checked = s.Now().Add(-31 * 24 * time.Hour).Format(time.RFC3339)
				} else if name == "expired" {
					m.Rights.Until = s.Now().Add(-time.Hour).Format(time.RFC3339)
				} else {
					m.Rights.Quote = false
				}
				_, err = s.DB.Exec("update edition set meta=? where id='e2'", JSON(m))
			case "superseded event":
				ev.ID, ev.Prior = "edit", "ev1"
				_, err = s.Record(ev)
			case "oversized":
				ev.Scope = strings.Repeat("x", 65537)
				_, err = s.DB.Exec("update event set content=? where id='ev1'", JSON(ev))
			case "irrelevant prior", "unknown form", "duplicate":
				c, _ := s.Event("c1")
				switch name {
				case "unknown form":
					c.Form = "machine inference"
				case "duplicate":
					c.Evidence = []string{"ev1", "ev1"}
				default:
					c.Prior = "ev1"
				}
				_, err = s.DB.Exec("update event set content=? where id='c1'", JSON(c))
			case "blank scope", "edited digest":
				if name == "blank scope" {
					ev.Scope = "   "
				} else {
					ev.QuoteHash = Hash([]byte("tampered"))
				}
				_, err = s.DB.Exec("update event set content=? where id='ev1'", JSON(ev))
			case "missing", "foreign":
				c, _ := s.Event("c1")
				if name == "missing" {
					c.Evidence = []string{"not-present"}
				} else {
					c.Edition = "eb"
				}
				_, err = s.DB.Exec("update event set edition=?,content=? where id='c1'", c.Edition, JSON(c))
			case "context":
				for range 12 {
					if _, err = s.Record(Event{Run: r.ID, Kind: "claim", Reviewer: "check", Stance: "unsupported", Claim: "No detail", Reason: "Synthetic"}); err != nil {
						t.Fatal(err)
					}
				}
			case "tampered":
				ev.Quote = "Different statement"
				_, err = s.DB.Exec("update event set content=? where id='ev1'", JSON(ev))
			case "cancelled":
				var stop context.CancelFunc
				ctx, stop = context.WithCancel(ctx)
				stop()
			case "hosted":
				s.Profile = Defaults(true)
			}
			if err != nil {
				t.Fatal("fault injection", err)
			}
			if rev != s.Revision() {
				if _, e := s.CompileBrief(ctx, r.ID, rev); e == nil {
					t.Fatal("old revision")
				}
			}
			got, e := s.CompileBrief(ctx, r.ID, s.Revision())
			if e == nil && (got.Outcome != "insufficient evidence" || got.Stop == "" || got.Digest == v.Digest) || len(got.Statements) != 0 || bytes.Contains(Canonical(got), []byte(v.Statements[0].Text)) {
				t.Fatal("unsupported promotion", name)
			}
		})
	}
}
