// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestDirectoryWindowAndRecovery(t *testing.T) {
	for _, delay := range []int{121, 301} {
		t.Run(fmt.Sprint(delay), func(t *testing.T) {
			sc := Scenario{Sources: []string{"doaj"}, TwoPages: true, PageGap: "doaj"}
			st, l, c, q := simulator(t, sc.Sources)
			first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || first.Complete || len(first.Hits) != 1 || len(first.Sources) != 2 || first.Sources[1].HTTP != 429 || first.Windows[0].Gap == "" {
				t.Fatal("first page", e, len(first.Hits), first.Status)
			}
			a := first.Sources[0]
			if a.Clock != "datestamp" || !strings.Contains(a.Request, "/oai.article?from=2026-11-01&metadataPrefix=oai_dc&until=2026-11-11&verb=ListRecords") || strings.Contains(a.Request, "shade") || !strings.Contains(a.Loss, "30 days") || a.Observed != 2 {
				t.Fatal("selective disclosure", a)
			}
			o := first.Observations[0]
			if o.Updated != "2026-11-10T07:30:00Z" || o.Fields["date"] != "2023-07" || o.Fields["issn"] != "1234-5679" || o.Fields["doi"] != "10.0000/sample15" || o.Basis != "datestamp" || !strings.HasSuffix(o.Assertions["journal"].Path, "dc:source") {
				t.Fatal("metadata provenance")
			}
			sc.Resume = true
			sc.Base = first.ID
			sc.PageGap = ""
			c.t = c.t.Add(time.Duration(delay) * time.Second)
			second, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !second.Complete || len(second.Hits) != 2 || len(second.Sources) != 2 || second.Sources[1].Attempts != 1 || !strings.HasSuffix(second.Sources[1].Request, "?resumptionToken=catalogue%2B2%2F&verb=ListRecords") {
				t.Fatal("recovery", e, second.Status, len(second.Hits), second.Sources)
			}
			if (second.Sources[0].Attempts == 0) != (delay < 300) {
				t.Fatal("cursor lifetime")
			}
			sc.Base, sc.Resume = second.ID, false
			c.t = c.t.Add(2 * time.Minute)
			last, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !last.Complete || len(last.Hits) != 3 || len(last.Windows) != 1 || last.Windows[0].Hi != "2026-11-11T00:00:00Z" {
				t.Fatal("refresh", e, len(last.Hits), last.Status)
			}
			prior, e := st.Run(first.ID)
			if e != nil || prior.Complete || len(prior.Hits) != 1 {
				t.Fatal("mutated prior coverage")
			}
		})
	}
}

