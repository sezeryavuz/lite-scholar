// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type WorkLocation struct {
	ID      string `json:"id,omitempty"`
	DOI     string `json:"doi,omitempty"`
	Source  string `json:"source,omitempty"`
	Version string `json:"version,omitempty"`
	License string `json:"license,omitempty"`
	Open    string `json:"open,omitempty"`
	Landing string `json:"landing,omitempty"`
	PDF     string `json:"pdf,omitempty"`
}

type OpenWork struct {
	RawID, RawDate, Precision, Year string
	Kind, PMID, PMCID               string
	RawPMID, RawPMCID               string
	AlternateTitle, AlternateDOI    bool
	PDF, TEI, Searchable            string
	Retracted, Pulled               string
	AbstractIndex                   bool
	Primary, Best                   *WorkLocation
	Locations                       []WorkLocation
	LocationCount                   int
	Authors                         []string
}

func (w *OpenWork) clone() *OpenWork {
	if w == nil {
		return nil
	}
	c := *w
	c.Authors = slices.Clone(w.Authors)
	c.Primary = copyValue(w.Primary)
	c.Best = copyValue(w.Best)
	c.Locations = slices.Clone(w.Locations)
	return &c
}

func openalexPage(p *Page, q Query, m obj) (any, error) {
	if q.Op != "search" && q.Op != "incoming" {
		return []any{m}, nil
	}
	meta := dict(m["meta"])
	n, ok := measuredInt(meta["count"])
	if !ok {
		return nil, badField("count", meta["count"])
	}
	if raw, exists := meta["page"]; exists {
		if page, ok := measuredInt(raw); !ok || page != q.Page+1 {
			return nil, fieldFault("page", library.Conflict)
		}
	}
	if raw, exists := meta["per_page"]; exists {
		if size, ok := measuredInt(raw); !ok || size != pageSize(q) {
			return nil, fieldFault("per_page", library.Conflict)
		}
	}
	if meta["next_cursor"] != nil {
		return nil, fieldFault("next_cursor", library.Conflict)
	}
	p.Total = &n
	if n > pageSize(q)*(q.Page+1) {
		p.Next = strconv.Itoa(q.Page + 1)
	}
	return m["results"], nil
}

func openalexID(v any) string {
	raw, ok := v.(string)
	if !ok {
		return ""
	}
	id := strings.TrimPrefix(raw, "https://openalex.org/")
	if work.MatchString(id) {
		return id
	}
	return ""
}

func (w *OpenWork) identifiers(r *Record, a obj) error {
	r.ID = openalexID(a["id"])
	if r.ID == "" {
		return badField("id", a["id"])
	}
	w.RawID = str(a["id"])
	ids := dict(a["ids"])
	if ids == nil && a["ids"] != nil {
		return library.Invalid
	}
	if ids["openalex"] != nil && openalexID(ids["openalex"]) != r.ID {
		return fieldFault("ids/openalex", library.Conflict)
	}
	var err error
	r.DOI, err = bibDOI(a["doi"])
	if err != nil {
		return fieldFault("doi", err)
	}
	if ids["doi"] != nil {
		doi, e := bibDOI(ids["doi"])
		if e != nil || r.DOI != "" && library.DOI(doi) != library.DOI(r.DOI) {
			return fieldFault("ids/doi", library.Conflict)
		}
		if r.DOI == "" {
			w.AlternateDOI = true
			r.DOI = doi
		}
	}
	if raw := ids["pmid"]; raw != nil {
		s, ok := raw.(string)
		if !ok {
			return library.Invalid
		}
		for _, prefix := range []string{"https://pubmed.ncbi.nlm.nih.gov/", "https://www.ncbi.nlm.nih.gov/pubmed/"} {
			if suffix, found := strings.CutPrefix(s, prefix); found {
				s = strings.TrimSuffix(suffix, "/")
				break
			}
		}
		if !number.MatchString(s) {
			return library.Invalid
		}
		w.RawPMID, w.PMID = str(raw), s
	}
	if raw := ids["pmcid"]; raw != nil {
		s, ok := raw.(string)
		if !ok {
			return library.Invalid
		}
		for _, prefix := range []string{"https://pmc.ncbi.nlm.nih.gov/articles/", "https://www.ncbi.nlm.nih.gov/pmc/articles/"} {
			if suffix, found := strings.CutPrefix(s, prefix); found {
				s = strings.TrimSuffix(suffix, "/")
				break
			}
		}
		if !strings.HasPrefix(s, "PMC") || !number.MatchString(strings.TrimPrefix(s, "PMC")) && !pmcID.MatchString(s) {
			return library.Invalid
		}
		w.RawPMCID, w.PMCID = str(raw), s
	}
	return nil
}

