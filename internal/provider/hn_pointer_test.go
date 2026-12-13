// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestHNPersistentPointers(t *testing.T) {
	sc := Scenario{Sources: []string{"hn_search", "hn_official"}, TwoPages: true}
	s, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || !r.Complete || len(r.Hits) != 54 || len(r.Observations) != 54 || len(r.Sources) != 6 {
		t.Fatal(e, r.Status, len(r.Hits))
	}
	for _, h := range r.Hits {
		m, e := s.Edition(h.Edition)
		if e != nil || m.Rights.Retrieve || m.Rights.Quote || m.Study != "" || h.Lane != "discussion" || m.Hash != "" || m.Original != "" || !strings.HasPrefix(m.Link, "https://example.org/hn/") {
			t.Fatal("unlicensed retained data", e)
		}
		if (h.Native == "701" || h.Native == "702") && h.Family != "hn:701" || (h.Native == "801" || h.Native == "802") && h.Family != "hn:801" {
			t.Error("wrong story grouping", h.Native, h.Family)
		}
	}
	for _, o := range r.Observations {
		f := o.Fields
		if f["item_url"] != hnLink(o.Native) || o.Assertions["date"].Raw == "" || o.Assertions["date"].Origin != o.ID || f["date"] == o.Assertions["date"].Raw || strings.Contains(f["title"], "instrument") {
			t.Error("pointer projection", o.Native)
		}
		if o.Native == "702" {
			if f["story_id"] != "701" || f["parent"] != "701" || f["date"] != "2026-12-10T09:15:00Z" || f["official_check"] == "" {
				t.Error("lost relation", o.Provider)
			}
			if o.Provider == "hn_search" && (o.Rank != 1 || f["identity"] != "Index and official identity agree" || f["external"] != "https://example.org/news/1" || o.Assertions["date"].Path != "/hits/created_at_i" || o.Assertions["parent"].Path != "/hits/parent_id") {
				t.Error("wrong index provenance")
			}
			if o.Provider == "hn_official" && (o.Rank != 0 || o.Assertions["date"].Path != "/time" || o.Assertions["parent"].Path != "/parent" || o.Assertions["story_id"].Path != "local/checked-ancestors") {
				t.Error("wrong official provenance")
			}
		}
		if o.Native == "802" && (o.Rank != 26 || f["official_check"] != "" || !strings.Contains(f["identity"], "unconfirmed")) {
			t.Error("second page identity or rank")
		}
	}
}

func TestHNOfficialOutageAndRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"hn_search", "hn_official"}}
	s, l, c, q := simulator(t, sc.Sources)
	first, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || !first.Complete {
		t.Fatal(e)
	}
	initial := library.Digest(first)
	c.t = c.t.Add(time.Hour)
	sc.Base = first.ID
	sc.Offline = []string{"hn_official"}
	gap, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || gap.Complete || len(gap.Hits) != 2 {
		t.Fatal("outage", e, gap.Status, len(gap.Hits))
	}
	if !slices.ContainsFunc(gap.Sources, func(x library.Coverage) bool {
		return x.Source == "hn_official" && strings.Contains(x.Reason, "last permitted pointer") && strings.Contains(x.Reason, "age 1h")
	}) {
		t.Error("missing pointer age")
	}
	for _, o := range gap.Observations {
		if o.Provider != "hn_search" || o.Fields["official_check"] != "" || !strings.Contains(o.Fields["identity"], "unconfirmed") {
			t.Error("stale corroboration")
		}
	}
	c.t = c.t.Add(121 * time.Second)
	sc.Base, sc.Resume, sc.Offline = gap.ID, true, nil
	recovered, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
	if e != nil || !recovered.Complete || len(recovered.Hits) != 4 {
		t.Fatal("recovery", e, recovered.Status, len(recovered.Hits))
	}
	for _, src := range recovered.Sources {
		if src.Source == "hn_search" && src.Attempts != 0 {
			t.Fatal("repeat search")
		}
	}
	saved, e := s.Run(first.ID)
	if e != nil || library.Digest(saved) != initial {
		t.Fatal("changed earlier run", e)
	}
}

func TestHNIndexLagSample(t *testing.T) {
	for _, outage := range []bool{false, true} {
		sc := Scenario{Sources: []string{"hn_search"}}
		if outage {
			sc.Offline = []string{"hn_search"}
		}
		s, l, c, q := simulator(t, sc.Sources)
		r, e := sc.Discover(t.Context(), s, l, q, c.now, c.advance)
		if e != nil {
			t.Fatal(e)
		}
		for i := range 2 {
			req := ThreadRequest{Run: r.ID, Mode: "recent", Continue: i == 1}
			plan, e := req.Preview(s, l, c.now())
			if e != nil {
				t.Fatal(e)
			}
			r, e = req.Read(t.Context(), s, l, plan, c.now, c.advance)
			if e != nil || r.Complete || r.Context.Omitted != 3 || r.Context.Filtered != 9+i {
				t.Fatal("sample", e)
			}
			cv := r.Sources[len(r.Sources)-1]
			if !strings.Contains(cv.Reason, "recent sample only") || strings.Contains(cv.Reason, "possible index lag") == outage || strings.Contains(cv.Reason, "index lag unknown") != outage || !outage && !strings.Contains(cv.Reason, "803") {
				t.Error("coverage", cv.Reason)
			}
			c.t = c.t.Add(7 * time.Second)
		}
	}
}

func TestHNWithheldAndConflictingObservations(t *testing.T) {
	for _, raw := range []string{"null", `{"id":702,"dead":true,"text":"private-reply"}`, `{"id":702,"type":"comment","parent":900,"time":1796894100,"text":"private-reply"}`} {
		s, _, c, q := simulator(t, []string{"hn_search", "hn_official"})
		x := simulationState{store: s, now: c.now, lists: map[string][]library.Hit{}, run: library.Run{ID: library.ID("run"), Mode: "simulation"}}
		for _, query := range []Query{{Provider: "hn_search", Op: "search", Tag: "comment", Terms: "sensor shielding"}, {Provider: "hn_official", Op: "item", ID: "702"}} {
			tm := mustTemplate(query)
			input := raw
			if query.Provider == "hn_search" {
				input = `{"page":0,"nbPages":1,"hits":[{"objectID":"702","created_at_i":1796894100,"story_id":701,"parent_id":701,"comment_text":"private-reply","author":"private-user"}]}`
			}
			p, e := Parse(tm, []byte(input))
			if e != nil || x.keep(tm, Response{Page: p}) != nil {
				t.Fatal("keep", e)
			}
			x.run.Sources = append(x.run.Sources, library.Coverage{Source: query.Provider, Operation: query.Op, Status: p.Status, Reason: p.Warning})
		}
		result, e := x.finish(q)
		if e != nil || result.Complete || strings.Contains(string(library.JSON(result)), "private-") {
			t.Fatal("unauthorized data", e)
		}
		if strings.Contains(raw, "900") {
			if len(result.Hits) != 2 {
				t.Error("conflict missing")
			}
			for _, o := range result.Observations {
				if !strings.Contains(o.Fields["identity"], "conflict") {
					t.Error("unverified conflict")
				}
			}
		} else if len(result.Hits) != 0 || len(result.Observations) != 0 {
			t.Error("resurrected index item")
		}
	}
}