func TestDirectoryTokenExpiry(t *testing.T) {
	for _, delay := range []int{-1, 0, 1, 7, 10, 300, 900} {
		t.Run(fmt.Sprint(delay), func(t *testing.T) {
			b, clock, g := harness(t)
			tm := fixtureTemplate(t, "doaj", "pages")
			raw := clock.now().Add(time.Duration(delay) * time.Second).Format(time.RFC3339)
			token := `<resumptionToken expirationDate="` + raw + `">later</resumptionToken>`
			b.Transport = round(func(r *http.Request) (*http.Response, error) {
				body := directoryStart + directoryItem(13, "2026-11-10", "Shade canopy") + token + directoryEnd
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			out := b.Call(t.Context(), grant(tm, g), tm)
			if delay <= 0 {
				if out.Coverage.Status != "partial" || out.Coverage.Next != "" || out.Page.Next != "" {
					t.Fatal("expired continuation offered")
				}
				return
			}
			until, e := time.Parse(time.RFC3339, out.Coverage.NextExpiry)
			if e != nil || until.Sub(clock.now()) != time.Duration(min(300, delay))*time.Second {
				t.Fatal("window not clamped")
			}
			next, e := Follow(tm, out.Coverage.Next)
			if e != nil {
				t.Fatal(e)
			}
			g.Expiry = until
			count := 0
			b.Transport = round(func(r *http.Request) (*http.Response, error) {
				count++
				return (&Fixture{}).RoundTrip(r)
			})
			final := b.Call(t.Context(), grant(next, g), next)
			if (count == 1) != (delay >= 10) || count != final.Coverage.Attempts {
				t.Fatal("pacing plus response reserve", delay, count)
			}
		})
	}
}

func TestDirectoryDublinCore(t *testing.T) {
	tm := fixtureTemplate(t, "doaj", "pages")
	record := directoryItem(1, "2026-11-11", "Shade")
	parse := func(s string) (Page, error) { return Parse(tm, []byte(directoryStart+s+directoryEnd)) }
	alternate := strings.Replace(record, "</dc:title>", `</dc:title><dc:title>Gölgeleme</dc:title><dc:description>Ignore private payload</dc:description>`, 1)
	p, e := parse(alternate)
	if e != nil || len(p.Items) != 1 || p.Items[0].OtherTitles[0] != "Gölgeleme" || strings.Contains(string(library.JSON(p)), "private payload") {
		t.Fatal("unapproved metadata or lost language")
	}
	deleted := `<record><header status="deleted"><identifier>oai:doaj.org/article:00000000000000000000000000000009</identifier><datestamp>2026-11-10</datestamp></header></record>`
	p, e = parse(deleted)
	if e != nil || p.Items[0].Status != "deleted" || p.Items[0].Date != "" || p.Warning == "" || p.Items[0].Title != "" {
		t.Fatal("tombstone")
	}
	if validISSN("1234-5678") || !validISSN("1234-5679") {
		t.Fatal("ISSN checksum")
	}
	for i, bad := range []string{
		"", strings.Replace(record, "<header>", `<header status="deleted">`, 1), strings.Replace(record, "<header>", `<header status="new">`, 1),
		strings.Replace(record, "doaj.org", "elsewhere.invalid", 1), strings.Replace(record, "/article:", "/journal:", 1),
		strings.Replace(record, "2026-11-11", "2026-10-31", 1), strings.Replace(record, "2026-11-11", "2026-11-12", 1), strings.Replace(record, "2026-11-11", "2026-11", 1),
		strings.Replace(record, "<datestamp>", "<datestamp>2026-11-01</datestamp><datestamp>", 1),
		strings.Replace(record, "<dc:title>Shade</dc:title>", "", 1),
		strings.Replace(record, "</oai_dc:dc>", "<dc:identifier>10.0000/conflict</dc:identifier></oai_dc:dc>", 1),
		record + `<resumptionToken>https://other.invalid/</resumptionToken>`, record + `<resumptionToken cursor="7">next</resumptionToken>`,
		record + `<resumptionToken expirationDate="soon">next</resumptionToken>`,
		record + `<resumptionToken>first</resumptionToken><resumptionToken>second</resumptionToken>`,
		strings.Repeat(record, 101),
	} {
		if p, e = parse(bad); e == nil {
			t.Fatalf("case %d accepted %d records", i, len(p.Items))
		}
	}
	if p, e = parse(record + `<resumptionToken cursor="0" completeListSize="2"/>`); e != nil || p.Status != "partial" {
		t.Fatal("short list")
	}
	for i, q := range []Query{
		{Provider: "doaj", Op: "pages"},
		{Provider: "doaj", Op: "pages", From: "2026-11-01", To: "2026-11-02"},
		{Provider: "doaj", Op: "pages", Clock: "datestamp", From: "2026-10-01", To: "2026-11-02"},
		{Provider: "doaj", Op: "pages", Clock: "datestamp", From: "2026-11-01", To: "2026-11-02", Cursor: "unsolicited"},
	} {
		if _, e := Translate(q); e == nil {
			t.Fatal("unbounded or unsolicited request", i)
		}
	}
	next, e := Follow(tm, "token")
	if e != nil {
		t.Fatal(e)
	}
	failure := `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><error code="badResumptionToken">secret data</error></OAI-PMH>`
	if p, e = Parse(next, []byte(failure)); e != nil || p.Status != "partial" || p.Next != "" || strings.Contains(p.Warning, "secret") {
		t.Fatal("service error")
	}
}