func (w *OpenWork) dates(r *Record, a obj) error {
	if raw := a["publication_year"]; raw != nil {
		n, ok := measuredInt(raw)
		if !ok || n < 1000 || n > 9999 {
			return fieldFault("publication_year", library.Invalid)
		}
		w.Year = strconv.Itoa(n)
	}
	w.Precision = "unknown"
	if raw := a["publication_date_precision"]; raw != nil {
		if raw != "day" && raw != "month" && raw != "year" {
			return fieldFault("publication_date_precision", library.Invalid)
		}
		w.Precision = str(raw)
	}
	if raw := a["publication_date"]; raw != nil {
		date, ok := raw.(string)
		if !ok || len(date) != 10 || !library.Date(date) || strings.HasPrefix(date, "0000") {
			return fieldFault("publication_date", library.Invalid)
		}
		if w.Year != "" && w.Year != date[:4] {
			return fieldFault("publication_date", library.Conflict)
		}
		w.RawDate, r.Date = date, date
		switch w.Precision {
		case "month":
			if date[8:] != "01" {
				return fieldFault("publication_date", library.Conflict)
			}
			r.Date = date[:7]
		case "year":
			if date[5:] != "01-01" {
				return fieldFault("publication_date", library.Conflict)
			}
			r.Date = date[:4]
		}
	} else if w.Precision == "day" || w.Precision == "month" {
		return fieldFault("publication_date", library.Invalid)
	} else if w.Year != "" {
		r.Date = w.Year
		w.Precision = "year"
	}
	if raw := a["updated_date"]; raw != nil {
		s, ok := raw.(string)
		if !ok {
			return fieldFault("updated_date", library.Invalid)
		}
		if len(s) == 10 && library.Date(s) {
			r.Updated = s
		} else {
			// The API also exposes date-times without a timezone. Never guess a
			// local offset. Retain only the calendar date when no offset exists.
			value, e := time.Parse(time.RFC3339Nano, s)
			if e == nil {
				r.Updated = value.UTC().Format(time.RFC3339Nano)
			} else {
				local, err := time.Parse("2006-01-02T15:04:05", s)
				if err != nil {
					return fieldFault("updated_date", library.Invalid)
				}
				r.Updated = local.Format(time.DateOnly)
			}
		}
	}
	return nil
}

func parseLocation(raw any) (*WorkLocation, error) {
	if raw == nil {
		return nil, nil
	}
	a := dict(raw)
	if a == nil {
		return nil, library.Invalid
	}
	loc := new(WorkLocation)
	var e error
	if loc.ID, e = bibText(a["id"], 512); e != nil {
		return nil, e
	}
	if loc.DOI, e = bibDOI(a["doi"]); e != nil {
		return nil, e
	}
	if strings.HasPrefix(loc.ID, "doi:") {
		key := library.DOI(loc.ID)
		if key == "" || loc.DOI != "" && key != library.DOI(loc.DOI) {
			return nil, library.Conflict
		}
		if loc.DOI == "" {
			loc.DOI = key
		}
	}
	if loc.License, e = bibText(a["license"], 96); e != nil {
		return nil, e
	}
	if loc.Open, e = bibBool(a["is_oa"]); e != nil {
		return nil, e
	}
	if loc.Version, e = bibText(a["version"], 80); e != nil {
		return nil, e
	}
	if loc.Version != "" && !slices.Contains([]string{"submittedVersion", "acceptedVersion", "publishedVersion"}, loc.Version) {
		return nil, library.Invalid
	}
	for field, expected := range map[string]bool{"is_published": loc.Version == "publishedVersion", "is_accepted": loc.Version == "acceptedVersion" || loc.Version == "publishedVersion"} {
		if v := a[field]; v != nil {
			value, ok := v.(bool)
			if !ok || loc.Version != "" && value != expected {
				return nil, library.Conflict
			}
		}
	}
	if raw := a["source"]; raw != nil {
		source := dict(raw)
		if source == nil {
			return nil, library.Invalid
		}
		if loc.Source, e = bibText(source["display_name"], 384); e != nil {
			return nil, e
		}
	}
	loc.Landing = bibSafeLink(a["landing_page_url"])
	loc.PDF = bibSafeLink(a["pdf_url"])
	if *loc == (WorkLocation{}) {
		return nil, library.Invalid
	}
	return loc, nil
}

