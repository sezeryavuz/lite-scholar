// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestPMCRecoveryNeedsProof(t *testing.T) {
	for _, q := range []Query{
		{Provider: "pmc_id", Op: "resolve", ID: "10.0000/plot-a"},
		{Provider: "pmc_cloud", Op: "locate", ID: "PMC100.2"},
	} {
		tm := mustTemplate(q)
		for _, status := range []string{"ok", "empty"} {
			c := library.Coverage{Source: q.Provider, Status: status, Operation: q.Op, HTTP: 200, Fingerprint: library.Digest(tm), Page: 1}
			if status == "ok" {
				c.Observed = 1
			}
			x := simulationState{checked: map[string]bool{}, prior: map[string]library.Coverage{c.Fingerprint: c}}
			check := x.page(t.Context(), Scenario{}, nil, Grant{}, &searchPass{current: tm})
			if x.checked[q.Provider] || check.Attempts > 0 {
				t.Error("restored permission without identifier and rights evidence", q.Provider, status)
			}
		}
	}
}

func TestPMCOriginalMismatch(t *testing.T) {
	for _, q := range []Query{
		{Provider: "pmc", Op: "jats", ID: "PMC100.2"},
		{Provider: "pmc_cloud", Op: "pdf", ID: "PMC100.2"},
	} {
		tm := mustTemplate(q)
		b, _, g := harness(t)
		g = grant(tm, g)
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			v, e := Fixture{}.RoundTrip(r)
			if e != nil {
				return nil, e
			}
			raw, _ := io.ReadAll(v.Body)
			v.Body.Close()
			// Equal length and same location, different original bytes.
			before := string(raw)
			after := strings.Replace(before, "Shade", "Glare", 1)
			if before == after {
				t.Fatal("mutation was not applied")
			}
			v.Body = io.NopCloser(strings.NewReader(after))
			return v, nil
		})
		v := b.Call(t.Context(), g, tm)
		if v.Coverage.Attempts != 1 || v.Coverage.Status == "ok" || len(v.Original) != 0 || len(v.Page.Text) != 0 || len(v.Page.Items) != 0 {
			t.Error("file accepted despite digest mismatch", q.Provider, v.Coverage.Status, v.Coverage.Attempts)
		}
	}
}

func TestPMCSelectedBytes(t *testing.T) {
	for _, pair := range []struct {
		data   []byte
		size   int
		wanted string
	}{
		{[]byte(exampleJATS), 1365, pmcJATSHash},
		{examplePDF(false), 2498, pmcInitialHash},
		{examplePDF(true), 2465, pmcChangedHash},
	} {
		if len(pair.data) != pair.size || library.Hash(pair.data) != pair.wanted {
			t.Error("approved synthetic artifact changed", pair.size)
		}
	}
	for _, pair := range []struct{ source, op string }{
		{"pmc", "jats"}, {"pmc_cloud", "pdf"},
	} {
		tm := fixtureTemplate(t, pair.source, pair.op)
		b, _, g := harness(t)
		g = grant(tm, g)
		for _, digest := range []string{"", library.Hash([]byte("another location"))} {
			g.expectedHash = digest
			v := b.Call(t.Context(), g, tm)
			if v.Coverage.Status != "denied" || v.Coverage.Attempts != 0 {
				t.Error("unapproved file dispatched")
			}
		}
	}
}

func TestPMCCheckedReceipt(t *testing.T) {
	tm := fixtureTemplate(t, "pmc_cloud", "locate")
	base := exampleCloud(false)
	for _, change := range [][2]string{
		{pmcJournalTitle, "Another title"},
		{pmcJournalCitation, "B. Example. Field Notes. 2025."},
		{pmcInitialTag, pmcChangedTag},
		{"31001", "31002"},
		{"10.0000/plot-a", "10.0000/plot-b"},
		{`"is_retracted":false`, `"is_retracted":true`},
		{`"is_manuscript":false`, `"is_manuscript":true`},
		{`"is_historical_ocr":false`, `"is_historical_ocr":true`},
	} {
		modified := strings.Replace(base, change[0], change[1], 1)
		p, e := Parse(tm, []byte(modified))
		if modified == base || e != nil {
			t.Fatal("unrecognized record", e)
		}
		x := simulationState{checked: map[string]bool{"pmc_cloud": true}}
		c := x.archiveReceipt(tm, Response{Page: p, Coverage: library.Coverage{HTTP: 200, Status: p.Status, Observed: 1, Reason: p.Warning}}, false)
		if c.Status != "partial" || c.PMC == nil || c.PMC.Expected != "" || x.checked["pmc_cloud"] || x.cloud.ID != "" {
			t.Error("accepted unreviewed location", change[0])
		}
	}
}

