// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"errors"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestLocalAnnouncement(t *testing.T) {
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC)
	demo := Announcement{Source: "neurips", Label: "Fictional workshop", URL: "https://blog.neurips.cc/2026/11/01/fictional-workshop/", Language: "en", Start: "2026-12-08", End: "2026-12-11", Published: "2026-11-02", Report: "10.0000/TEST.Paper", Permit: true, Index: true, Own: true, Basis: "Permission for this synthetic pointer"}
	for _, source := range []string{"neurips", "research_blog"} {
		x := demo
		if source == "research_blog" {
			x.URL = "https://research.google/blog/fictional-example/"
			x.Source = source
			x.Published = ""
			x.Start = ""
			x.End = ""
			x.Language = "tr"
			x.Label = "Hayalî toplantı"
		}
		p, _ := Lookup(source)
		if p.Access != "manual" || p.Live || p.Retention != "link" {
			t.Fatal(source, "profile")
		}
		if _, e := Translate(Query{Provider: source, Op: "link"}); !errors.Is(e, library.Denied) {
			t.Error(source, "dispatch")
		}
		material, e := PrepareAnnouncement(x, "reader", now)
		if e != nil {
			t.Fatal(source, e)
		}
		m := material.Meta
		if len(material.Text)+len(material.Original) != 0 || m.DOI != "" || m.Abstract != "" || m.Study != "" || m.Hash != "" || m.Link != x.URL || m.Date != x.Published || m.Title != x.Label || m.Lane() != "news" || m.Language != x.Language || m.Source != source || m.Announcement == nil || m.Announcement.Policy == "" || m.Announcement.Report != x.Report || m.Announcement.Start != x.Start || m.Announcement.End != x.End {
			t.Error("pointer changed", source)
		}
		r := m.Rights
		if !r.Allows(now) || !r.Index || r.Discover || r.Host || r.Retrieve || r.Lab || r.Redistribute || r.Quote || r.Reviewer != "reader" || r.Attribution == "" {
			t.Error("excess rights", source)
		}
		for _, when := range []time.Time{now.AddDate(-1, 0, 0), time.Date(2027, 3, 13, 0, 0, 0, 0, time.UTC)} {
			if _, e := PrepareAnnouncement(x, "reader", when); !errors.Is(e, library.Denied) {
				t.Error("policy time", source, e)
			}
		}
	}
	changes := []func(*Announcement){
		func(x *Announcement) { x.Permit = false },
		func(x *Announcement) { x.Own = false },
		func(x *Announcement) { x.Index = false },
		func(x *Announcement) { x.Basis = "   " },
		func(x *Announcement) { x.Label = "" },
		func(x *Announcement) { x.Until = "2026-12-13T16:00:00Z" },
		func(x *Announcement) { x.Until = "never" },
		func(x *Announcement) { x.Label = "<b>Post</b>" },
		func(x *Announcement) { x.Label = "A\u202eB" },
		func(x *Announcement) { x.Basis = "https://example.org/" },
		func(x *Announcement) { x.Language = "auto" },
		func(x *Announcement) { x.Source = "gdelt" },
		func(x *Announcement) { x.Published = "2027-01-01" },
		func(x *Announcement) { x.Published = "2026-11" },
		func(x *Announcement) { x.Start = "2026-02-29" },
		func(x *Announcement) { x.Start = "" },
		func(x *Announcement) { x.End = "2026-12-07" },
		func(x *Announcement) { x.Report = "10.0000/TEST?x" },
		func(x *Announcement) { x.Report = "https://doi.org/10.0000/Test" },
		func(x *Announcement) { x.Report = "10.0000/test." },
	}
	for i, change := range changes {
		x := demo
		change(&x)
		if _, e := PrepareAnnouncement(x, "reader", now); e == nil {
			t.Error("invalid annotation", i)
		}
	}
	const root = "https://blog.neurips.cc/"
	const slug = "2026/11/01/fictional-workshop/"
	for source, links := range map[string][]string{
		"neurips": {
			root,
			"http://blog.neurips.cc/" + slug,
			root + slug + "?",
			root + slug + "#here",
			root + slug + "feed/",
			root + slug + "?a=b",
			root + slug + "%2e/",
			root + "2026/10/32/example-note/",
			root + "2026/1/3/example-note/",
			root + "2026/01/02/../",
			root + "//" + slug,
			root + "2026/01/02/example%2fnote/",
			"https://blog.neurips.cc.example.org/" + slug,
			"https://user@blog.neurips.cc/" + slug,
			"https://blog.neurips.cc:443/" + slug,
			"https://127.0.0.1/" + slug,
			"https://research.google/blog/fictional-example/",
		},
		"research_blog": {
			"https://research.google/blog/page/2/",
			"https://research.google/other/fictional-example/",
			"https://research.google/blog/author/name/",
			"https://research.google/blog/feed/",
			"https://research.google/blog/fictional-example?x=y",
			"https://research.google/blog/fictional-example#",
		},
	} {
		for i, bad := range links {
			x := demo
			x.Source = source
			x.URL = bad
			if _, e := PrepareAnnouncement(x, "reader", now); e == nil {
				t.Error("invalid link", source, i)
			}
		}
	}
}
