// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func requirePMCReader(t *testing.T) {
	t.Helper()
	if document.Available() {
		return
	}
	if os.Getenv("LITE_CELLS") == "1" {
		t.Fatal("isolated reader missing from copy suite")
	}
	t.Skip("run scripts/cells.sh with the isolated PDF reader")
}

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

// These lookups are in different questions with no shared base snapshot.
func TestPMCReuseAcrossQuestions(t *testing.T) {
	for _, variant := range []string{"jats", "pdf", "changed", "disabled", "damaged", "withdrawn", "later warning"} {
		t.Run(variant, func(t *testing.T) {
			isPDF := variant == "pdf" || variant == "changed"
			if isPDF {
				requirePMCReader(t)
			}
			sc := Scenario{Sources: []string{"pmc"}, Copy: true}
			if isPDF {
				sc = Scenario{Sources: []string{"pmc_cloud"}, CloudCopy: true, ChangedPDF: variant == "changed"}
			}
			st, l, c, q := simulator(t, sc.Sources)
			first, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
			if e != nil || !first.Complete || len(first.Hits) != 1 {
				t.Fatal(e, first.Status)
			}
			id := first.Hits[0].Edition
			if variant == "withdrawn" {
				if e = st.Revoke(id); e != nil {
					t.Fatal(e)
				}
			}
			if variant == "damaged" {
				m, e := st.Edition(id)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(st.Root, "objects", "sha256", m.Original[:2], m.Original), []byte("damaged"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			if variant == "disabled" {
				if e = l.SetRoute("pmc", true, 0); e != nil {
					t.Fatal(e)
				}
			}
			c.t = c.t.Add(120 * time.Second)
			s, e := st.Save(library.Question{Original: "Fictional independent lookup", Query: "shade", Sources: sc.Sources})
			if e != nil {
				t.Fatal(e)
			}
			bound, e := sc.ForRecovery(st)
			if e != nil {
				t.Fatal(e)
			}
			plan, _, e := bound.Pending()
			if e != nil {
				t.Fatal(e)
			}
			local := bound.CopyPreview(plan)
			if variant == "withdrawn" {
				if local.Action != "withhold" || local.Stored != "" {
					t.Error("withdrawn file visible")
				}
			} else if local.Stored != id || local.Action != "reuse" {
				t.Error("repeat transfer proposed")
			}
			if variant == "later warning" {
				_, e = st.Record(library.Event{Edition: id, Kind: "notice", Action: "retracted", Reviewer: "owner", Reporter: "fixture"})
				if e != nil {
					t.Fatal(e)
				}
				later, e := sc.ForRecovery(st)
				if e != nil || later.CopyPreview(plan).StoredWarning != "retracted" {
					t.Error("missing warning", e)
				}
			}
			second, e := bound.Discover(t.Context(), st, l, s, c.now, c.advance)
			if e != nil {
				t.Fatal(e)
			}
			underReview := variant != "jats" && !isPDF
			if underReview {
				if second.Complete || len(second.Hits) != 0 || second.Sources[0].Status != "denied" {
					t.Error("blocked action returned evidence", second.Status)
				}
			} else if !second.Complete || len(second.Hits) != 1 || second.Hits[0].Edition != id || second.Sources[len(second.Sources)-1].Attempts != 0 || second.Base != "" {
				t.Error("lost file or linkage", second.Status)
			}
			u, _ := l.Status()
			attempts := 0
			if isPDF {
				attempts = 2
			}
			if u.Used.Files != 1 || u.Used.Attempts != attempts {
				t.Errorf("file count %d, metadata %d", u.Used.Files, u.Used.Attempts)
			}
		})
	}
}

func TestPMCWithdrawDuringPacing(t *testing.T) {
	sc := Scenario{Sources: []string{"openalex", "mit"}, Academic: "doi"}
	st, l, c, q := simulator(t, sc.Sources)
	base, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !base.Complete {
		t.Fatal(e, base.Status)
	}
	i := slices.IndexFunc(base.Hits, func(m library.Hit) bool { return m.Source == "openalex" })
	if i < 0 {
		t.Fatal("missing selection")
	}
	src := base.Hits[i]
	request := Scenario{Sources: []string{"pmc_cloud"}, CloudCopy: true, FromEdition: src.Edition, Base: base.ID}
	selected, e := request.ForRecovery(st)
	if e != nil {
		t.Fatal(e)
	}
	var changed bool
	if e = l.SetRoute("pmc_cloud", false, 20000); e != nil {
		t.Fatal(e)
	}
	pause := func(ctx context.Context, d time.Duration) error {
		if !changed {
			if e := st.Revoke(src.Edition); e != nil {
				t.Fatal(e)
			}
			changed = true
		}
		return c.advance(ctx, d)
	}
	requirePMCReader(t)
	result, e := selected.Discover(t.Context(), st, l, q, c.now, pause)
	if e != nil || !changed {
		t.Fatal("withdrawal not exercised", e)
	}
	balance, _ := l.Status()
	if balance.Used.Files != 0 || result.CopyFrom != "" || result.Complete || len(result.Hits) == 0 ||
		!slices.ContainsFunc(result.Hits, func(h library.Hit) bool { return h.Source == "mit" }) ||
		strings.Contains(string(library.JSON(result)), src.Edition) ||
		slices.ContainsFunc(result.Sources, func(c library.Coverage) bool { return c.PMC != nil || len(c.Selection) > 0 }) {
		t.Error("stale authority, residual selector or lost independent result", result.Status, balance.Used.Files)
	}
}
