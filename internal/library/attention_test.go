// SPDX-License-Identifier: Apache-2.0
package library

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDailyTopics(t *testing.T) {
	s := setup(t)
	q, e := s.Save(Question{Original: "Synthetic daily discussions", Sources: []string{"forum", "news"}})
	if e != nil {
		t.Fatal(e)
	}
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	sources := []Coverage{
		{Source: "forum", Status: "ok", Operation: "topic", Route: "reviewed-en", Clock: "event"},
		{Source: "news", Status: "ok", Operation: "feed", Route: "reviewed-tr", Clock: "publication"},
	}
	root, e := s.Freeze(q, Run{Mode: "simulation", Sources: sources})
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Register(Subscription{Library: s.Library, Owner: "one", SourceRun: root.ID, Last: root.ID, Lineage: root.Lineage, Period: "daily", Zone: "UTC", Next: first, Expires: first.AddDate(0, 0, 20), ValidUntil: s.Now().Add(time.Hour), Attempts: 2, Allowed: q.Sources})
	if e != nil {
		t.Fatal(e)
	}
	var daily []Run
	var older string
	for day := range 14 {
		tick, _, e := s.StartTick(v, v.Next, 2)
		if e != nil {
			t.Fatal(e)
		}
		date := tick.At.Add(-8 * time.Hour).Format(time.RFC3339)
		var items []Input
		story := func(key string) {
			items = append(items, Input{Meta: Edition{Source: "forum", Native: fmt.Sprint(day, "/", len(items)), Kind: "comment", Work: key, Title: "Shade sensor drift", Date: date, Language: "en", Rights: ExampleRights()}})
		}
		switch day {
		case 0:
			story("first")
		case 7:
			story("next")
		case 8:
			for range 10 {
				story("next")
			}
		case 10:
			story("other")
		case 12:
			story("last")
		}
		if day >= 7 {
			items = append(items, Input{Meta: Edition{Source: "news", Native: fmt.Sprint(day), Kind: "news", Title: "Gölge ölçüm aracı", Language: "tr", Date: date, Rights: ExampleRights()}})
		}
		var hits []Hit
		if len(items) > 0 {
			editions, e := s.Import(items)
			if e != nil {
				t.Fatal(e)
			}
			for _, m := range editions {
				hits = append(hits, HitFor(m, "", "", s.Now()))
			}
			if day == 0 {
				older = editions[0].ID
			}
		}
		list := slices.Clone(sources)
		if day%2 == 0 {
			slices.Reverse(list)
		}
		r, e := s.Freeze(q, Run{Mode: "simulation", Tick: &tick, Base: v.Last, Hits: hits, Sources: list})
		if e != nil {
			t.Fatal(e)
		}
		daily = append(daily, r)
		v, e = s.Subscription(v.ID, "one")
		if e != nil {
			t.Fatal(e)
		}
		if day == 12 {
			partial := s.attention(r)
			if partial.Reason == "" || partial.Prior != 0 || partial.Samples != 7 {
				t.Fatal("early comparison", partial)
			}
		}
	}
	last := daily[13]
	got := s.attention(last)
	if got.Reason != "" || got.Current != 4 || got.Previous != 1 || got.Samples != 7 || got.Prior != 7 || got.Version != "topics/2" || got.From != "2026-12-07T00:00:00Z" {
		t.Fatal(got)
	}
	phrases := map[string]Phrase{}
	for _, p := range got.Phrases {
		phrases[p.Name] = p
		for _, ex := range append(slices.Clone(p.Earlier), p.Examples...) {
			snap, e := s.Run(ex.Run)
			if e != nil || !slices.ContainsFunc(snap.Hits, func(h Hit) bool { return h.Edition == ex.Edition && h.Source == ex.Source && h.Date == ex.Date }) {
				t.Fatal("broken topic example", ex)
			}
		}
	}
	if shade := phrases["shade"]; shade.State != "increasing" || len(shade.Examples) != 4 || len(shade.Earlier) != 1 ||
		shade.Earlier[0].Run != daily[0].ID || shade.Earlier[0].Edition != older || !phrases["sensor drift"].Candidate ||
		phrases["sensor drift"].Current != 3 {
		t.Fatal(phrases)
	}
	if Digest(s.attention(last)) != Digest(got) {
		t.Fatal("unstable examples")
	}
	skipped := last
	skipped.Base = daily[6].ID
	if s.attention(skipped).Reason == "" {
		t.Fatal("missed day counted as weekly schedule")
	}
	if e = s.Revoke(older); e != nil {
		t.Fatal(e)
	}
	restricted := s.attention(last)
	if restricted.Prior != 0 || restricted.Reason == "" || strings.Contains(string(JSON(restricted)), older) {
		t.Fatal("prior rights loss", restricted)
	}
	for _, p := range restricted.Phrases {
		if p.State != "comparison suppressed" || len(p.Earlier) > 0 {
			t.Fatal("stale origin", p)
		}
	}
}

