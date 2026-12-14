// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func keepWork(m *library.Edition, r Record) {
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Limits = "Synthetic bibliographic facts only. No permission to fetch or quote a linked paper."
	m.Basis = "publication"
	if r.Work != nil {
		m.Rights.Attribution = "OpenAlex · synthetic metadata"
		m.Version = "work record"
	} else {
		m.Rights.Attribution = "Crossref · synthetic metadata"
		m.Version = "DOI deposit"
	}
}

func workFields(o *library.Observation, q Query, r Record) {
	f := o.Fields
	o.Basis = "publication"
	f["doi"] = r.DOI
	f["requested_doi"] = library.DOI(q.ID)
	f["abstract"] = ""
	f["updated"] = r.Updated
	if d := r.Crossref; d != nil {
		o.Rights = q.Provider + "/synthetic-bibliographic-facts"
		f["publication_type"] = d.Kind
		f["other_titles"] = bibJoin(r.OtherTitles)
		f["authors"] = bibJoin(d.Authors)
		f["journal"] = d.Journal
		f["publisher"] = d.Publisher
		f["funders"] = bibJoin(d.Funders)
		f["published_online"] = d.Online
		f["published_print"] = d.Print
		f["issued"] = d.Issued
		f["posted"] = d.Posted
		f["registered"] = d.Created
		f["deposited"] = d.Deposited
		f["references_omitted"] = strconv.Itoa(d.MissingReferences)
		f["targets_omitted"] = strconv.Itoa(d.OmittedLinks)
		if len(d.Notices) > 0 {
			f["notices"] = string(library.JSON(d.Notices))
		}
		if len(d.Licenses) > 0 {
			f["licenses"] = string(library.JSON(d.Licenses))
		}
		if len(d.Links) > 0 {
			f["content_links"] = string(library.JSON(d.Links))
		}
	}
	if w := r.Work; w != nil {
		o.Rights = q.Provider + "/synthetic-work-metadata"
		o.Precision = w.Precision
		f["work_id"] = r.ID
		f["authors"] = bibJoin(w.Authors)
		f["publication_type"] = w.Kind
		f["publication_precision"] = w.Precision
		f["publication_year"] = w.Year
		f["pmid"], f["pmcid"] = w.PMID, w.PMCID
		f["searchable"], f["cached_pdf"], f["cached_tei"] = w.Searchable, w.PDF, w.TEI
		f["retraction_flag"], f["pulled_flag"] = w.Retracted, w.Pulled
		if w.AbstractIndex {
			f["abstract_index"] = "present"
		}
		f["location_count"] = strconv.Itoa(w.LocationCount)
		if w.Primary != nil {
			f["primary_location"] = string(library.JSON(w.Primary))
		}
		if w.Best != nil {
			f["best_oa_location"] = string(library.JSON(w.Best))
		}
		if len(w.Locations) > 0 {
			f["locations"] = string(library.JSON(w.Locations))
		}
		if f["requested_doi"] != "" && f["requested_doi"] != library.DOI(r.DOI) && w.hasDOI(f["requested_doi"]) {
			f["doi_match"] = "secondary location"
		}
	}
}

// Assertions use the original response paths, including the distinction
// between a singleton and an entry in a ranked results array.
func workAssertion(a *library.Assertion, key string, q Query, r Record, i int) {
	if key == "requested_doi" {
		a.Path = "request/id"
		a.Raw = q.ID
		return
	}
	if key == "abstract" {
		a.Path = "retention/abstract"
		a.Omission = "outside permitted bibliographic fields"
		return
	}
	if d := r.Crossref; d != nil {
		prefix := "/message/"
		if q.Op == "search" {
			prefix += "items/" + strconv.Itoa(i) + "/"
		}
		field := map[string]string{
			"doi": "DOI", "title": "title/0", "other_titles": "title", "language": "language", "link": "URL", "publication_type": "type",
			"references": "reference/DOI", "references_omitted": "reference-count", "journal": "container-title/0", "publisher": "publisher", "authors": "author", "funders": "funder/name",
			"updated": "indexed/date-time", "registered": "created/date-time", "deposited": "deposited/date-time",
			"published_print": "published-print/date-parts", "published_online": "published-online/date-parts", "issued": "issued/date-parts", "posted": "posted/date-parts",
			"licenses": "license", "content_links": "link", "notices": "updated-by | update-to", "related": "updated-by | update-to", "targets_omitted": "link | license",
		}[key]
		if key == "date" && d.DatePath != "" {
			field = d.DatePath + "/date-parts"
		}
		if key == "link" && r.Link == "https://doi.org/"+r.ID {
			field = "DOI"
			a.Raw = r.DOI
			a.Transform += " · DOI resolver form"
		}
		if field != "" {
			a.Path = prefix + field
		}
		if key == "doi" {
			a.Normal = library.DOI(r.DOI)
		}
		if key == "notices" || key == "related" {
			var paths []string
			for _, dir := range []string{"updated-by", "update-to"} {
				for _, n := range d.Notices {
					if n.Direction == dir {
						paths = append(paths, prefix+dir)
						break
					}
				}
			}
			if len(paths) > 0 {
				a.Path = strings.Join(paths, " · ")
			}
			a.Transform += " · preserve relation direction"
		}
	}
	if w := r.Work; w != nil {
		prefix := "/"
		if q.Op == "search" || q.Op == "incoming" {
			prefix += "results/" + strconv.Itoa(i) + "/"
		}
		field := map[string]string{
			"doi": "doi", "work_id": "id", "title": "display_name", "language": "language", "link": "primary_location/landing_page_url", "version": "primary_location/version",
			"references": "referenced_works", "related": "related_works", "authors": "authorships/author/display_name", "publication_type": "type", "date": "publication_date",
			"updated": "updated_date", "publication_precision": "publication_date_precision", "publication_year": "publication_year", "pmid": "ids/pmid", "pmcid": "ids/pmcid",
			"searchable": "has_fulltext", "cached_pdf": "has_content/pdf", "cached_tei": "has_content/grobid_xml", "abstract_index": "abstract_inverted_index",
			"location_count": "locations_count", "locations": "locations", "primary_location": "primary_location", "best_oa_location": "best_oa_location",
			"doi_match": "locations/doi", "retraction_flag": "is_retracted", "pulled_flag": "is_pulled",
		}[key]
		switch key {
		case "work_id":
			a.Raw = w.RawID
		case "title":
			if w.AlternateTitle {
				field = "title"
			}
		case "pmid":
			a.Raw = w.RawPMID
		case "pmcid":
			a.Raw = w.RawPMCID
		case "link":
			if r.Link == "https://openalex.org/"+r.ID {
				field = "id"
				a.Raw = w.RawID
			}
		case "date":
			if w.RawDate != "" {
				a.Raw = w.RawDate
			} else {
				field = "publication_year"
			}
		case "doi":
			if w.AlternateDOI {
				field = "ids/doi"
			}
			a.Normal = library.DOI(r.DOI)
		case "status":
			if w.Retracted == "true" {
				field = "is_retracted"
				a.Raw = "true"
			} else if w.Pulled == "true" {
				field = "is_pulled"
				a.Raw = "true"
			}
		}
		if field != "" {
			a.Path = prefix + field
		}
	}
}
