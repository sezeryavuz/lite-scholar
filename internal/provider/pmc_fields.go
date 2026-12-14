// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"strconv"
)

func archiveFields(o *library.Observation, t Template, m library.Edition, r Record) {
	x := r.Archive
	f := o.Fields
	f["doi"] = r.DOI
	f["pmcid"] = t.Query.ID
	f["pmid"] = x.PMID
	f["original_sha256"] = m.Original
	f["text_sha256"] = m.Hash
	f["manuscript"] = strconv.FormatBool(r.Manuscript)
	if t.Query.Op == "jats" {
		f["authors"] = x.Author
		f["archive_datestamp"] = x.Stamp
		o.Basis = "publication"
	} else {
		f["citation"] = x.Citation
		f["reported_open"] = strconv.FormatBool(x.Open)
		f["reported_retracted"] = strconv.FormatBool(x.Retracted)
		f["historical_ocr"] = strconv.FormatBool(x.Historical)
	}
}

func archiveAssertion(a *library.Assertion, k string, q Query, r Record) {
	if k == "original_sha256" || k == "text_sha256" {
		a.Path = "local/" + k
		a.Transform = "SHA-256"
		a.Confidence = "verified bytes"
		return
	}
	var field string
	if q.Op == "jats" {
		field = map[string]string{
			"title": "title-group/article-title", "authors": "contrib-group/contrib/name",
			"version": "article-version", "license": "permissions/license/@xlink:href", "doi": "article-id[@pub-id-type='doi']",
			"pmcid": "article-id[@pub-id-type='pmcid']", "pmid": "article-id[@pub-id-type='pmid']", "date": "pub-date/@iso-8601-date",
		}[k]
		if field != "" {
			a.Path = "OAI-PMH/GetRecord/record/metadata/article/front/article-meta/" + field
		}
		switch k {
		case "archive_datestamp":
			a.Path = "OAI-PMH/GetRecord/record/header/datestamp"
		case "language":
			a.Path = "OAI-PMH/GetRecord/record/metadata/article/@xml:lang"
		case "manuscript":
			a.Path = "review/approved-article"
			a.Transform = "authored version and article type"
		}
	} else {
		field = map[string]string{
			"title": "title", "citation": "citation", "version": "version", "license": "license_code", "doi": "doi", "pmid": "pmid",
			"pmcid": "pmcid", "manuscript": "is_manuscript", "reported_open": "is_pmc_openaccess",
			"reported_retracted": "is_retracted", "historical_ocr": "is_historical_ocr",
		}[k]
		if field != "" {
			a.Path = "version.json/" + field
		}
		if k == "pmcid" {
			a.Raw = r.ID
			a.Transform = "PMCID and version in selected object"
		}
		if k == "language" {
			a.Path = "review/approved-pdf"
			a.Transform = "authored example language"
		}
	}
	if k == "doi" {
		a.Normal = library.DOI(r.DOI)
	}
}
