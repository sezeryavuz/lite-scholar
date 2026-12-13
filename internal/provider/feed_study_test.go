// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFeedContinuity(t *testing.T) {
	sc := Scenario{Sources: []string{"trt"}}
	st, l, c, q := simulator(t, sc.Sources)
	tm := fixtureTemplate(t, "trt", "feed")
	_, _, g := harness(t)
	calls := 0
	take := func(base string, items ...string) library.Run {
		t.Helper()
		raw := `<rss version="2.0" xmlns:dcterms="http://purl.org/dc/terms/"><channel><language>tr</language>` + strings.Join(items, "") + "</channel></rss>"
		b := Broker{Ledger: l, Now: c.now, Wait: c.advance, Authorize: func(Grant, Template, *http.Request) bool { return true }}
		b.Transport = round(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.URL.String() != tm.URL() || req.Method != "GET" || req.URL.RawQuery != "" || req.Header.Get("Authorization") != "" {
				t.Fatal("feed request changed")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw)), ContentLength: int64(len(raw))}, nil
		})
		g.Start, g.Expiry, g.Run = c.now(), c.now().Add(time.Minute), library.ID("run")
		x := simulationState{store: st, now: c.now, lists: map[string][]library.Hit{}, run: library.Run{ID: g.Run, Mode: "simulation", Created: c.now().Format(time.RFC3339), Base: base}}
		x.passes(t.Context(), sc, &b, g, []Template{tm})
		r, e := x.finish(q)
		if e != nil {
			t.Fatal(e)
		}
		c.t = c.t.Add(6 * time.Hour)
		return r
	}
	const nonmatch = `<item><guid>unrelated</guid><title>Yağış verileri</title><description>CANARY</description></item>`
	const original = `<item><guid>tr-a</guid><category>Gölge</category><title>Öğle sıcaklıkları</title><pubDate>Wed, 09 Dec 2026 10:30:00 +0300</pubDate><link>https://example.org/haber</link></item>`
	first := take("", nonmatch, original)
	if !first.Complete || len(first.Hits) != 1 || len(first.Observations) != 1 || len(first.Windows) != 1 || len(first.Windows[0].IDs) != 2 || first.Sources[0].Skipped != 1 || first.Sources[0].Observed != 2 {
		t.Fatal("unfiltered coverage")
	}
	o := first.Observations[0]
	if o.Fields["feed_match"] != "category" || o.Fields["entry_key"] != "guid" || o.Fields["date"] != "2026-12-09T07:30:00Z" || o.Assertions["date"].Raw != "Wed, 09 Dec 2026 10:30:00 +0300" || o.Assertions["date"].Path != "channel/item/pubDate" || o.Fields["first_seen"] == "" || o.Fields["entry_hash"] != o.Digest || first.Hits[0].Language != "tr" || strings.Contains(string(library.JSON(first)), "CANARY") || strings.Contains(string(library.JSON(first)), "unrelated") {
		t.Fatal("missing chronology or retained content")
	}
	second := take(first.ID, nonmatch)
	if !second.Complete || len(second.Hits) != 0 || second.Sources[0].Observed != 1 || second.Windows[0].Gap != "" {
		t.Fatal("a nonmatch preserves overlap", second.Status)
	}
	const changed = `<item><guid>tr-a</guid><title>Öğleden sonra gölge</title><dcterms:modified>2026-12-10T18:00:00+03:00</dcterms:modified><link>https://example.org/haber</link></item>`
	third := take(second.ID, nonmatch, changed)
	if !third.Complete || len(third.Hits) != 1 || third.Hits[0].Date != "" || third.Hits[0].Family != first.Hits[0].Family || third.Hits[0].Edition == first.Hits[0].Edition {
		t.Fatal("source identity or date")
	}
	updated := third.Observations[0]
	if updated.Digest == o.Digest || updated.Captured == o.Captured || updated.Fields["first_seen"] != o.Fields["first_seen"] || updated.Fields["updated"] != "2026-12-10T15:00:00Z" || updated.Assertions["date"].Omission == "" {
		t.Fatal("capture and publisher fields")
	}
	gone := take(third.ID, `<item><guid>tr-z</guid><title>Gölge</title></item>`)
	if gone.Complete || !strings.Contains(gone.Windows[0].Gap, "rollover") {
		t.Fatal("missed rollover")
	}
	prior, e := st.Progress(third.Lineage, third.Sources[0].Route)
	if e != nil || prior.Run != third.ID {
		t.Fatal("advanced over a gap")
	}
	old, e := st.Run(first.ID)
	if e != nil || library.Digest(old) != library.Digest(first) {
		t.Fatal("first snapshot changed")
	}
	if state, e := l.Status(); e != nil || calls != 4 || state.Used.Files != 0 {
		t.Fatal("unexpected transfer", calls, e)
	}
}
