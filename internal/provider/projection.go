// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"crypto/md5" // Upstream object validator only. Approval always requires SHA-256.
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func allowedLocation(t Template, r Record) bool {
	a := r.Archive
	return a != nil && r.ID+"."+r.Version == t.Query.ID && r.License == "CC0" && r.Status == "" && !r.Manuscript && a.Open && !a.Historical && !a.Retracted && a.MID == "" && (t.Query.Op == "jats" || a.PDFValidator != "")
}
func prepareCopy(ctx context.Context, t Template, meta Record, r *Response) error {
	if !allowedLocation(t, meta) || len(r.Original) == 0 {
		return library.Denied
	}
	if t.Query.Op == "pdf" {
		if fmt.Sprintf("%x", md5.Sum(r.Original)) != meta.Archive.PDFValidator {
			return library.Conflict
		}
		d, e := document.Read(ctx, document.Binary(), r.Original, 0)
		if e != nil {
			return e
		}
		r.Page.Text = d.Text
		r.Page.Items = []Record{meta}
		return nil
	}
	if len(r.Page.Items) != 1 {
		return library.Invalid
	}
	a := r.Page.Items[0]
	if a.ID != meta.ID || a.Version != meta.Version || a.Title != meta.Title || a.Archive == nil || a.Archive.PMID != meta.Archive.PMID || library.DOI(a.DOI) != library.DOI(meta.DOI) || a.License != pmcCC0 || a.Manuscript || a.Status != "" {
		return library.Denied
	}
	return nil
}

