// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// File previews are part of the confirmation digest. They describe
// synthetic artifacts only, without an address supplied by a user.
type CopyReview struct {
	Action        string `json:"file_action"`
	Stored        string `json:"stored_edition,omitempty"`
	StoredWarning string `json:"stored_warning,omitempty"`
	From          string `json:"from_edition,omitempty"`
	Source        string `json:"source,omitempty"`
	Title         string `json:"source_title,omitempty"`
	Status        string `json:"source_status,omitempty"`
	SourceAuthors string `json:"source_authors,omitempty"`
	PMCID         string `json:"pmcid"`
	DOI           string `json:"doi"`
	Author        string `json:"author"`
	FileTitle     string `json:"file_title"`
	Grant         string `json:"grant"`
	Format        string `json:"format"`
	Bytes         int    `json:"bytes"`
	Digest        string `json:"sha256"`
	Resolution    string `json:"resolution"`
}

func (sc Scenario) LinkedCopy() bool { return sc.FromEdition != "" || sc.CloudGap }

func (sc Scenario) pmcScope() error {
	if sc.ArchiveID != "" && (!slices.Contains(sc.Sources, "pmc_id") || !slices.Contains([]string{"pmid", "pmcid", "edition", "mid"}, sc.ArchiveID) || sc.ArchiveID == "mid" && (sc.CloudCopy || sc.Copy || slices.Contains(sc.Sources, "pmc_cloud"))) {
		return library.Invalid
	}
	if !sc.LinkedCopy() {
		return nil
	}
	if sc.Base == "" || sc.FromEdition != "" && sc.CloudGap || len(sc.FromEdition) > 80 || sc.Copy == sc.CloudCopy || sc.ArchiveID != "" ||
		sc.Cache || sc.TwoPages || sc.Extended || sc.Bilingual || sc.Resume || sc.Scheduled || sc.PageGap != "" || sc.Action != "" || sc.ChangedPDF || len(sc.Offline) > 0 {
		return library.Invalid
	}
	target := "pmc"
	if sc.CloudCopy {
		target = "pmc_cloud"
	}
	if !slices.Equal(sc.Sources, []string{target}) && !slices.Equal(sc.Sources, []string{"pmc_id", target}) {
		return library.Invalid
	}
	if sc.CloudGap && (!sc.Copy || len(sc.Sources) != 1) {
		return library.Invalid
	}
	return nil
}

func (sc Scenario) converterID() string {
	return map[string]string{"": "10.0000/plot-a", "pmid": "31001", "pmcid": "PMC100", "edition": "PMC100.2", "mid": "NIHMS100"}[sc.ArchiveID]
}

func (sc Scenario) CopyPreview(plan []Template) *CopyReview {
	for _, t := range plan {
		if !t.File {
			continue
		}
		v := sc.selection
		v.Action, v.Stored, v.StoredWarning = sc.candidate.action, sc.candidate.id, sc.candidate.warning
		v.PMCID, v.DOI = pmcObjectKey, "10.0000/plot-a"
		v.Grant, v.Author, v.FileTitle = "CC0-1.0 · authored exercise only", "A. Example", pmcJournalTitle
		v.Digest = pmcFileApproval(t, sc.ChangedPDF)
		v.Resolution = "known versioned PMCID"
		if slices.Contains(sc.Sources, "pmc_id") {
			v.Resolution = "converter check before transfer"
		}
		if t.Query.Op == "jats" {
			v.Format, v.Bytes = "JATS", len(exampleJATS)
		} else {
			v.Format, v.Bytes = "PDF", len(examplePDF(sc.ChangedPDF))
		}
		return &v
	}
	return nil
}

