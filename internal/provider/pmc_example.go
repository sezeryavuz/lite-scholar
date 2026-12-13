// SPDX-License-Identifier: CC0-1.0
// Fictional versions. The MD5 values below model copy metadata only.
// File acceptance uses the independently pinned SHA-256 digests.
package provider

const (
	pmcJournalTitle    = "Shade and canopy temperature in plot A"
	pmcJournalCitation = "A. Example. Field Notes. 2025."
	pmcObjectKey       = "PMC100.2"
	pmcInitialTag      = "63f042ec50f1c5ede02ee75b760ea9e3"
	pmcChangedTag      = "7ffdc795be369e7af00189a3f8233232"
	pmcInitialHash     = "c971e6740109ae7a88923d332c6b77d50d4d8904a243c3e0f9fdb5d3a6a6d5e3"
	pmcChangedHash     = "e5d28f04dc523d9d5535ce512402a38d3f18d8bcbcef71c174fc97cbd40a841c"
)

func exampleCloud(changed bool) string {
	v := pmcInitialTag
	if changed {
		v = pmcChangedTag
	}
	return `{"pmcid":"PMC100","version":2,"pmid":31001,"doi":"10.0000/plot-a","title":"` + pmcJournalTitle + `","citation":"` + pmcJournalCitation + `","is_manuscript":false,"is_historical_ocr":false,"is_retracted":false,"is_pmc_openaccess":true,"license_code":"CC0","pdf_url":"https://pmc-oa-opendata.s3.amazonaws.com/PMC100.2/PMC100.2.pdf?md5=` + v + `"}`
}

// A synthetic, deliberately narrow OAI profile. The versioned archival
// identifier is distinct from a publisher's free-form version statement.
const exampleJATS = `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/">
<responseDate>2026-12-10T16:00:00Z</responseDate>
<request verb="GetRecord" metadataPrefix="pmc" identifier="oai:pubmedcentral.nih.gov:100">https://pmc.ncbi.nlm.nih.gov/api/oai/v1/mh/</request>
<GetRecord><record><header>
<identifier>oai:pubmedcentral.nih.gov:100</identifier>
<datestamp>2026-12-08</datestamp><setSpec>pmc-open</setSpec></header>
<metadata><article xmlns="" xmlns:xlink="http://www.w3.org/1999/xlink" xml:lang="en" article-type="research-article">
<front><article-meta>
<article-id pub-id-type="pmcid">PMC100.2</article-id>
<article-id pub-id-type="pmid">31001</article-id>
<article-id pub-id-type="doi">10.0000/plot-a</article-id>
<article-version>2</article-version>
<title-group><article-title>Shade and <italic>canopy</italic> temperature in plot A</article-title></title-group>
<contrib-group><contrib contrib-type="author"><name><surname>Example</surname><given-names>A.</given-names></name></contrib></contrib-group>
<pub-date date-type="pub" iso-8601-date="2025-12-09"/>
<permissions><license xlink:href="https://creativecommons.org/publicdomain/zero/1.0/"/></permissions>
</article-meta></front>
<body><sec id="results"><title>Results</title>
<p>Shade reduced noon canopy temperature by <bold>2 C</bold> in plot A.</p>
</sec></body></article></metadata></record></GetRecord></OAI-PMH>`

const pmcJATSHash = "05743c2a802d58b87a02c45e6af8e4c8c7685f0f504754b0d01b4280f2b101a7"
