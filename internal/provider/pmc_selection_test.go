// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"slices"
	"testing"
	"time"
)

func TestPMCCopyFromResult(t *testing.T) {
	for _, provider := range []string{"openalex", "crossref"} {
		t.Run(provider, func(t *testing.T) {
			sc := Scenario{Sources: []string{"openalex", "crossref", "trt"}, Offline: []string{"trt"}}
			st, l, c, q := simulator(t, sc.Sources)
			base, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || base.Complete {
				t.Fatal(e, base.Status)
			}
			src := slices.IndexFunc(base.Hits, func(v library.Hit) bool { return v.Source == provider && v.Study == "trial-A" })
			if src < 0 {
				t.Fatal("missing study")
			}
			m := base.Hits[src]
			sources := []string{"pmc"}
			lookups := 0
			if provider == "crossref" {
				sources = []string{"pmc_id", "pmc"}
				lookups = 1
			}
			next := Scenario{Sources: sources, Base: base.ID, FromEdition: m.Edition, Copy: true}
			n, e := next.ForRecovery(st)
			if e != nil {
				t.Fatal("binding", e)
			}
			plan, _, e := n.Pending()
			if e != nil || len(plan) != 1+lookups || !plan[lookups].File {
				t.Fatal("unexpected operations", e, len(plan))
			}
			d := n.CopyPreview(plan)
			if d == nil || d.From != m.Edition || d.Title != m.Title || d.SourceAuthors == "" || d.FileTitle != pmcJournalTitle || d.Digest != pmcJATSHash || d.Bytes != 1365 || d.Status != "unchecked" {
				t.Fatal("selection mismatch", provider)
			}
			before, _ := l.Status()
			c.t = c.t.Add(2 * time.Minute)
			out, e := n.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || out.Complete || out.Mode != "copy" || out.Base != base.ID || out.CopyFrom != m.Edition || out.Question != base.Question || len(out.Hits) != 1+len(base.Hits) {
				t.Fatal("copy", e, out.Status, len(out.Hits), len(base.Hits))
			}
			after, _ := l.Status()
			if after.Used.Files != 1 || after.Used.Attempts-before.Used.Attempts != lookups {
				t.Error("repeated discovery work", after.Used.Attempts-before.Used.Attempts)
			}
			for i, p := range base.Sources {
				got := out.Sources[i]
				if !got.Preserved || got.Attempts != 0 || got.Bytes != 0 || got.Status != p.Status || got.Fingerprint != p.Fingerprint || got.Checkpoint != "unchanged" || len(got.Receipts) > 0 {
					t.Error("bad carry", p.Source)
				}
			}
			for _, h := range base.Hits {
				if !slices.ContainsFunc(out.Hits, func(y library.Hit) bool { return y.Edition == h.Edition && y.Native == h.Native }) {
					t.Error("lost result", h.Source)
				}
			}
			prev, e := st.Run(base.ID)
			if e != nil || library.Digest(prev) != library.Digest(base) {
				t.Error("altered search", e)
			}
			for _, bad := range []Scenario{
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, CloudGap: true},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: "other"},
				{Base: base.ID, Copy: true, Sources: []string{"pmc", "mit"}, FromEdition: m.Edition},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: m.Edition, Resume: true},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: m.Edition, Bilingual: true},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: m.Edition, Scheduled: true},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: m.Edition, CloudGap: true},
				{Base: base.ID, Copy: true, Sources: []string{"pmc"}, FromEdition: m.Edition, Offline: []string{"pmc"}},
				{Base: base.ID, Copy: true, Sources: []string{"pmc_id", "pmc"}, FromEdition: m.Edition, ArchiveID: "mid"},
			} {
				if _, e = bad.ForRecovery(st); e == nil {
					t.Error("unsafe expansion")
				}
			}
			_, e = st.Record(library.Event{Edition: m.Edition, Reviewer: "owner", Kind: "notice", Reporter: "synthetic registry", Action: "retracted"})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = n.Discover(t.Context(), st, l, q, c.now, c.advance); e != library.Conflict {
				t.Error("stale notice authority", e)
			}
			fresh, e := next.ForRecovery(st)
			if e != nil || fresh.CopyPreview(plan).Status != "retracted" {
				t.Error("new warning hidden", e)
			}
		})
	}
}

func TestPMCCloudFallback(t *testing.T) {
	sc := Scenario{Sources: []string{"pmc_cloud", "crossref", "openalex"}, CloudCopy: true, Offline: []string{"pmc_cloud"}}
	st, l, c, q := simulator(t, sc.Sources)
	old, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || old.Complete {
		t.Fatal(e)
	}
	before, _ := l.Status()
	if before.Used.Files != 0 {
		t.Fatal("implicit transfer")
	}
	req := Scenario{Sources: []string{"pmc"}, Base: old.ID, CloudGap: true, Copy: true}
	signed, e := req.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	plan, _, e := signed.Pending()
	if e != nil || len(plan) != 1 || plan[0].Query.Op != "jats" || signed.CopyPreview(plan).Source != "pmc_cloud" {
		t.Fatal("wrong offer", e)
	}
	snapshot, e := signed.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || snapshot.Complete || snapshot.Mode != "copy" || !slices.ContainsFunc(snapshot.Hits, func(m library.Hit) bool { return m.Source == "pmc" && m.Hash == library.Hash([]byte(library.Text)) }) {
		t.Fatal("lost gap or article", e, snapshot.Status)
	}
	after, _ := l.Status()
	if after.Used.Attempts != before.Used.Attempts || after.Used.Files != 1 {
		t.Error("fallback cost")
	}
	req.Base = snapshot.ID
	if _, e := req.ForRecovery(st); e == nil {
		t.Error("unbounded fallback")
	}
}
func TestPMCVersionExamples(t *testing.T) {
	for _, id := range []string{"", "mid", "pmcid", "pmid", "edition"} {
		sc := Scenario{Sources: []string{"pmc_id"}, ArchiveID: id}
		st, l, c, q := simulator(t, sc.Sources)
		result, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil || !result.Complete || len(result.Hits) != 0 || len(result.Sources) != 1 || result.Sources[0].PMC == nil {
			t.Fatal("identifier", id, e, result.Status)
		}
		f := result.Sources[0].PMC
		if id == "mid" && (f.MID != "NIHMS100" || !f.Manuscript || f.PMCID != "PMC100.1") || id != "mid" && (f.PMCID != pmcObjectKey || f.Manuscript) || f.Expected != "" {
			t.Error("mismatched role", id)
		}
		status, _ := l.Status()
		if status.Used.Files != 0 || status.Used.Attempts != 1 {
			t.Error("unexpected debit")
		}
	}
	for _, sc := range []Scenario{
		{Sources: []string{"pmc_id", "pmc_cloud"}, ArchiveID: "mid"},
		{Sources: []string{"pmc_id", "pmc"}, Copy: true, ArchiveID: "mid"},
		{Sources: []string{"pmc_id"}, ArchiveID: "unsupported"},
		{Sources: []string{"openalex"}, ArchiveID: "pmcid"},
	} {
		if _, e := sc.Preview(); e == nil {
			t.Error("unsafe identifier scope")
		}
	}
}
