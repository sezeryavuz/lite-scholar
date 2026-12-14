// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestFeedAuthorityAndClocks(t *testing.T) {
	for i, bad := range []Query{
		{Provider: "mit", Op: "feed", Tag: "topic"},
		{Provider: "mit", Op: "feed", Language: "tr"},
	} {
		if _, e := Translate(bad); e == nil {
			t.Error("ignored selector", i)
		}
	}
	tm := fixtureTemplate(t, "mit", "feed")
	for i, bad := range []string{
		`<rss><channel/><channel/></rss>`,
		`<feed xmlns="urn:unrelated"><entry><title>wrong shape</title></entry></feed>`,
		`<rss><channel><item><guid>1</guid><guid>2</guid><title>Title</title></item></channel></rss>`,
		`<rss><channel><item><guid>1</guid><title>Title</title><pubDate>Tue, 08 Dec 2026 12:00:00 XXX</pubDate></item></channel></rss>`,
	} {
		if _, e := Parse(tm, []byte(bad)); e == nil {
			t.Error("ambiguous record", i)
		}
	}
	p, e := Parse(tm, []byte(`<feed xmlns="http://www.w3.org/2005/Atom" xml:lang="en"><entry xml:lang="tr"><id>urn:example:1</id><title>Gölge</title><link href="https://example.org/lead"/><link rel="enclosure" href="https://example.org/file"/><updated>2026-12-10T09:00:00+03:00</updated></entry></feed>`))
	if e != nil || len(p.Items) != 1 || p.Items[0].Language != "tr" || p.Items[0].Link != "https://example.org/lead" || p.Items[0].Date != "" || p.Items[0].Updated != "2026-12-10T06:00:00Z" {
		t.Error("lost original language, article link or date role")
	}
}

func TestFeedDatesAndAuthority(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		rss       bool
	}{
		{"Tue, 08 Dec 2026 12:02:03 EST", "2026-12-08T17:02:03Z", true},
		{"Tue, 08 Dec 2026 12:02:03 GMT", "2026-12-08T12:02:03Z", true},
		{"Tue, 08 Dec 26 01:02 +0300", "2026-12-07T22:02:00Z", true},
		{"2026-12-09T12:10:00.75+02:30", "2026-12-09T09:40:00.75Z", false},
		{"2026-12-09T12:10:00Z", "2026-12-09T12:10:00Z", false},
		{"", "", false},
	} {
		if stamp, e := feedTime(tc.raw, tc.rss); e != nil || stamp != tc.want {
			t.Error("wrong clock", tc, stamp, e)
		}
	}
	for _, bad := range []string{"2026-12-08", "2026-12-08T00:00:00", "2026-12-08T12:13:00+00:60", "2026-12-08T12:13:00-24:00", "2026-13-08T12:13:00Z", "0000-12-08T02:00:00Z", "Tue, 08 Dec 2026 12:00:00 +2400", "Tue, 08 Dec 2026 12:00:00 PDTX"} {
		if _, e := feedTime(bad, strings.HasPrefix(bad, "Tue")); e == nil {
			t.Error("unknown clock accepted", bad)
		}
	}
	tm := fixtureTemplate(t, "nasa", "feed")
	rss := func(s string) []byte {
		return []byte(`<rss version="2.0"><channel><item>` + s + `</item></channel></rss>`)
	}
	for i, bad := range []string{
		"<title>A</title><title>B</title>", "<title>A</title><link>https://example.org/a</link><link>https://example.org/b</link>",
		"<title>A</title><pubDate>Tue, 08 Dec 2026 12:00:00 +0000</pubDate><pubDate>Tue, 08 Dec 2026 12:00:01 +0000</pubDate>",
		"<title><a>hidden</a></title>", "<title>&lt;img&gt; title</title>", "<title> </title>",
		"<title>A</title><guid></guid>", "<title>" + strings.Repeat("a", 1025) + "</title>",
		"<title>A</title>" + strings.Repeat("<category>x</category>", 65),
		`<title>A</title><issued xmlns="http://purl.org/dc/terms/">2026-12-07T11:00:00Z</issued><modified xmlns="http://purl.org/dc/terms/">2026-11-21T11:00:00Z</modified>`,
	} {
		if _, e := Parse(tm, rss(bad)); e == nil {
			t.Error("ambiguous RSS field", i)
		}
	}
	for i, bad := range []string{
		`<rss version="1"><channel/></rss>`, `<rss><channel/><item/></rss>`,
		`<rss><channel><error>late</error></channel></rss>`, `<rss><channel><language>en</language><language>tr</language></channel></rss>`,
		`<rss><channel><item><title>T</title><guid>x</guid></item></channel></rss><rss/>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry xml:lang="en?token"><title>T</title></entry></feed>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry><id>1</id><id>2</id><title>T</title></entry></feed>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry><title type="html">T</title></entry></feed>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>T</title><updated>2026-12-01T00:00:00Z</updated><published>2026-12-09T00:00:00Z</published></entry></feed>`,
	} {
		if _, e := Parse(tm, []byte(bad)); e == nil {
			t.Error("invalid envelope", i)
		}
	}
	p, e := Parse(tm, rss(`<title>Field protocol</title><category>Shade</category><description>CANARY-ARTICLE</description><link>https://EXAMPLE.ORG/field</link>`))
	if e != nil || p.Status != "ok" || p.Items[0].ID != "https://example.org/field" || p.Items[0].Feed.Match != "category" || p.Items[0].Date != "" || strings.Contains(string(library.JSON(p)), "CANARY") {
		t.Fatal("fallback or category", e)
	}
	for _, bad := range []string{`<title>Field result</title>`, `<title>Field result</title><guid>mailto:user@example.org</guid>`, `<guid>link</guid><link>https://localhost/invalid</link><title>Field result</title>`} {
		p, e := Parse(tm, rss(bad))
		if e != nil || p.Status != "partial" || p.Warning == "" || strings.Contains(string(library.JSON(p)), "user@") {
			t.Error("weak key or unsafe link", e, p.Status)
		}
	}
}

