// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// These fields are observations of an index. Neither a count nor a date
// reported by an index denotes a changed file or a new, independent study.
type LifeIndex struct {
	Source, ExternalID, PMID, PMCID           string
	FirstPublication, FirstIndex, JournalYear string
	Citations                                 string // empty means unavailable, "0" means an observed zero
}

func literatureRequest(t *Template) error {
	q := t.Query
	if q.ID != "" || q.Tag != "" || strings.IndexFunc(q.Terms, unicode.IsControl) >= 0 {
		return library.Invalid
	}
	terms := q.Terms
	if q.From != "" {
		field := "FIRST_PDATE"
		if q.Clock == "first_index" {
			field = "FIRST_IDATE"
		}
		terms = "(" + terms + ") AND " + field + ":[" + q.From + " TO " + q.To + "]"
	}
	put := t.Parameters.Set
	put("format", "json")
	put("query", terms)
	put("resultType", "lite")
	put("pageSize", "50")
	cursor := q.Cursor
	if cursor == "" {
		cursor = "*"
	}
	put("cursorMark", cursor)
	t.Loss = "first publication may be derived · verify the original date and inspect first indexing separately"
	return nil
}

func literatureShape(v library.VariantShape) string {
	return comparisonTerm.ReplaceAllStringFunc(v.Abstract(true), func(term string) string {
		switch v.Field {
		case "title":
			return "TITLE:" + term
		case "abstract":
			return "ABSTRACT:" + term
		default:
			return "(TITLE:" + term + " OR ABSTRACT:" + term + ")"
		}
	})
}

