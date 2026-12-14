// SPDX-License-Identifier: CC0-1.0
// These records and parties are fictional. No publisher or archive
// supplied the text and the example identifiers are not live targets.
package provider

import "strings"

func journalWork() string {
	const primary = `{"id":"doi:10.0000/plot-a","doi":"https://doi.org/10.0000/plot-a","source":{"display_name":"Field Notes"},"version":"publishedVersion","is_accepted":true,"is_published":true,"is_oa":false,"landing_page_url":"https://example.org/article/a"}`
	const copy = `{"id":"doi:10.0000/preprint-a","doi":"https://doi.org/10.0000/preprint-a","source":{"display_name":"Orchard archive"},"version":"submittedVersion","is_accepted":false,"is_published":false,"is_oa":true,"license":"cc-by","landing_page_url":"https://example.org/preprints/shade","pdf_url":"https://example.org/preprints/shade.pdf"}`
	return `{"id":"https://openalex.org/W100","display_name":"Noon canopy temperature and shade","type":"article","publication_date":"2025-12-09","publication_year":2025,"publication_date_precision":"day","language":"en","doi":"10.0000/plot-a","ids":{"openalex":"https://openalex.org/W100","doi":"https://doi.org/10.0000/plot-a","pmid":"https://pubmed.ncbi.nlm.nih.gov/31001/","pmcid":"https://pmc.ncbi.nlm.nih.gov/articles/PMC100/"},"authorships":[{"author":{"display_name":"A. Example"}},{"author":{"display_name":"Canopy Methods Group"}}],"related_works":["W101"],"referenced_works":["W102"],"is_retracted":false,"has_fulltext":true,"has_content":{"pdf":true,"grobid_xml":false},"locations_count":2,"primary_location":` + primary + `,"best_oa_location":` + copy + `,"locations":[` + primary + "," + copy + "]}"
}

func journalDeposit(refresh bool) string {
	const base = `{"DOI":"10.0000/plot-a","title":["Shade and canopy temperature in plot A"],"type":"journal-article","container-title":["Field Notes"],"publisher":"Orchard Press","author":[{"given":"A.","family":"Example"},{"name":"Canopy Methods Group"}],"published":{"date-parts":[[2025,12,9]]},"published-online":{"date-parts":[[2025,12,9]]},"published-print":{"date-parts":[[2026,2]]},"created":{"date-time":"2025-12-12T10:00:00Z"},"language":"en","URL":"https://example.org/article/a","reference-count":2,"reference":[{"DOI":"10.0000/instrument"}],"funder":[{"name":"Synthetic Field Fund"}],"license":[{"URL":"https://example.org/rights","content-version":"vor","start":{"date-parts":[[2026,2]]}}],"link":[{"URL":"https://example.org/source/a","content-type":"application/pdf","content-version":"vor","intended-application":"text-mining"}]}`
	if !refresh {
		return base
	}
	return strings.TrimSuffix(base, "}") + `,"updated-by":[{"type":"correction","DOI":"10.0000/notice","updated":{"date-parts":[[2026,12,10]]},"source":"publisher"}]}`
}

const journalCorrection = `{"status":"ok","message-type":"work","message":{"DOI":"10.0000/notice","title":["Correction to the plot A sensor description"],"type":"journal-article","published":{"date-parts":[[2026,12,10]]},"language":"en","URL":"https://example.org/article/correction","update-to":[{"type":"correction","DOI":"10.0000/plot-a","updated":{"date-parts":[[2026,12,10]]},"source":"publisher"}]}}`
