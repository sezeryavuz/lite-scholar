// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestFeedPublisherHistory(t *testing.T) {
	for _, source := range []string{"mit", "nasa", "trt", "w3c", "tubitak"} {
		t.Run(source, func(t *testing.T) {
			sc := Scenario{Sources: []string{source}}
			st, ledger, c, q := simulator(t, sc.Sources)
			sample := func() library.Run {
				t.Helper()
				result, e := sc.Discover(t.Context(), st, ledger, q, c.now, c.advance)
				if e != nil || len(result.Sources) != 1 || result.Sources[0].Attempts != 1 {
					t.Fatal("receipt", e, result.Status)
				}
				c.t = c.t.Add(6 * time.Hour)
				sc.Base = result.ID
				return result
			}
			before := sample()
			if !before.Complete || len(before.Hits) != 1 || before.Sources[0].HTTP != 200 || before.Sources[0].Feed == nil || len(before.Windows[0].IDs) != before.Sources[0].Observed {
				t.Fatal("initial entry")
			}
			obs := before.Observations[0]
			if obs.Fields["date"] != "2026-12-10T09:00:00Z" || obs.Fields["publisher_role"] == "" || obs.Fields["entry_hash"] != obs.Digest {
				t.Error("publisher metadata")
			}
			sc.Offline = []string{source}
			missed := sample()
			if missed.Complete || missed.Sources[0].HTTP != 429 || missed.Sources[0].Checkpoint != "unchanged" {
				t.Fatal("outage")
			}
			sc.Offline = nil
			after := sample()
			if !after.Complete || after.Sources[0].HTTP != 200 || len(after.Hits) == 0 {
				t.Fatal("recovery", after.Status, after.Sources[0].Reason)
			}
			delta, e := st.Compare(missed, after)
			if e != nil {
				t.Fatal(e)
			}
			changed := func(kind string) bool {
				return slices.ContainsFunc(delta, func(v library.Change) bool { return v.Kind == kind })
			}
			if changed("changed source span · inspect") || changed("retracted") || changed("new edition") {
				t.Fatal("unsupported body change", delta)
			}
			switch source {
			case "mit":
				sourceRecord, err := st.Edition(before.Hits[0].Edition)
				if obs.Fields["mentioned_doi"] != "10.0000/plot-a" || obs.Assertions["mentioned_doi"].Path != "channel/item/dc:relation" || obs.Assertions["date"].Raw != "Thu, 10 Dec 2026 04:00:00 EST" || before.Hits[0].Lane != "news" || before.Hits[0].Family == "sim-A" || err != nil || sourceRecord.DOI != "" {
					t.Error("paper link treated as a study")
				}
			case "nasa":
				if before.Sources[0].Observed != 2 || before.Sources[0].Skipped != 1 || len(after.Hits) != 2 || !changed("news item") || !slices.ContainsFunc(after.Observations, func(o library.Observation) bool {
					return o.Fields["feed_match"] == "category" && o.Native == "release-13"
				}) {
					t.Error("new dated lead", delta)
				}
			case "trt":
				if obs.Fields["language"] != "tr" || obs.Assertions["date"].Raw != "Thu, 10 Dec 2026 12:00:00 +0300" || after.Hits[0].Edition != before.Hits[0].Edition || !changed("feed entry updated") || after.Observations[0].Fields["updated"] != "2026-12-10T14:00:00Z" {
					t.Error("unreported edit", delta)
				}
			case "tubitak":
				if obs.Fields["language"] != "en" || obs.Assertions["language"].Path != "channel/item/dc:language" || before.Hits[0].Lane != "research" {
					t.Error("journal language or lane")
				}
			case "w3c":
				if obs.Fields["reported_stage"] != "Working Draft" || obs.Fields["specification_date"] != "2026-12-07" || obs.Fields["feed_format"] != "Atom" || !changed("announced specification stage · review") || !changed("announced document date changed") || after.Observations[0].Fields["reported_stage"] != "Candidate Recommendation Draft" {
					t.Error("stage history", delta)
				}
			}
			again := sample()
			if !again.Complete || again.Sources[0].HTTP != 304 || again.Sources[0].Bytes != 0 || library.Digest(after.Observations) != library.Digest(again.Observations) || len(library.Diff(after, again)) != 0 {
				t.Fatal("revalidated entry changed")
			}
			saved, e := st.Run(before.ID)
			if e != nil || library.Digest(before) != library.Digest(saved) {
				t.Fatal("overwritten sample")
			}
			if s, e := ledger.Status(); e != nil || s.Used.Files != 0 || s.Used.Attempts != 2 {
				t.Fatal("new day debits")
			}
		})
	}
}

func TestFeedReferences(t *testing.T) {
	for i, url := range []string{
		"https://example.org/TR/2026/WD-not-a-standard-20261207/", "https://www.w3.org/TR/latest/",
		"https://www.w3.org/TR/2026/WD-example-20261207/?secret=value", "https://www.w3.org/TR/2026/MISC-example-20261207/",
		"https://www.w3.org/TR/2026/REC-example-20260229/", "https://www.w3.org/TR/2025/REC-example-20261207/",
		"https://www.w3.org.invalid/TR/2026/REC-example-20261207/", "https://www.w3.org/TR/2026/REC-..-20261207/",
	} {
		if _, _, ok := standardPointer(url); ok {
			t.Error("ambiguous status", i)
		}
	}
	if kind, day, ok := standardPointer("https://www.w3.org/TR/2026/REC-sample-20261207/"); !ok || kind != "Recommendation" || day != "2026-12-07" {
		t.Error("dated reference")
	}
	tm := fixtureTemplate(t, "mit", "feed")
	raw := `<rss xmlns:dc="http://purl.org/dc/elements/1.1/"><channel><item><title>Shade</title><guid>123</guid><dc:relation>doi:10.0000/plot-a</dc:relation><dc:relation>doi:10.0000/plot-b</dc:relation></item></channel></rss>`
	if _, e := Parse(tm, []byte(raw)); e == nil {
		t.Error("arbitrary study attribution")
	}
}
