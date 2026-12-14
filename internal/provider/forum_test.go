// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestForumScope(t *testing.T) {
	sc := Scenario{Sources: []string{"discourse_demo"}}
	for mode, path := range map[string]string{"": "/latest.rss", "category": "/c/instruments/8.rss", "topic": "/t/field-sensors/71.rss", "tag": "/tag/temperature.rss"} {
		sc.Forum = mode
		pre, e := sc.Preview()
		if e != nil || len(pre) != 1 || pre[0].Path != path || pre[0].Host != forumHost || len(pre[0].Parameters) != 0 || pre[0].Cadence != 6*time.Hour || pre[0].MaxBytes != 1<<20 || pre[0].Cap != 1 {
			t.Fatal(mode, e)
		}
	}
	for _, source := range []string{"discourse", "discourse_demo"} {
		for i, update := range []func(*Query){
			func(q *Query) { q.Op = "search"; q.Terms = "title" }, func(q *Query) { q.Terms = "user text" },
			func(q *Query) { q.Tag = "topic" }, func(q *Query) { q.Language = "tr" }, func(q *Query) { q.ID = "private" },
			func(q *Query) { q.ID = "https://example.org/latest.rss" }, func(q *Query) { q.ID = "latest.rss?api_key=" + strings.Repeat("x", 12) },
			func(q *Query) { q.ID = "/u/profile/activity.rss" }, func(q *Query) { q.Page = 1 }, func(q *Query) { q.Cursor = "a" },
			func(q *Query) { q.Clock = "creation" }, func(q *Query) { q.From = "2026-10-01" },
		} {
			q := Query{Provider: source, Op: "feed"}
			update(&q)
			if _, e := Translate(q); e == nil {
				t.Error(source, i)
			}
		}
	}
	for _, bad := range []Scenario{{Sources: []string{"discourse"}}, {Sources: []string{"mit"}, Forum: "topic"}, {Sources: sc.Sources, Forum: "new"}} {
		if _, e := bad.Preview(); e == nil {
			t.Error("unapproved selection")
		}
	}
	d, e := Describe("discourse", time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if e != nil || len(d.Operations) != 1 || d.Operations[0].Fixture || d.Operations[0].State != "unsupported" {
		t.Fatal("unknown instance")
	}
	tm := fixtureTemplate(t, "discourse_demo", "feed")
	b, _, g := harness(t)
	b.Transport = Fixture{Failures: map[string]int{forumHost: 404}}
	c := b.Call(t.Context(), grant(tm, g), tm).Coverage
	if c.HTTP != 404 || c.Attempts != 1 || c.Status == "empty" || c.Status == "ok" || c.Observed != 0 || c.Source != "discourse_demo" {
		t.Fatal("missing feed", c.HTTP, c.Attempts, c.Status)
	}
	tm.Path = "/t/new-topic/72.rss"
	if b.Call(t.Context(), grant(tm, g), tm).Coverage.Attempts != 0 {
		t.Error("forged template accepted")
	}
}
func TestForumIdentifiers(t *testing.T) {
	for _, topic := range []bool{false, true} {
		tm := fixtureTemplate(t, "discourse_demo", "feed")
		edits := [][2]string{
			{"forum.example.org", "alt.example.org"},
			{"field-sensors/71", "field-sensors/07"},
			{"</link>", "?token=CANARY</link>"},
			{"https:", "http:"},
			{"/71</link>", "/72</link>"},
			{"/71</link>", "/71/2</link>"},
			{"/71</guid>", "/71/2</guid>"},
		}
		if topic {
			tm = mustTemplate(Query{Provider: "discourse_demo", Op: "feed", ID: "topic"})
			edits = append(edits[:4], [2]string{"/71/1", "/72/1"}, [2]string{"/posts/980", "/posts/001"}, [2]string{"/posts/980", "/posts/980/2"}, [2]string{"/71/1", "/71"}, [2]string{"/71/1", "/71/0"})
		}
		body, _ := forumExample(tm.Path, false)
		for i, repl := range edits {
			raw := strings.Replace(body, repl[0], repl[1], 1)
			if raw == body {
				t.Fatal("ineffective mutation", i)
			}
			if _, e := Parse(tm, []byte(raw)); e == nil {
				t.Errorf("cross-instance or ambiguous ID, topic=%v case %d", topic, i)
			}
		}
		p, e := Parse(tm, []byte(strings.ReplaceAll(body, "field-sensors", "private-canary")))
		if e != nil || len(p.Items) != 1 || strings.Contains(strings.ToLower(string(library.JSON(p))), "canary") {
			t.Fatal("participant material", e)
		}
	}
}
func TestForumHistory(t *testing.T) {
	for _, mode := range []string{"", "category", "tag", "topic"} {
		t.Run("mode-"+mode, func(t *testing.T) {
			sc := Scenario{Sources: []string{"discourse_demo"}, Forum: mode}
			st, l, c, q := simulator(t, sc.Sources)
			q.Previous, q.ID, q.Protocol = q.ID, "", map[string]string{"forum": mode}
			q, e := st.Save(q)
			if e != nil {
				t.Fatal(e)
			}
			read := func(dailyStarts int) library.Run {
				t.Helper()
				r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
				if e != nil || len(r.Sources) != 1 || r.Sources[0].Attempts != 1 || !r.Complete || len(r.Observations) == 0 {
					t.Fatal("read", e, r.Status, r.Sources)
				}
				usage, err := l.Status()
				if err != nil || usage.Used.Attempts != dailyStarts || usage.Used.Files != 0 || usage.Reset != c.t.Truncate(24*time.Hour).Add(24*time.Hour).Format(time.RFC3339) {
					t.Fatal("day allowance", dailyStarts, usage.Used.Attempts, usage.Reset, err)
				}
				c.t = c.t.Add(6 * time.Hour)
				sc.Base = r.ID
				for _, term := range []string{"CANARY", "Shade probe thread", "Shade thermometers", "Gölge ölçümü"} {
					if strings.Contains(string(library.JSON(r)), term) {
						t.Fatal("retained participant text")
					}
				}
				return r
			}
			first := read(1)
			if len(first.Hits) != 1 || first.Hits[0].Lane != "discussion" || len(first.Observations) != 1 {
				t.Fatal("discussion")
			}
			o := first.Observations[0]
			m, e := st.Edition(o.Edition)
			if e != nil || m.Work != "discussion:forum.example.org:topic:71" || m.Rights.Quote || m.Rights.Retrieve || m.Bytes != 0 || o.Basis != "creation" || o.Fields["instance"] != forumHost || o.Fields["topic_id"] != "71" || o.Assertions["title"].Raw == "" || o.Assertions["date"].Raw != "Wed, 09 Dec 2026 07:42:00 +0000" {
				t.Fatal("forum credit or ID", e, o.Basis, m.Work)
			}
			preview, e := (ScheduleRequest{Run: first.ID, Period: "daily", Hour: 8, Attempts: 1, Zone: "Europe/Istanbul"}).Preview(st, l, "owner", c.now())
			if e != nil || len(preview.Templates) != 1 || preview.Templates[0].Path != forumPath(mode) {
				t.Fatal("calendar dropped route", e)
			}
			after := read(2)
			diff, e := st.Compare(first, after)
			if e != nil {
				t.Fatal(e)
			}
			if mode == "topic" {
				if len(after.Observations) != 2 || len(after.Hits) != 2 || after.Hits[0].Family != after.Hits[1].Family || o.Fields["post_id"] != "980" || o.Fields["post_number"] != "1" || o.Fields["parent"] != forumHost+":topic:71" || o.Assertions["post_id"].Path != "channel/item/guid" || m.Link != "https://forum.example.org/t/-/71/1" {
					t.Fatal("post vs position")
				}
				p := after.Observations[0]
				if p.Fields["language"] != "tr" || p.Fields["post_id"] != "997" || p.Fields["post_number"] != "2" || !slices.ContainsFunc(diff, func(d library.Change) bool { return d.Kind == "thread activity" }) {
					t.Fatal("new reply", diff)
				}
			} else if len(after.Hits) != 1 || after.Observations[0].Fields["updated"] != "2026-12-10T14:00:00Z" || after.Hits[0].Edition != first.Hits[0].Edition || !slices.ContainsFunc(diff, func(d library.Change) bool { return d.Kind == "feed entry updated" }) {
				t.Error("activity vs creation", diff)
			}
			// The third request starts at midnight UTC, in a new installation day.
			stable := read(1)
			if stable.Sources[0].HTTP != 304 || stable.Sources[0].Bytes != 0 || library.Digest(stable.Observations) != library.Digest(after.Observations) {
				t.Fatal("conditional sample")
			}
			if first.Sources[0].Attempts+after.Sources[0].Attempts+stable.Sources[0].Attempts != 3 {
				t.Error("combined starts")
			}
		})
	}
}

func TestForumDoubleLocator(t *testing.T) {
	tm := mustTemplate(Query{Provider: "discourse_demo", Op: "feed", ID: "topic"})
	body, _ := forumExample(tm.Path, true)
	for i, v := range []string{strings.Replace(body, "/71/2", "/71/1", 1), strings.Replace(body, "/posts/997", "/posts/980", 1)} {
		if _, e := Parse(tm, []byte(v)); e == nil {
			t.Error("two post references to one address", i)
		}
	}
}