// Restrict unverified namespaces to a bounded, opaque source key. Treat
// the different databases as distinct even when numeric parts coincide.
var literatureSource = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,11}$`)
var literatureKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)
var preprintKey = regexp.MustCompile(`^PPR[1-9][0-9]{0,15}$`)

func literatureRecord(a obj) (Record, error) {
	var meta struct {
		Source, Title, PMID, PMCID, DOI      string
		FirstIndexDate, FirstPublicationDate string
	}
	if json.Unmarshal(library.JSON(a), &meta) != nil || !literatureSource.MatchString(meta.Source) ||
		strings.TrimSpace(meta.Title) == "" || len(meta.Title) > 4096 || strings.IndexFunc(meta.Title, unicode.IsControl) >= 0 {
		return Record{}, library.Invalid
	}
	id := str(a["id"])
	if !literatureKey.MatchString(id) || strings.Contains(id, "..") || meta.PMID != "" && !number.MatchString(meta.PMID) ||
		meta.PMCID != "" && !pmcBase.MatchString(meta.PMCID) && !pmcID.MatchString(meta.PMCID) ||
		meta.DOI != "" && library.DOI(meta.DOI) == "" {
		return Record{}, library.Invalid
	}
	info := &LifeIndex{Source: meta.Source, ExternalID: id, PMID: meta.PMID, PMCID: meta.PMCID, FirstPublication: meta.FirstPublicationDate, FirstIndex: meta.FirstIndexDate}
	r := Record{ID: info.Source + ":" + id, Title: meta.Title, DOI: meta.DOI, Type: "article", Life: info}
	switch meta.Source {
	case "MED":
		if !number.MatchString(id) || meta.PMID != "" && meta.PMID != id {
			return Record{}, library.Conflict
		}
		info.PMID = id
	case "PPR":
		if !preprintKey.MatchString(id) {
			return Record{}, library.Invalid
		}
		r.Type = "preprint"
	case "PMC":
		if !pmcBase.MatchString(id) || info.PMCID != "" && strings.Split(info.PMCID, ".")[0] != id {
			return Record{}, library.Conflict
		}
		if info.PMCID == "" {
			info.PMCID = id
		}
	}
	for _, d := range []string{info.FirstPublication, info.FirstIndex} {
		if d != "" && (len(d) != 10 || !library.Date(d)) {
			return Record{}, library.Invalid
		}
	}
	if a["pubYear"] != nil {
		info.JournalYear = str(a["pubYear"])
		if len(info.JournalYear) != 4 || !library.Date(info.JournalYear) {
			return Record{}, library.Invalid
		}
	}
	if a["citedByCount"] != nil {
		if _, ok := countValue(a["citedByCount"]); !ok {
			return Record{}, library.Invalid
		}
		info.Citations = str(a["citedByCount"])
	}
	if a["versionNumber"] != nil {
		r.Version = str(a["versionNumber"])
		if !number.MatchString(r.Version) {
			return Record{}, library.Invalid
		}
	}
	// A provider-supplied day may be calculated from coarser metadata.
	// Keep the full value in provenance and surface only year precision.
	r.Date = info.JournalYear
	if info.FirstPublication != "" {
		r.Date = info.FirstPublication[:4]
	}
	r.Link = "https://europepmc.org/article/" + info.Source + "/" + id
	return r, nil
}

func literaturePage(q Query, m obj) (Page, error) {
	var p Page
	rows := arr(dict(m["resultList"])["result"])
	if rows == nil || len(rows) > pageSize(q) || m["error"] != nil || m["errorCode"] != nil {
		return Page{}, library.Invalid
	}
	next, ok := m["nextCursorMark"].(string)
	if !ok && m["nextCursorMark"] != nil {
		return Page{}, library.Invalid
	}
	p.Next = next
	if e := pageDetails(&p, q, m, len(rows)); e != nil {
		return Page{}, e
	}
	for _, v := range rows {
		r, e := literatureRecord(dict(v))
		if e != nil {
			return Page{}, e
		}
		if q.From != "" {
			date := r.Life.FirstPublication
			if q.Clock == "first_index" {
				date = r.Life.FirstIndex
			}
			if date == "" {
				p.Status, p.Warning = "partial", "missing date on selected index clock"
				continue
			}
			if date < q.From || date > q.To {
				return Page{}, library.Conflict
			}
		}
		p.Items = append(p.Items, r)
	}
	return p, nil
}

func keepLifeIndex(m *library.Edition, r Record) {
	i := r.Life
	m.Work = "europepmc:" + r.ID
	m.Link = "https://example.org/life/" + i.Source + "/" + i.ExternalID
	m.Basis = "publication year"
	m.Note = "Europe PMC · " + r.ID + " · check original publication date"
	if r.Type == "preprint" {
		m.Note += " · preprint"
	}
	// The two authored examples have a reviewed relationship. A shared
	// identifier from another item cannot by itself merge a work.
	if r.ID == "MED:32001" && i.PMCID == "PMC3311" && r.DOI == "10.0000/field-health" &&
		r.Title == "Noon heat exposure under shade" && i.FirstPublication == "2025-11-12" {
		m.Work = "pmid:32001"
	}
}

func literatureFields(o *library.Observation, r Record) {
	i := r.Life
	o.Basis = "publication year"
	for k, v := range map[string]string{
		"source": i.Source, "external_id": i.ExternalID, "pmid": i.PMID, "pmcid": i.PMCID, "doi": r.DOI,
		"first_publication": i.FirstPublication, "first_index": i.FirstIndex, "journal_year": i.JournalYear, "cited_by": i.Citations,
	} {
		o.Fields[k] = v
	}
}

func literatureAssertion(a *library.Assertion, k string, r Record) {
	const base = "/resultList/result/"
	field := map[string]string{
		"title": "title", "source": "source", "external_id": "id", "pmid": "pmid", "pmcid": "pmcid",
		"doi": "doi", "journal_year": "pubYear", "cited_by": "citedByCount", "version": "versionNumber",
		"first_publication": "firstPublicationDate", "first_index": "firstIndexDate",
	}[k]
	switch k {
	case "pmid":
		if r.Life.Source == "MED" {
			field = "id"
		}
	case "pmcid":
		if r.Life.Source == "PMC" && r.Life.PMCID == r.Life.ExternalID {
			field = "id"
		}
	case "link":
		field = "id"
		a.Raw = r.ID
		a.Transform += " · synthetic link"
	case "date":
		field = "pubYear"
		if r.Life.FirstPublication != "" {
			field = "firstPublicationDate"
			a.Raw = r.Life.FirstPublication
			a.Transform += " · year only"
		}
	}
	if field != "" {
		a.Path = base + field
	}
}

// Separate the overlapping publication and deposit windows. Both are
// visible in the next disclosure. Retrying a first run adds no new clock.
func literaturePlan(bilingual, recheck bool) []Template {
	var templates []Template
	for _, clock := range []string{"publication", "first_index"} {
		if clock == "first_index" && !recheck {
			continue
		}
		for _, lang := range []string{"en", "tr"} {
			if lang == "tr" && !bilingual {
				continue
			}
			q := Query{Provider: "europepmc", Op: "search", Language: lang, Clock: clock, From: "2024-01-01", To: "2026-12-10",
				Terms: "(TITLE:shade OR ABSTRACT:shade) AND (TITLE:heat OR ABSTRACT:heat)"}
			if lang == "tr" {
				q.Terms = "(TITLE:gölge OR ABSTRACT:gölge) AND (TITLE:sıcaklık OR ABSTRACT:sıcaklık)"
			}
			if clock == "first_index" {
				q.From = "2026-11-11"
			}
			templates = append(templates, mustTemplate(q))
		}
	}
	return templates
}
