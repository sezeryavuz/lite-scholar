package library

import (
	"strings"
	"testing"
)

func TestConcurrentWarningsAndRecurrentEpisodes(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	initial, err := s.Alerts()
	if err != nil {
		t.Fatal(err)
	}
	var threads int
	for _, x := range initial {
		if x.Change.Kind == "thread activity" {
			threads++
			if x.Mentions != 2 {
				t.Fatalf("thread mentions %d", x.Mentions)
			}
		}
	}
	if threads != 1 {
		t.Fatal("discussion inflated", threads)
	}
	q, _ := s.Question("q1")
	current, _ := s.Run("s1")
	h := current.Hits[0]
	h.Title = "Corrected title"
	h.Hash = Hash([]byte("different"))
	h.Status = "retracted"
	next := func(base string, h Hit) Run {
		v, err := s.Freeze(q, Run{Base: base, Hits: []Hit{h}, Sources: []Coverage{{Source: "fixture", Status: "ok"}}})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	a := next(current.ID, h)
	b := next(a.ID, h)
	_ = next(current.ID, h)
	h.Status = "reinstated"
	c := next(b.ID, h)
	h.Status = "retracted"
	d := next(c.ID, h)
	h.Status = "reinstated"
	next(d.ID, h)
	h.Title = "Another title"
	next(d.ID, h)
	list, err := s.Alerts()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, x := range list {
		if x.Change.Edition == h.Edition && x.Run != "s1" {
			counts[x.Change.Kind]++
		}
	}
	if counts["metadata changed"] != 2 || counts["changed source span · inspect"] != 1 || counts["retracted"] != 2 || counts["reinstated"] != 3 {
		t.Fatal(counts)
	}
	if err = s.Revoke(h.Edition); err != nil {
		t.Fatal(err)
	}
	list, err = s.Alerts()
	if err != nil {
		t.Fatal(err)
	}
	redacted := 0
	for _, a := range list {
		if a.Change.Edition == h.Edition {
			t.Fatal("withdrawn identity in alerts")
		}
		if strings.Contains(a.Change.Kind, "omitted") {
			redacted++
			if a.Observation != "" || a.Change.Family != "" {
				t.Fatal("residual content")
			}
		}
	}
	if redacted == 0 {
		t.Fatal("no omission record")
	}
}

func TestFailedSourceDoesNotAnnounceEveryHitMissing(t *testing.T) {
	a := Run{Hits: []Hit{{Edition: "one", Source: "archive"}, {Edition: "two", Source: "journal"}}, Sources: []Coverage{{Source: "archive", Status: "ok"}, {Source: "journal", Status: "ok"}}}
	b := Run{Sources: []Coverage{{Source: "archive", Status: "partial"}, {Source: "journal", Status: "empty"}}}
	d := Diff(a, b)
	if len(d) != 2 || d[0].Edition != "two" || d[1].Kind != "coverage gap" {
		t.Fatal(d)
	}
}
