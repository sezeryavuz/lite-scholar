// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"
	"testing"
)

func TestPMCRequestScope(t *testing.T) {
	for _, q := range []Query{
		{Provider: "pmc_id", Op: "resolve", ID: "10.0000/plot-a"},
		{Provider: "pmc", Op: "jats", ID: "PMC100.2"},
		{Provider: "pmc_cloud", Op: "locate", ID: "PMC100.2"},
		{Provider: "pmc_cloud", Op: "pdf", ID: "PMC100.2"},
	} {
		if _, e := Translate(q); e != nil {
			t.Error("unusable selector", q.Op)
		}
		for i := range 4 {
			bad := q
			switch i {
			case 0:
				bad.Language = "tr"
			case 1:
				bad.Terms = "topic"
			case 2:
				bad.Tag = "alternate"
			case 3:
				bad.From, bad.To = "2026-01-01", "2026-12-10"
			}
			if _, e := Translate(bad); e == nil {
				t.Error("ignored input", q.Op, i)
			}
		}
	}
}

func TestPMCIdentifierSafety(t *testing.T) {
	tm := mustTemplate(Query{Provider: "pmc_id", Op: "resolve", ID: "10.0000/plot-a"})
	for i, edit := range [][2]string{
		{`"current":true`, `"current":true,"mid":{}`},
		{`"current":true`, `"current":true,"mid":""`},
		{`"current":true`, `"current":true,"live":false`},
		{`"current":true`, `"current":true,"is_manuscript":true`},
		{`"current":true`, `"current":true,"doi":{}`},
		{`"pmid":"31001"`, `"pmid":false`},
		{`"pmid":"31001"`, `"pmid":"31001","requested-id":[]`},
		{`"pmid":"31001"`, `"pmid":"31001","live":"false"`},
		{`"pmid":"31001"`, `"pmid":"31001","status":"error"`},
		{`"pmid":"31001"`, `"pmid":"31001","mid":"NIHMS100"`},
	} {
		p, e := Parse(tm, []byte(strings.Replace(versions, edit[0], edit[1], 1)))
		if e == nil && p.Status == "ok" && len(p.Items) == 1 && !p.Items[0].Manuscript {
			t.Error("unsafe edition", i)
		}
	}
}

const unversionedArticle = `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><responseDate>2026-12-10T16:00:00Z</responseDate><request verb="GetRecord" metadataPrefix="pmc" identifier="oai:pubmedcentral.nih.gov:100">https://pmc.ncbi.nlm.nih.gov/api/oai/v1/mh/</request><GetRecord><record><header><identifier>oai:pubmedcentral.nih.gov:100</identifier><datestamp>2026-12-08</datestamp><setSpec>pmc-open</setSpec></header><metadata><article xmlns="" xmlns:xlink="http://www.w3.org/1999/xlink" xml:lang="en" article-type="research-article"><front><article-meta><article-id pub-id-type="pmc">100</article-id><article-id pub-id-type="doi">10.0000/plot-a</article-id><article-version>2</article-version><title-group><article-title>Shade and canopy temperature in plot A</article-title></title-group><permissions><license xlink:href="https://creativecommons.org/publicdomain/zero/1.0/"/></permissions></article-meta></front><body><sec><title>Results</title><p>Shade did <italic>not</italic> lower temperature.</p></sec></body></article></metadata></record></GetRecord></OAI-PMH>`

func nestedJATS() string {
	return strings.Replace(exampleJATS, "</sec></body>", `<sec id="scope"><title>Scope</title>
<p>We did <italic>not</italic> measure yield.</p>
</sec></sec></body>`, 1)
}
func TestPMCJATSSafety(t *testing.T) {
	tm := mustTemplate(Query{Provider: "pmc", Op: "jats", ID: "PMC100.2"})
	for i, edit := range [][2]string{
		{"<header>", `<header status="deleted">`},
		{"<identifier>oai:pubmedcentral.nih.gov:100", "<identifier>oai:pubmedcentral.nih.gov:101"},
		{"2026-12-08", "2026-02-30"},
		{"pmc-open", "another-set"},
		{"<GetRecord>", `<error code="noRecordsMatch"/><GetRecord>`},
		{"metadataPrefix=\"pmc\"", "metadataPrefix=\"oai_dc\""},
		{"<article-version>", `<article-id pub-id-type="manuscript">NIHMS100</article-id><article-version>`},
		{"<article-version>", `<article-version>1</article-version><article-version>`},
		{"<article-title>", `<article-title>Another title</article-title><article-title>`},
		{"<permissions>", `<permissions><license xlink:href="https://example.org/no-grant"/>`},
		{"</permissions>", `<license/></permissions>`},
		{`article-type="research-article"`, `article-type="retraction"`},
		{"<body>", `<body><graphic/>`},
	} {
		p, e := Parse(tm, []byte(strings.Replace(exampleJATS, edit[0], edit[1], 1)))
		if e == nil && p.Status == "ok" && len(p.Text) != 0 {
			t.Error("unchecked document", i)
		}
	}
	if p, e := Parse(tm, []byte(unversionedArticle)); e == nil || len(p.Text) != 0 {
		t.Error("publisher version treated as archive version")
	}
	p, e := Parse(tm, []byte(nestedJATS()))
	if e != nil || len(p.Items) != 1 || p.Status != "ok" {
		t.Fatal("approved document", e, p.Status)
	}
	if got := string(p.Text); got != "Results\nShade reduced noon canopy temperature by 2 C in plot A.\nScope\nWe did not measure yield." {
		t.Error("lost body text or negation", got)
	}
	r := p.Items[0]
	if r.Title != pmcJournalTitle || r.ID != "PMC100" || r.Version != "2" || r.Archive.Author != "A. Example" || r.Archive.PMID != "31001" || r.Date != "2025-12-09" || r.Updated != "2026-12-08" || r.Language != "en" || r.Manuscript {
		t.Error("source identity and authors")
	}
	withNegative := strings.Replace(exampleJATS, "reduced", "did <bold>n<italic>ot</italic></bold> reduce", 1)
	negative, e := Parse(tm, []byte(withNegative))
	if e != nil || !strings.Contains(string(negative.Text), "Shade did not reduce") {
		t.Error("dropped inline negation")
	}
}
func TestPMCCloudSafety(t *testing.T) {
	tm := mustTemplate(Query{Provider: "pmc_cloud", Op: "locate", ID: "PMC100.2"})
	for i, bad := range []string{
		`"is_pmc_openaccess":false`, `"is_retracted":true`, `"is_historical_ocr":true`, `"pmid":-1`, `"doi":"invalid"`,
		`"pdf_url":"https://example.org/article.pdf"`,
		`"pdf_url":"https://pmc-oa-opendata.s3.amazonaws.com/PMC100.1/PMC100.1.pdf"`,
		`"pdf_url":"https://pmc-oa-opendata.s3.amazonaws.com/PMC100.2/PMC100.2.pdf?md5=not-a-digest"`,
		`"pdf_url":null`,
	} {
		p, e := Parse(tm, []byte(`{"pmcid":"PMC100","version":2,"is_manuscript":false,"license_code":"CC0",`+bad+"}"))
		if e == nil && p.Status == "ok" && len(p.Items) == 1 && !p.Items[0].Manuscript && p.Items[0].License == "CC0" {
			t.Error("unverified location", i)
		}
	}
}

