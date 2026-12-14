// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// This approval table is limited to independently identified example
// artifacts. Neither an identifier nor a response header can extend it.
func pmcFileApproval(t Template, changed bool) string {
	if !t.File || t.Query.ID != pmcObjectKey {
		return ""
	}
	if t.Query.Provider == "pmc" && t.Query.Op == "jats" && !changed {
		return pmcJATSHash
	}
	if t.Query.Provider == "pmc_cloud" && t.Query.Op == "pdf" {
		if changed {
			return pmcChangedHash
		}
		return pmcInitialHash
	}
	return ""
}
func (g Grant) allowsFile(t Template) bool {
	if !t.File {
		return g.expectedHash == ""
	}
	if g.approvedObject != "" {
		return g.Manual && !g.Probe && g.approvedObject == t.Query.ID && pmcID.MatchString(t.Query.ID) && shaPattern.MatchString(g.expectedHash) && (t.Query.Op == "pdf" || t.Query.Op == "jats")
	}
	return g.expectedHash != "" && (g.expectedHash == pmcFileApproval(t, false) || g.expectedHash == pmcFileApproval(t, true))
}
func (g Grant) parseVerified(t Template, b []byte) (Page, error) {
	if t.File && (!g.allowsFile(t) || library.Hash(b) != g.expectedHash) {
		return Page{}, library.Denied
	}
	return Parse(t, b)
}
func pmcIdentityMatches(r Record) bool {
	x := r.Archive
	return x != nil && r.ID == "PMC100" && x.PMID == "31001" && library.DOI(r.DOI) == "10.0000/plot-a" && !r.Manuscript && x.MID == ""
}
func approvedPMCLocation(r Record, changed bool) bool {
	if !pmcIdentityMatches(r) || r.ID+"."+r.Version != pmcObjectKey || r.Status != "" || r.License != "CC0" || r.Title != pmcJournalTitle {
		return false
	}
	x := r.Archive
	if x.Citation != pmcJournalCitation || !x.Open || x.Historical || x.Retracted {
		return false
	}
	if changed {
		return x.PDFValidator == pmcChangedTag
	}
	return x.PDFValidator == pmcInitialTag
}
func approvedPMCArticle(r Record) bool {
	return pmcIdentityMatches(r) && r.ID+"."+r.Version == pmcObjectKey && r.Title == pmcJournalTitle && r.Archive.Author == "A. Example" && r.License == pmcCC0 && r.Status == ""
}

// A saved success describes the earlier pass. It cannot provide a file
// grant for a later pass. Repeat only the checks needed by a new transfer.
func recheckPendingCopies(templates []Template, kept map[string]library.Coverage) {
	for _, t := range templates {
		if !t.File {
			continue
		}
		key := library.Digest(t)
		if c, ok := kept[key]; ok && c.Status == "ok" && c.Observed == 1 {
			continue
		}
		delete(kept, key)
		for _, check := range templates {
			q := check.Query
			if q.Provider == "pmc_id" || q.Provider == "pmc_cloud" && q.Op == "locate" && t.Query.Provider == "pmc_cloud" {
				delete(kept, library.Digest(check))
			}
		}
	}
}