func (w *OpenWork) copies(r *Record, a obj) error {
	var e error
	if w.Primary, e = parseLocation(a["primary_location"]); e != nil {
		return e
	}
	if w.Best, e = parseLocation(a["best_oa_location"]); e != nil {
		return e
	}
	if w.Best != nil && w.Best.Open == "false" {
		return library.Conflict
	}
	list, e := bibList(a["locations"], 100)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, entry := range list {
		loc, e := parseLocation(entry)
		if e != nil || loc == nil {
			return library.Invalid
		}
		if loc.ID != "" {
			if seen[loc.ID] {
				return library.Conflict
			}
			seen[loc.ID] = true
			for _, known := range []*WorkLocation{w.Primary, w.Best} {
				if known != nil && known.ID == loc.ID && *known != *loc {
					return library.Conflict
				}
			}
		}
		w.Locations = append(w.Locations, *loc)
	}
	w.LocationCount = len(list)
	if raw := a["locations_count"]; raw != nil {
		n, ok := measuredInt(raw)
		if !ok || n < len(list) || n > 1000000 || n == 0 && (w.Primary != nil || w.Best != nil) {
			return library.Conflict
		}
		w.LocationCount = n
	}
	if loc := w.Primary; loc != nil {
		r.Link = loc.Landing
		// The primary source's license applies to that one location. Never
		// transfer a right, version or download grant to the abstract work.
		r.Version = loc.Version
	}
	if r.Link == "" {
		r.Link = "https://openalex.org/" + r.ID
	}
	return nil
}

func (w *OpenWork) hasDOI(doi string) bool {
	if w == nil || doi == "" {
		return false
	}
	for _, p := range []*WorkLocation{w.Primary, w.Best} {
		if p != nil && library.DOI(p.DOI) == doi {
			return true
		}
	}
	return slices.ContainsFunc(w.Locations, func(loc WorkLocation) bool { return library.DOI(loc.DOI) == doi })
}

func openalexRecord(q Query, a obj) (Record, error) {
	w := new(OpenWork)
	r := Record{Type: "article", Work: w}
	if e := w.identifiers(&r, a); e != nil {
		if _, ok := e.(*scholarlyIssue); ok {
			return Record{}, e
		}
		return Record{}, fieldFault("ids", e)
	}
	if e := w.dates(&r, a); e != nil {
		if _, ok := e.(*scholarlyIssue); ok {
			return Record{}, e
		}
		return Record{}, fieldFault("dates", e)
	}
	if !publicationOverlap(q, r.Date) {
		return Record{}, library.Conflict
	}
	if e := w.copies(&r, a); e != nil {
		return Record{}, fieldFault("locations", e)
	}
	var e error
	if r.Title, e = bibText(a["display_name"], 4096); e != nil {
		return Record{}, fieldFault("display_name", e)
	}
	if r.Title == "" {
		w.AlternateTitle = true
		if r.Title, e = bibText(a["title"], 4096); e != nil {
			return Record{}, fieldFault("title", e)
		}
	}
	if r.Language, e = bibLanguage(a["language"]); e != nil {
		return Record{}, fieldFault("language", e)
	}
	if w.Kind, e = bibText(a["type"], 96); e != nil {
		return Record{}, fieldFault("type", e)
	}
	authors, e := bibList(a["authorships"], 256)
	if e != nil {
		return Record{}, fieldFault("authorships", e)
	}
	for _, v := range authors {
		name, e := bibText(dict(dict(v)["author"])["display_name"], 320)
		if e != nil || name == "" {
			return Record{}, fieldFault("authorships/author/display_name", library.Invalid)
		}
		w.Authors = append(w.Authors, name)
	}
	content := dict(a["has_content"])
	if a["has_content"] != nil && content == nil {
		return Record{}, fieldFault("has_content", library.Invalid)
	}
	for _, entry := range []struct {
		raw any
		dst *string
	}{{a["is_retracted"], &w.Retracted}, {a["is_pulled"], &w.Pulled}, {a["has_fulltext"], &w.Searchable}, {content["pdf"], &w.PDF}, {content["grobid_xml"], &w.TEI}} {
		value, err := bibBool(entry.raw)
		if err != nil {
			return Record{}, fieldFault("status-or-content", err)
		}
		*entry.dst = value
	}
	if w.Retracted == "true" {
		r.Status = "retraction"
	} else if w.Pulled == "true" {
		r.Status = "expression-of-concern"
	}
	if raw := a["abstract_inverted_index"]; raw != nil {
		if dict(raw) == nil {
			return Record{}, fieldFault("abstract_inverted_index", library.Invalid)
		}
		w.AbstractIndex = len(dict(raw)) > 0
	}
	if r.References, e = checkWorkIDs(a["referenced_works"]); e != nil {
		return Record{}, fieldFault("referenced_works", e)
	}
	if r.Related, e = checkWorkIDs(a["related_works"]); e != nil {
		return Record{}, fieldFault("related_works", e)
	}
	if slices.Contains(r.References, r.ID) || slices.Contains(r.Related, r.ID) {
		return Record{}, library.Conflict
	}
	return r, nil
}