func TestFeedEntryBound(t *testing.T) {
	tm := fixtureTemplate(t, "trt", "feed")
	rss := func(n int) []byte {
		var raw strings.Builder
		raw.WriteString("<rss><channel>")
		for i := 0; i < n; i++ {
			raw.WriteString("<item><guid>" + strconv.Itoa(i) + "</guid><title>Gölge</title></item>")
		}
		raw.WriteString("<language>tr</language></channel></rss>")
		return []byte(raw.String())
	}
	for _, n := range []int{100, 101, 160} {
		body := rss(n)
		p, e := Parse(tm, body)
		if e != nil || len(p.Items) != 100 || p.Items[99].ID != "99" || p.Items[99].Language != "tr" || (p.Status == "truncated") != (n > 100) {
			t.Fatal(n, p.Status, e)
		}
	}
	if _, e := Parse(tm, append(rss(1), make([]byte, library.MiB)...)); e == nil {
		t.Error("decoded excess")
	}
	pre := `<feed xmlns="http://www.w3.org/2005/Atom" xml:lang="tr"><entry><id>urn:item:12</id><title>Gölge</title><updated>2026-12-10T10:00:00Z</updated>`
	for _, gap := range []string{`<link rel="next" href="https://example.org/second"/>`, `<deleted-entry xmlns="http://purl.org/atompub/tombstones/1.0" ref="urn:entry:11" when="2026-12-09T10:12:34Z"/>`} {
		p, e := Parse(tm, []byte(pre+`</entry>`+gap+`</feed>`))
		if e != nil || p.Status != "partial" || len(p.Items) != 1 || p.Next != "" || p.Items[0].Language != "tr" || p.Items[0].Date != "" {
			t.Fatal("silent feed gap", e)
		}
	}
	p, e := Parse(tm, []byte(pre+`<link rel="self" href="https://example.org/canary"/><link hreflang="en" href="https://example.org/en"/><link href="https://example.org/default"/><link hreflang="tr" href="https://example.org/tr"/><link rel="enclosure" href="https://example.org/canary"/></entry></feed>`))
	if e != nil || p.Status != "ok" || p.Items[0].Link != "https://example.org/tr" || strings.Contains(string(library.JSON(p)), "canary") {
		t.Fatal("language alternate", e)
	}
	p, e = Parse(tm, []byte(pre+`<link href="https://example.org/a"/><link href="https://example.org/b"/></entry></feed>`))
	if e != nil || p.Status != "partial" || p.Items[0].Link != "" {
		t.Fatal("ambiguous alternate", e)
	}
}