// Start each mutation with all of the other required fields present.
func TestPMCObjectFields(t *testing.T) {
	tm := mustTemplate(Query{Provider: "pmc_cloud", Op: "locate", ID: pmcObjectKey})
	for _, edit := range [][2]string{
		{`"is_pmc_openaccess":true`, `"is_pmc_openaccess":false`},
		{`"is_retracted":false`, `"is_retracted":true`},
		{`"is_historical_ocr":false`, `"is_historical_ocr":true`},
		{`"is_manuscript":false`, `"is_manuscript":true`},
		{`"is_manuscript":false`, `"is_manuscript":0`},
		{`"license_code":"CC0"`, `"license_code":"TDM"`},
		{`"pmid":31001`, `"pmid":-1`},
		{`"doi":"10.0000/plot-a"`, `"doi":"invalid"`},
		{`https://pmc-oa-opendata.s3.amazonaws.com`, `https://example.org`},
		{`/PMC100.2/`, `/PMC100.1/`},
		{`/PMC100.2.pdf`, `/PMC100.3.pdf`},
		{`?md5=`, `?wrong=`},
		{pmcInitialTag, pmcInitialTag + "&extra=value"},
		{pmcInitialTag, "not-a-digest"},
		{`"pdf_url":`, `"missing":`},
		{`"is_retracted":`, `"missing":`},
	} {
		source := exampleCloud(false)
		modified := strings.Replace(source, edit[0], edit[1], 1)
		if modified == source {
			t.Fatal("test did not modify record")
		}
		p, e := Parse(tm, []byte(modified))
		if e == nil && p.Status != "partial" {
			t.Error("mismatch accepted", edit[0])
		}
	}
	for _, change := range []bool{false, true} {
		p, e := Parse(tm, []byte(exampleCloud(change)))
		if e != nil || p.Status != "ok" || len(p.Items) != 1 {
			t.Fatal("positive control", e, p.Status)
		}
		r := p.Items[0]
		if r.Archive.PMID != "31001" || r.Title != pmcJournalTitle || r.Archive.Citation != pmcJournalCitation || r.Archive.PDFValidator != map[bool]string{false: pmcInitialTag, true: pmcChangedTag}[change] {
			t.Error("missing file facts")
		}
	}
}
func TestPMCRenderingLimits(t *testing.T) {
	tm := mustTemplate(Query{Provider: "pmc", Op: "jats", ID: pmcObjectKey})
	for _, change := range [][2]string{
		{`<italic>canopy</italic>`, `<foreign>canopy</foreign>`},
		{`<italic>not</italic>`, `<math>not</math>`},
		{`<italic>not</italic>`, `<italic xmlns="https://example.org/">not</italic>`},
		{`<italic>not</italic>`, `<italic hidden="yes">not</italic>`},
		{`<italic>not</italic>`, `<italic><xref>not</xref></italic>`},
		{`<italic>not</italic>`, strings.Repeat("n", 512*1024)},
		{`<italic>not</italic>`, strings.Repeat("<bold/>", 65536)},
		{`<sec id="scope">`, `<sec id="results">`},
		{`<sec id="scope">`, `<sec id="scope">extra`},
		{`xlink:href`, `href`},
		{`<article-version>2`, `<article-version>1`},
		{`PMC100.2</article-id>`, `PMC100</article-id>`},
		{`<header>`, `<header xmlns="https://example.org/">`},
		{`article-type="research-article"`, `article-type="research-article" article-type="correction"`},
		{`<pub-date`, `<pub-date date-type="pub" iso-8601-date="2001-02-03"/><pub-date`},
		{`2025-12-09`, `2026-12-09`},
		{`<body>`, `<?xml version="1.0"?><body>`},
		{`<body>`, `<!DOCTYPE body><body>`},
	} {
		raw := strings.Replace(nestedJATS(), change[0], change[1], 1)
		if raw == nestedJATS() {
			t.Fatal("test did not modify article")
		}
		if p, e := Parse(tm, []byte(raw)); e == nil || len(p.Text) > 0 || len(p.Items) > 0 {
			t.Error("admitted unsupported article", change[0])
		}
	}
}