func (x *simulationState) archiveReceipt(t Template, reply Response, changed bool) library.Coverage {
	c := reply.Coverage
	id := t.Query.Provider
	x.checked[id] = false
	if id == "pmc_cloud" {
		x.cloud = Record{}
	}
	if c.Status != "ok" && c.Status != "partial" {
		return c
	}
	if c.HTTP != 200 || len(reply.Page.Items) != 1 || c.Observed != 1 {
		c.Status, c.Reason = "partial", "no unambiguous version record"
		return c
	}
	r := reply.Page.Items[0]
	info := r.Archive
	if info == nil || len(reply.Original) != 0 || len(reply.Page.Text) != 0 {
		c.Status, c.Reason = "partial", "metadata check failed"
		return c
	}
	a := &library.PMCCheck{PMID: info.PMID, MID: info.MID, Manuscript: r.Manuscript, DOI: library.DOI(r.DOI), PMCID: r.Version, Permit: "identifier only"}
	c.PMC = a
	if id == "pmc_id" {
		if info.Current {
			a.Current = "current"
		} else {
			a.Current = "not confirmed current"
		}
		if r.Version != "" {
			c.Selection = []string{r.Version}
		}
		x.checked[id] = c.Status == "ok" && pmcIdentityMatches(r) && r.Version == pmcObjectKey && info.Current
		if x.checked[id] {
			a.Permit = "matched identifier · file rights separate"
		} else if r.Manuscript {
			a.Permit = "manuscript · no file"
		} else if c.Status == "ok" {
			c.Status, c.Reason = "partial", "selected public version unconfirmed"
		}
		return c
	}
	a.PMCID = r.ID + "." + r.Version
	c.Selection = []string{a.PMCID}
	a.License, a.Retracted, a.Historical = r.License, info.Retracted, info.Historical
	a.Permit = "location only · file withheld"
	if c.Status == "ok" && approvedPMCLocation(r, changed) {
		x.checked[id] = true
		x.cloud = r
		a.Permit = "approved synthetic PDF · confirmation required"
		a.Expected = pmcInitialHash
		if changed {
			a.Expected = pmcChangedHash
		}
	} else if c.Status == "ok" {
		c.Status, c.Reason = "partial", "title, citation, status or object validator differs"
	}
	return c
}

type fileCandidate struct{ action, id, warning string }

// Resolve a source-specific, versioned candidate across this library only.
// A metadata match does not certify its bytes. Verify both objects again
// before adding an observation or a hit.
func fileInLibrary(s *library.Store, t Template, digest string) (fileCandidate, library.Edition) {
	stop := fileCandidate{action: "withhold"}
	if !t.File || t.Query.ID != pmcObjectKey || digest == "" {
		return stop, library.Edition{}
	}
	m, err := s.SelectedOriginal(t.Query.Provider, "PMC100", "2", digest)
	if err == library.Missing {
		return fileCandidate{action: "transfer"}, library.Edition{}
	}
	if err != nil || m.Title != pmcJournalTitle || m.Work != "sim-A" || m.Study != "trial-A" || library.DOI(m.DOI) != "10.0000/plot-a" || m.Rights != library.ExampleRights() {
		return stop, library.Edition{}
	}
	if t.Query.Op == "pdf" && (m.Media != "application/pdf" || m.Tool != document.PDFTool) ||
		t.Query.Op == "jats" && (m.Media != "application/xml" || m.Tool != jatsReader) {
		return stop, library.Edition{}
	}
	return fileCandidate{action: "reuse", id: m.ID, warning: m.Warning(s.Now())}, m
}

// Re-open the independently hashed copy. A saved derivative or old
// snapshot by itself never establishes a match to the current object.
func (x *simulationState) storedPMC(ctx context.Context, t Template, m library.Edition, expected string) (Record, error) {
	b, e := x.store.Read(m.ID, true)
	if e != nil || m.Original != expected || library.Hash(b) != expected || m.Source != t.Query.Provider || m.Native+"."+m.Version != t.Query.ID {
		return Record{}, library.Damaged
	}
	if _, e = x.store.Read(m.ID, false); e != nil {
		return Record{}, e
	}
	if t.Query.Op == "jats" {
		p, err := Parse(t, b)
		if err != nil || len(p.Items) != 1 || !approvedPMCArticle(p.Items[0]) || library.Hash(p.Text) != m.Hash || m.Tool != jatsReader {
			return Record{}, library.Damaged
		}
		return p.Items[0], nil
	}
	if !approvedPMCLocation(x.cloud, expected == pmcChangedHash) {
		return Record{}, library.Denied
	}
	d, err := document.Read(ctx, document.Binary(), b, 0)
	if err != nil || library.Hash(d.Text) != m.Hash {
		return Record{}, library.Damaged
	}
	return x.cloud, nil
}
