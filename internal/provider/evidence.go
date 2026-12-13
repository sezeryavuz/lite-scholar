// SPDX-License-Identifier: Apache-2.0
package provider

// ReviewNotes describe the purpose of a template. References are public
// reading material, never additional origins for the transport. A row is
// neither a clearance to access a service nor a license for returned data.
type ReviewNotes struct {
	Area          string   `json:"area"`
	Language      string   `json:"language"`
	Grammar       string   `json:"grammar"`
	Allowance     string   `json:"upstream_allowance"`
	Reset         string   `json:"upstream_reset"`
	ReferenceURLs []string `json:"references"`
	Evidence      string   `json:"evidence_state"`
	Cache         string   `json:"cache"`
	Attribution   string   `json:"credit"`
}

func review(p Profile) ReviewNotes {
	n := ReviewNotes{Area: "unclassified", Language: "unknown", Grammar: "no remote operation",
		Allowance: "unknown", Reset: "unknown", ReferenceURLs: []string{p.Evidence},
		Evidence: "public reference only · independent terms, quota and access review pending",
		Cache:    "off", Attribution: "origin, persistent identifier or canonical link, retrieval date and any item-specific credit"}
	source := func(area, language, grammar string, refs ...string) {
		n.Area, n.Language, n.Grammar = area, language, grammar
		n.ReferenceURLs = append(n.ReferenceURLs, refs...)
	}
	switch p.ID {
	case "openalex", "openalex_key", "openalex_content":
		source("works and locations", "multilingual", "Boolean search, publication filters, work or DOI lookup, citation and similarity links",
			"https://help.openalex.org/access/example-costs/", "https://help.openalex.org/api/authentication/",
			"https://help.openalex.org/access/pricing/", "https://help.openalex.org/api/paging/",
			"https://help.openalex.org/api/searching/", "https://help.openalex.org/api/filtering/",
			"https://help.openalex.org/data/works/attributes/", "https://help.openalex.org/data/works/citations/")
		n.Reset = "00:00 UTC · verify response"
		if p.ID == "openalex" {
			n.Allowance = "shared IPv4 or IPv6 /64 · 1000 included units per day, actual balance unknown"
		} else {
			n.Allowance = "key quota cannot exclude paid overflow · blocked"
		}
	case "crossref", "crossref_polite":
		source("DOI records and updates", "multilingual", "bibliographic query, date and index filters, DOI lookup and relations",
			"https://www.crossref.org/documentation/retrieve-metadata/rest-api/",
			"https://www.crossref.org/documentation/retrieve-metadata/rest-api/rest-api-filters/",
			"https://www.crossref.org/documentation/retrieve-metadata/rest-api/tips-for-using-the-crossref-rest-api/",
			"https://www.crossref.org/documentation/retrieve-metadata/retraction-watch/")
		n.Allowance = "rate window · daily total unknown"
	case "pmc_id":
		source("edition resolution", "identifier only", "one DOI, PMID, base or versioned PMCID or NIHMS manuscript identifier")
	case "pmc", "pmc_cloud", "pmc_legacy":
		source("article copies", "biomedical archive, language varies", "one verified version at a time",
			"https://pmc.ncbi.nlm.nih.gov/tools/openftlist/", "https://pmc.ncbi.nlm.nih.gov/tools/oai/",
			"https://pmc.ncbi.nlm.nih.gov/tools/pmcaws/", "https://pmc.ncbi.nlm.nih.gov/tools/cloud/")
		n.Attribution = "article authors, journal, edition, source, license URL and separate media credits"
	case "publisher":
		source("landing pages", "varies", "manual checks for each host and item")
	case "hn_search", "hn_official":
		source("community discussion", "mainly English", "Algolia topic or time window, separate v0 integer IDs and ranked children",
			"https://hn.algolia.com/about", "https://news.ycombinator.com/newsfaq.html", "https://www.ycombinator.com/legal/")
		if p.ID == "hn_official" {
			n.Allowance = "no numeric rate limit stated · no completeness promise"
		} else {
			n.Allowance = "shared IP per hour · remaining unknown"
		}
		n.Attribution = "HN permalink and originating site · no discussion body reuse"
	case "discourse_demo":
		source("fictional community feed", "English and Turkish", "Four fixed RSS routes · filter titles and categories locally. No keyword endpoint, login or private board.", "https://www.rssboard.org/rss-specification", "https://www.rfc-editor.org/rfc/rfc9110")
		n.Attribution = "public instance, topic and post identifiers and link · no participant names or post text"
		n.Allowance = "fictional fixtures only · shared six-hour interval"
	case "nasa", "mit", "trt", "tubitak", "w3c", "discourse":
		source(map[string]string{"tubitak": "journal announcements", "w3c": "standards news", "discourse": "community feed", "nasa": "news releases", "mit": "institutional research news", "trt": "science and technology news"}[p.ID],
			map[string]string{"tubitak": "varies", "w3c": "primarily English", "discourse": "varies", "nasa": "English", "mit": "English", "trt": "Turkish"}[p.ID],
			"local term filtering of newest RSS or Atom entries · no historical enumeration")
		n.ReferenceURLs = append(n.ReferenceURLs, "https://www.rssboard.org/rss-specification", "https://www.rfc-editor.org/rfc/rfc4287", "https://www.rfc-editor.org/rfc/rfc9110")
		if p.ID == "w3c" {
			n.ReferenceURLs = append(n.ReferenceURLs, "https://www.w3.org/policies/process/")
		}
		if p.ID == "nasa" {
			n.ReferenceURLs = append(n.ReferenceURLs, "https://www.nasa.gov/nasa-brand-center/images-and-media/")
		}
		if p.ID == "tubitak" {
			n.ReferenceURLs = append(n.ReferenceURLs, "https://journals.tubitak.gov.tr/announcements.html")
		}
		n.Attribution = "publisher, dated link and required author credit · exclude imagery and article text"
	case "arxiv":
		source("preprints", "mainly English", "Atom fields, phrases and Boolean operators or a modern or legacy ID with optional version",
			"https://info.arxiv.org/help/api/user-manual.html", "https://info.arxiv.org/help/arxiv_identifier.html", "https://info.arxiv.org/help/license/index.html")
	case "pubmed":
		source("biomedicine", "multilingual with English indexing", "Tagged fields and ESearch translation, ordered ESummary batches of at most 50 PMIDs",
			"https://pubmed.ncbi.nlm.nih.gov/help/", "https://www.ncbi.nlm.nih.gov/sites/books/NBK25499/",
			"https://www.ncbi.nlm.nih.gov/sites/books/NBK25497/", "https://www.nlm.nih.gov/databases/download/terms_and_conditions.html")
	case "trdizin":
		source("Turkish journals", "Turkish and English", "publication query by language, year or type with relevance order, page and limit, or one DOI",
			"https://trdizin.gov.tr/kullanim-sartlari.html")
	case "datacite":
		source("research data", "multilingual", "Findable DOI, resource type, publication year or update range, numbered pages or cursor",
			"https://support.datacite.org/docs/queries",
			"https://support.datacite.org/docs/api", "https://support.datacite.org/docs/api-queries",
			"https://support.datacite.org/docs/connecting-to-works", "https://support.datacite.org/docs/pagination",
			"https://support.datacite.org/docs/harvesting-datacite-doi-metadata")
	case "zenodo":
		source("archive metadata", "multilingual", "all published versions by day or update range, or a single numeric record ID",
			"https://help.zenodo.org/guides/search/",
			"https://about.zenodo.org/policies/", "https://about.zenodo.org/terms/")
	case "europepmc":
		source("biomedicine", "multilingual with English indexing", "TITLE and ABSTRACT fields, lite results by publication or index date, opaque cursor",
			"https://europepmc.org/Copyright", "https://dev.europepmc.org/RestfulWebService", "https://dev.europepmc.org/Copyright", "https://dev.europepmc.org/docs/Europe_PMC_RESTful_Release_Notes.pdf")
	case "unpaywall":
		source("candidate locations", "identifier only", "DOI lookup", "https://unpaywall.org/products/api", "https://unpaywall.org/data-format")
	case "opencitations":
		source("citation links", "identifier only", "incoming or outgoing links for one DOI", "https://opencitations.net/why-opencitations/")
	case "notice_csv":
		source("local notice register", "as supplied", "one explicit local edition per CSV row")
		n.Evidence = "local preview and confirmation only · check the supplied notice rights separately"
		n.Allowance = "local only"
		n.Reset = "none"
		n.Attribution = "named reporter, date and record link"
	case "github", "github_code", "github_discussions":
		source("software and project discussion", "varies, English bias", "public topics, scoped issues, update windows, releases and individual tag references · 2026-03-10",
			"https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api",
			"https://docs.github.com/en/site-policy/github-terms/github-terms-of-service",
			"https://docs.github.com/en/rest/about-the-rest-api/api-versions", "https://docs.github.com/en/rest/issues/issues",
			"https://docs.github.com/en/rest/releases/releases", "https://docs.github.com/en/rest/git/refs", "https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api",
			"https://docs.github.com/en/graphql/guides/using-the-graphql-api-for-discussions")
	case "stack":
		source("technical discussion", "selected site, English bias", "Stack Overflow advanced query, title or one question’s answers by activity",
			"https://api.stackexchange.com/docs/advanced-search", "https://api.stackexchange.com/docs/answers-on-questions", "https://api.stackexchange.com/docs/dates", "https://api.stackexchange.com/docs/paging", "https://stackoverflow.com/legal/api-terms-of-use", "https://stackoverflow.com/help/licensing")
		n.Attribution = "Stack Exchange Network, site and post link · original author and revision-specific license for any approved text"
	case "openml":
		source("ML datasets", "varies", "exact name or tag, optional version and active status, or public ID recheck", "https://github.com/openml/OpenML/blob/develop/openapi/swagger.json", "https://docs.openml.org/intro/", "https://docs.openml.org/reference/datasets/")
		n.Attribution = "OpenML, dataset creator, version and license"
	case "doaj":
		source("article metadata", "multilingual", "OAI-PMH Dublin Core · catalogue date and resumption token, then local title match", "https://www.openarchives.org/OAI/openarchivesprotocol.html", "https://doaj.org/terms/", "https://blog.doaj.org/2026/03/03/doajs-new-premium-metadata-services/")
	case "openaire":
		source("research products", "multilingual", "Graph v4 · type, publication years or exact DOI · numbered pages or bounded cursor", "https://graph.openaire.eu/docs/apis/graph-api-v4/quickstart/", "https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/sorting-and-paging/", "https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/select/", "https://graph.openaire.eu/docs/data-model/entities/research-product/")
		n.Attribution = "OpenAIRE Graph, source repository and applicable CC BY credit"
	case "oai_demo":
		source("fictional institutional repository", "English and Turkish", "Named collection · check Identify and ListSets before GetRecord or inclusive ListRecords. Filter titles and subjects locally.", "https://www.openarchives.org/OAI/2.0/oai_dc.xsd")
		n.Allowance = "fictional fixtures only · four starts across one repository"
		n.Attribution = "institution, selected set, OAI identifier, persistent link and datestamp · no article or abstract reuse"
	case "oai":
		source("repository records", "institution specific", "no institution or set authorized")
	case "ntrs":
		source("technical reports", "mainly English", "catalog only pending public distribution review", "https://ntrs.nasa.gov/")
	case "neurips", "research_blog":
		source("announcements", "mainly English", "Owner-entered permalink only. No requests, media, remote text or feed access.")
		if p.ID == "neurips" {
			n.ReferenceURLs = append(n.ReferenceURLs, "https://neurips.cc/")
		}
		n.Allowance = "manual local annotation only"
		n.Attribution = "Blog name and permitted pointer with local observation time. Check reported papers separately."
	case "gdelt":
		source("news aggregation", "multilingual", "no approved search",
			"https://blog.gdeltproject.org/doc-geo-2-0-api-updates-full-year-searching-and-more/",
			"https://blog.gdeltproject.org/ukraine-api-rate-limiting-web-ngrams-3-0/", "https://www.gdeltproject.org/data.html")
	case "semantic_scholar", "core":
		source("scholarly aggregation", "multilingual", "no approved operation")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, reference := range n.ReferenceURLs {
		if !seen[reference] {
			seen[reference] = true
			out = append(out, reference)
		}
	}
	n.ReferenceURLs = out
	return n
}