func TestTopicSampling(t *testing.T) {
	x := Run{Lineage: "same", Complete: true, Sources: []Coverage{{Source: "forum", Status: "ok", Operation: "topic", Route: "en", Connector: "1", Page: 1}}}
	for i, mutate := range []func(*Run){
		func(r *Run) { r.Lineage = "other" },
		func(r *Run) { r.Complete = false },
		func(r *Run) { r.Sources[0].Route = "tr" },
		func(r *Run) { r.Sources[0].Connector = "2" },
		func(r *Run) { r.Sources[0].Page = 2 },
		func(r *Run) { r.Sources[0].Operation = "recent" },
		func(r *Run) { r.Sources[0].Skipped = 1 },
		func(r *Run) { r.Sources[0].Preserved = true },
		func(r *Run) { r.Sources[0].Clock = "event" },
		func(r *Run) { r.Tick = &Tick{ID: "s"} },
		func(r *Run) { r.Manual = &ManualWindow{} },
	} {
		y := x
		y.Sources = slices.Clone(x.Sources)
		mutate(&y)
		if sameSample(x, y) || sameSample(y, x) {
			t.Fatal("incompatible samples compared", i)
		}
	}
}

func TestTopicBoundaries(t *testing.T) {
	x := Run{ID: "now", Created: "2026-12-14T00:00:00Z"}
	for i, date := range []string{"2026-12-07", "2026-12-13", "2026-12-14", "2026-12-06", "2026", "2026-12-07T02:30:00+03:00", "2026-12-14T01:59:59+02:00"} {
		key := fmt.Sprint(i)
		x.Hits = append(x.Hits, Hit{Source: "forum", Native: key, Edition: key, Date: date, Lane: "discussion", Family: key, Title: "Shade actuator"})
	}
	c := countTopics(x)
	if len(c.groups) != 3 || c.undated != 1 || c.boundary != 0 {
		t.Fatal(c)
	}
	x.Created = "2026-12-14T12:00:00Z"
	c = countTopics(x)
	if len(c.groups) != 2 || c.boundary != 2 {
		t.Fatal(c)
	}
	// An overlapping capture, a revision, and a removed item.
	prior := x
	x.Hits = slices.Clone(x.Hits)
	x.Hits[1].Status = "deleted"
	x.Hits[6].Title = "Different title"
	c = topicWindow(observedAt(x))
	removed := map[[2]string]bool{}
	c.read(x, removed)
	c.read(prior, removed)
	if len(c.groups) != 1 || len(c.phrases["shade"]) != 0 {
		t.Fatal(c)
	}
	x.Hits = nil
	for i := range 70 {
		key := fmt.Sprint(i)
		x.Hits = append(x.Hits, Hit{Edition: key, Title: strings.Repeat("Shade sensor ", 315), Lane: "discussion", Date: "2026-12-12", Source: "forum", Family: key})
	}
	s := setup(t)
	got := s.attention(x)
	if !strings.Contains(got.Reason, "partial") || got.Current >= 70 || len(got.Phrases[0].Examples) != 6 {
		t.Fatal(got)
	}
}