// Bind a single explicit review to a visible edition in an existing
// discovery. Never use a selected title or identifier as a request value.
// All network shapes remain fixed and the transport remains simulated.
func (sc Scenario) selectCopy(st *library.Store) (Scenario, error) {
	if err := sc.pmcScope(); err != nil {
		return sc, err
	}
	if !sc.LinkedCopy() {
		return sc, nil
	}
	r, e := st.Run(sc.Base)
	if e != nil || r.Mode != "simulation" && !(r.Mode == "copy" && sc.CloudGap) || r.Tick != nil || len(r.Observations) >= 600 {
		return sc, library.Denied
	}
	q, e := st.Question(r.Question)
	if e != nil || r.Lineage != library.Digest(q) {
		return sc, library.Conflict
	}
	if slices.ContainsFunc(r.Sources, func(c library.Coverage) bool { return c.Source == "rights" && c.Status == "denied" }) {
		return sc, library.Denied
	}
	if sc.CloudGap {
		if slices.ContainsFunc(r.Sources, func(c library.Coverage) bool { return c.Source == "pmc" && c.Operation == "jats" }) {
			return sc, library.Conflict
		}
		for _, c := range r.Sources {
			if c.Source != "pmc_cloud" || c.Operation != "locate" && c.Operation != "pdf" || c.Status == "ok" || c.Status == "empty" {
				continue
			}
			want := mustTemplate(Query{Provider: "pmc_cloud", Op: c.Operation, ID: pmcObjectKey})
			if c.Fingerprint != library.Digest(want) {
				continue
			}
			sc.selection = CopyReview{Source: "pmc_cloud", Status: "Cloud gap · verify JATS separately"}
			return sc, nil
		}
		return sc, library.Conflict
	}
	if !slices.ContainsFunc(r.Hits, func(h library.Hit) bool { return h.Edition == sc.FromEdition && h.Study == "trial-A" }) {
		return sc, library.Denied
	}
	m, e := st.Edition(sc.FromEdition)
	if e != nil || !m.Rights.Allows(st.Now()) || !m.Rights.Discover || !m.Rights.Display || m.Hash != "" || library.DOI(m.DOI) != "10.0000/plot-a" || m.Work != "sim-A" || m.Study != "trial-A" {
		return sc, library.Denied
	}
	switch m.Source {
	case "openalex":
		if m.Native != "W100" || m.Title != "Noon canopy temperature and shade" || len(sc.Sources) != 1 {
			return sc, library.Conflict
		}
	case "crossref":
		if m.Native != "10.0000/plot-a" || m.Title != pmcJournalTitle || len(sc.Sources) != 2 {
			return sc, library.Conflict
		}
	default:
		return sc, library.Denied
	}
	for _, o := range r.Observations {
		if o.Edition != m.ID || o.Native != m.Native || o.Provider != m.Source || o.Fields["title"] != m.Title || library.DOI(o.Fields["doi"]) != "10.0000/plot-a" {
			continue
		}
		if m.Source == "openalex" && o.Fields["pmcid"] != "PMC100" {
			continue
		}
		if !slices.Contains(strings.Split(o.Fields["authors"], " · "), "A. Example") {
			continue
		}
		sc.selection = CopyReview{From: m.ID, Source: m.Source, Title: m.Title, Status: m.Warning(st.Now()), SourceAuthors: o.Fields["authors"]}
		return sc, nil
	}
	return sc, library.Conflict
}

func (sc Scenario) sameSource(s *library.Store) bool {
	current, err := sc.selectCopy(s)
	return err == nil && current.selection == sc.selection
}

func (x *simulationState) linkCopy(r library.Run) {
	keep := map[string]library.Coverage{}
	for _, c := range r.Sources {
		c.Preserved = true
		c.Attempts, c.Bytes, c.Credits = 0, 0, 0
		c.Receipts = nil
		c.Checkpoint = "unchanged"
		x.run.Sources = append(x.run.Sources, c)
		if c.Fingerprint != "" {
			keep[c.Fingerprint] = c
		}
	}
	x.restore(r, keep)
	// Retain results and all earlier gaps. The new file decision has its
	// own checks, independent of every carried receipt.
	x.prior = nil
	x.run.Mode = "copy"
}