func localTitle(q library.Question, r Record) bool {
	fold := strings.ToLower
	if strings.HasPrefix(r.Language, "tr") {
		fold = func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
	}
	titles := fold(r.Title + " " + strings.Join(r.OtherTitles, " "))
	for _, v := range []string{q.Query, q.Turkish} {
		words := strings.FieldsFunc(fold(v), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
		if len(words) == 0 {
			continue
		}
		all := true
		for _, w := range words {
			all = all && strings.Contains(titles, w)
		}
		if all {
			return true
		}
	}
	return false
}

// Construct an allowlist projection. A link never carries a response body,
// post title, snippet, username or abstract into the search index.
func projectPublicRecord(t Template, r Record, practice, hosted bool) (library.Edition, map[string]string, error) {
	a := t.Query
	p, _ := Lookup(a.Provider)
	fields := map[string]string{}
	m := library.Edition{Source: p.ID, Native: r.ID, Work: p.ID + ":" + r.ID, Title: r.Title, Date: r.Date, Basis: p.Clock, Kind: r.Type, Language: r.Language, Link: r.Link, DOI: r.DOI, Version: r.Version, Status: noticeAction(r.Status)}
	m.Rights = library.Rights{Basis: "private research · " + p.Retention, Reviewer: "owner", Reviewed: p.Review, Evidence: p.Evidence, Attribution: p.Attribution, Limits: "personal library only, no redistribution", Discover: true, Retain: true, Index: true, Display: true, Host: hosted}
	if practice {
		m.Source = "practice_" + p.ID
		m.Title = "[Practice] " + m.Title
		m.Rights = library.ExampleRights()
		m.Link = ""
		m.Note = "Synthetic training record"
	}
	if m.Kind == "" {
		m.Kind = "article"
	}
	if m.Title == "" {
		m.Title = m.Kind + " " + r.ID
	}
	if p.Retention == "link" {
		if r.Link == "" {
			return m, nil, library.Denied
		}
		m.DOI, m.Version = "", ""
		m.Title = p.ID + " · " + m.Kind + " · " + r.Link
		if r.Feed != nil {
			m.Title = r.Feed.Role + " · " + r.Link
			m.Native = library.Hash([]byte(r.Link))
			m.Work = p.ID + ":" + m.Native
		}
		if hnSource(a.Provider) {
			if _, e := hnPointer(r); e != nil {
				return m, nil, e
			}
			m.Title = "Hacker News · " + r.Type + " " + r.ID
			m.Work = "hn:" + r.ID
			if r.HN.Story != "" {
				m.Work = "hn:" + r.HN.Story
				fields["story_id"] = r.HN.Story
			}
			fields["parent"] = r.Parent
			fields["ranked_children"] = strings.Join(r.Kids, ",")
		}
		return m, fields, nil
	}
	if p.Retention != "facts" && p.Retention != "open" {
		return m, nil, library.Denied
	}
	if doi := library.DOI(m.DOI); doi != "" {
		m.Work = "doi:" + doi
		if m.Link == "" && !practice && library.SafeLink("https://doi.org/"+doi) {
			m.Link = "https://doi.org/" + doi
		}
	}
	if practice {
		m.Work = "practice:" + m.Work
	}
	if r.Preprint != nil {
		m.Work = "arxiv:" + r.Preprint.Base
		fields["journal_doi"] = r.Preprint.JournalDOI
		m.Basis = "first submission"
		fields["revision_time"] = r.Updated
		fields["authors"] = bibJoin(r.Preprint.Authors)
		fields["categories"] = strings.Join(r.Preprint.Categories, ", ")
		fields["journal"] = r.Journal
	}
	if r.Archive != nil {
		fields["pmid"] = r.Archive.PMID
		fields["version"] = r.Version
		fields["license"] = r.License
		if pmcBase.MatchString(r.ID) {
			m.Link = "https://pmc.ncbi.nlm.nih.gov/articles/" + r.ID + "/"
		}
	}
	if t.File {
		m.Rights.Basis = "CC0-1.0 · verified version and approved hash"
		m.Rights.Quote = true
		m.Rights.Retrieve = true
		m.Tool, m.Media = jatsReader, "application/xml"
		if a.Op == "pdf" {
			m.Tool, m.Media = document.PDFTool, "application/pdf"
		}
	}
	if r.Work != nil {
		fields["pmid"] = r.Work.PMID
		fields["pmcid"] = r.Work.PMCID
		fields["work_type"] = r.Work.Kind
		fields["authors"] = bibJoin(r.Work.Authors)
		fields["publication_precision"] = r.Work.Precision
		fields["retraction_flag"] = r.Work.Retracted
		fields["pulled_flag"] = r.Work.Pulled
		fields["updated"] = r.Updated
		if r.Work.Kind == "preprint" || r.Work.Kind == "dataset" {
			m.Kind = r.Work.Kind
		}
		if r.Work.Primary != nil && library.SafeLink(r.Work.Primary.Landing) {
			fields["landing"] = r.Work.Primary.Landing
		}
	}
	if r.Crossref != nil {
		fields["journal"] = r.Crossref.Journal
		fields["work_type"] = r.Crossref.Kind
		fields["indexed"] = r.Updated
		m.Basis = r.Crossref.DatePath
		if m.Basis == "" {
			m.Basis = "publication unknown"
		}
		if r.Type != "notice" {
			switch r.Crossref.Kind {
			case "dataset":
				m.Kind = "dataset"
			case "posted-content":
				m.Kind = "posted-content"
				if r.Crossref.Preprint {
					m.Kind = "preprint"
				}
			case "book", "book-chapter", "proceedings-article", "peer-review", "report", "dissertation":
				m.Kind = r.Crossref.Kind
			}
		}
		fields["authors"] = strings.Join(r.Crossref.Authors, " · ")
		fields["references"] = strings.Join(r.Crossref.ReferenceDOIs, ",")
		if len(r.Crossref.Notices) > 0 {
			fields["updates"] = string(library.JSON(r.Crossref.Notices))
			for _, v := range r.Crossref.Notices {
				if v.Affected == library.DOI(m.DOI) && noticeAction(v.Type) != "" && m.Status != "retracted" {
					m.Status = noticeAction(v.Type)
				}
			}
		}
	}
	if r.Citation != nil {
		fields["pmcid"] = r.Citation.PMCID
		fields["journal"] = r.Citation.Source
		fields["authors"] = strings.Join(r.Citation.Authors, " · ")
		m.Link = "https://pubmed.ncbi.nlm.nih.gov/" + r.ID + "/"
	}
	if len(r.References) > 0 {
		fields["references"] = strings.Join(r.References, ",")
	}
	if len(r.Related) > 0 {
		fields["related"] = strings.Join(r.Related, ",")
	}
	if p.ID == "opencitations" {
		fields["citing"] = library.DOI(r.Parent)
		fields["cited"] = library.DOI(r.Related[0])
		m.Title = "Citation · " + fields["citing"] + " → " + fields["cited"]
		m.Kind = "citation"
	}
	if !practice && (scholarly(a.Provider) || r.Citation != nil) {
		// Store only reviewed factual fields in the local bibliography. Journal
		// references on preprints are reports, not publication identities.
		extra := obj{}
		var names []string
		switch {
		case r.Crossref != nil:
			names = r.Crossref.Authors
			if r.Crossref.Journal != "" {
				extra["container-title"] = r.Crossref.Journal
			}
		case r.Citation != nil:
			names = r.Citation.Authors
			for k, v := range map[string]string{"container-title": r.Citation.Source, "volume": r.Citation.Volume, "issue": r.Citation.Issue, "page": r.Citation.Pages} {
				if v != "" {
					extra[k] = v
				}
			}
		case r.Work != nil:
			names = r.Work.Authors
		case r.Preprint != nil:
			names = r.Preprint.Authors
		}
		if len(names) > 0 {
			authors := make([]obj, len(names))
			for i, name := range names {
				authors[i] = obj{"literal": name}
			}
			extra["author"] = authors
		}
		if m.Language != "" {
			extra["language"] = m.Language
		}
		if len(extra) > 0 {
			m.CSL = library.JSON(extra)
		}
	}
	if m.Title == "" || len(library.JSON(fields)) > 128<<10 {
		return m, nil, library.Invalid
	}
	return m, fields, nil
}

func (x *simulationState) keepPublic(q library.Question, t Template, resp *Response) error {
	a := t.Query
	var inputs []library.Input
	var observations []library.Observation
	captured := x.now().UTC().Format(time.RFC3339Nano)
	if resp.CacheCapture != "" {
		captured = resp.CacheCapture
	}
	for index, r := range resp.Page.Items {
		if len(x.run.Observations)+len(inputs) >= 600 {
			resp.Coverage.Status = "partial"
			resp.Coverage.Reason = "600 observation limit"
			break
		}
		if (a.Op == "feed" || a.Provider == "doaj") && !localTitle(q, r) {
			resp.Coverage.Skipped++
			continue
		}
		if r.Status == "absent" || r.Status == "deleted" || r.Status == "unsupported" {
			resp.Coverage.Skipped++
			resp.Coverage.Status = "partial"
			resp.Coverage.Reason = "unavailable or unsupported record"
			continue
		}
		m, fields, err := projectPublicRecord(t, r, x.run.Mode == "practice", x.store.Profile.Version == "hosted-small/1")
		if err != nil {
			resp.Coverage.Skipped++
			resp.Coverage.Status = "partial"
			resp.Coverage.Reason = "record outside permitted projection"
			continue
		}
		inputs = append(inputs, library.Input{Meta: m, Text: resp.Page.Text, Original: resp.Original})
		o := library.Observation{ID: library.ID("obs"), Route: library.Digest(t), Rights: m.Rights.Basis, Basis: m.Basis, Kind: m.Kind, Provider: a.Provider, Adapter: t.Mapper, Native: m.Native, Variant: a.Language, Rank: max(index+1, r.PagePosition) + a.Page*pageSize(a), Reason: x.run.Mode + " · " + a.Op, Captured: captured, Fields: fields}
		if x.selection != nil && a.Op == "resolve" && a.Provider != "pubmed" {
			o.Rank = 0
			o.Reason = "identifier lookup"
		}
		if scholarly(a.Provider) {
			switch a.Op {
			case "resolve", "locate", "notices":
				// Identifier confirmations have provenance but no search rank.
				o.Rank = 0
				o.Reason = a.Op + " lookup"
			case "search":
				if a.Tag == "topic" {
					fields["title_terms"] = titleTerms(a, m.Title)
				}
			}
		}
		o.Digest = library.Digest([]any{m, fields})
		observations = append(observations, o)
	}
	if len(inputs) == 0 {
		return nil
	}
	saved, err := x.store.Import(inputs)
	if err != nil {
		return err
	}
	route := routeFor(a.Provider)
	for i, m := range saved {
		observations[i].Edition = m.ID
		x.lists[route] = append(x.lists[route], library.HitFor(m, x.run.Mode, "", x.now()))
	}
	x.run.Observations = append(x.run.Observations, observations...)
	return nil
}