func TestPMCPrerequisiteOrderAndReuse(t *testing.T) {
	sc := Scenario{Sources: []string{"pmc", "crossref", "pmc_id"}, Copy: true}
	st, l, c, q := simulator(t, sc.Sources)
	first, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !first.Complete || len(first.Sources) != 3 {
		t.Fatal(err, first.Status)
	}
	i := slices.IndexFunc(first.Observations, func(o library.Observation) bool { return o.Provider == "pmc" })
	if i < 0 {
		t.Fatal("missing article observation")
	}
	o := first.Observations[i]
	if o.Fields["archive_datestamp"] != "2026-12-08" || o.Fields["pmcid"] != pmcObjectKey || o.Fields["original_sha256"] != pmcJATSHash || o.Fields["text_sha256"] != library.Hash([]byte(library.Text)) || o.Fields["authors"] != "A. Example" || o.Basis != "publication" || !strings.HasSuffix(o.Assertions["license"].Path, "permissions/license/@xlink:href") || o.Rank != 0 {
		t.Error("article attribution and rank")
	}
	checked := first.Sources[1]
	if checked.Source != "pmc_id" || checked.PMC == nil || checked.PMC.PMCID != pmcObjectKey || checked.PMC.DOI != "10.0000/plot-a" || checked.PMC.Manuscript || checked.PMC.Current != "current" || checked.PMC.Expected != "" || first.Sources[2].Source != "pmc" {
		t.Fatal("file before check, or lost edition selection")
	}
	sc.Base = first.ID
	c.t = c.t.Add(3 * time.Minute)
	second, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !second.Complete || !slices.ContainsFunc(second.Sources, func(v library.Coverage) bool {
		return v.Source == "pmc" && v.Attempts == 0 && v.Observed == 1 && strings.Contains(v.Reason, "no download")
	}) {
		t.Error("stored article reuse", err, second.Status)
	}
	status, _ := l.Status()
	if status.Used.Files != 1 {
		t.Error("second file debit")
	}
}

func TestPMCRecoveryRechecksOnlyPendingFile(t *testing.T) {
	if !document.Available() {
		t.Skip("isolated reader")
	}
	sc := Scenario{Sources: []string{"pmc_id", "crossref", "pmc_cloud"}, CloudCopy: true, Offline: []string{"pmc_cloud"}}
	st, l, c, q := simulator(t, sc.Sources)
	first, err := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || first.Complete {
		t.Fatal(err, first.Status)
	}
	state, _ := l.Status()
	if state.Used.Files != 0 {
		t.Fatal("transfer during outage")
	}
	sc.Base, sc.Resume, sc.Offline = first.ID, true, nil
	c.t = c.t.Add(5 * time.Minute)
	retry, err := sc.ForRecovery(st)
	if err != nil {
		t.Fatal(err)
	}
	plan, kept, err := retry.Pending()
	if err != nil || kept != 1 || len(plan) != 3 || plan[0].Query.Provider != "pmc_id" || plan[1].Query.Op != "locate" || plan[2].Query.Op != "pdf" {
		t.Fatal("approved rechecks", err, len(plan), kept)
	}
	r, err := retry.Discover(t.Context(), st, l, q, c.now, c.advance)
	if err != nil || !r.Complete {
		t.Fatal("recovery", err, r.Status)
	}
	if !slices.ContainsFunc(r.Sources, func(v library.Coverage) bool { return v.Source == "crossref" && v.Preserved && v.Attempts == 0 }) {
		t.Error("unrelated search repeated")
	}
	if !slices.ContainsFunc(r.Sources, func(v library.Coverage) bool {
		return v.Source == "pmc_cloud" && v.Operation == "locate" && v.PMC != nil && v.PMC.Expected == pmcInitialHash && v.Attempts == 1
	}) {
		t.Error("lost current copy evidence")
	}
	if !slices.ContainsFunc(r.Observations, func(o library.Observation) bool {
		return o.Provider == "pmc_cloud" && o.Fields["original_sha256"] == pmcInitialHash && o.Fields["citation"] == pmcJournalCitation && o.Fields["reported_retracted"] == "false" && o.Fields["pmid"] == "31001" && o.Assertions["reported_open"].Path == "version.json/is_pmc_openaccess"
	}) {
		t.Error("lost source metadata")
	}
	state2, _ := l.Status()
	if state2.Used.Files != 1 || state2.Used.Attempts-state.Used.Attempts != 2 {
		t.Error("recheck budget", state2.Used.Attempts-state.Used.Attempts, state2.Used.Files)
	}
}
