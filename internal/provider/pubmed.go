// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A PMID list has no title, abstract, or publication verdict. Keep it as
// private search provenance until the approved summary batch succeeds.
type Citation struct {
	PMCID, Publication, Electronic, Entry, ManuscriptRevision string
	Volume, Issue, Pages, Source, DOIPath                     string
	Types, Authors, Languages                                 []string
}

func pubmedIDs(value string) ([]string, bool) {
	ids := strings.Split(value, ",")
	if len(ids) > 50 {
		return nil, false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !number.MatchString(id) || seen[id] {
			return nil, false
		}
		seen[id] = true
	}
	return ids, true
}

func pubmedRequest(t *Template) error {
	q := t.Query
	put := t.Parameters.Set
	if q.Tag != "" || q.Op == "resolve" && q.Terms != "" || q.Op == "search" && q.ID != "" {
		return library.Invalid
	}
	if q.Op == "resolve" {
		if _, ok := pubmedIDs(q.ID); !ok || q.From != "" {
			return library.Invalid
		}
		t.Path += "esummary.fcgi"
		put("id", q.ID)
	} else {
		t.Path += "esearch.fcgi"
		term := q.Terms
		if q.From != "" {
			clock := map[string]string{"": "dp", "publication": "dp", "entry": "edat", "modification": "lr"}[q.Clock]
			if clock == "" {
				return library.Invalid
			}
			term = "(" + term + ") AND " + strings.ReplaceAll(q.From, "-", "/") + ":" + strings.ReplaceAll(q.To, "-", "/") + "[" + clock + "]"
			t.Loss = "check provider translation and date precision"
		}
		put("term", term)
		put("retstart", strconv.Itoa(q.Page*pageSize(q)))
		put("retmax", strconv.Itoa(pageSize(q)))
	}
	put("db", "pubmed")
	put("tool", "LiteScholar")
	put("retmode", "json")
	return nil
}

const pubmedDepth = "PubMed retrieval ceiling · review disjoint date ranges"

// SplitPubMed proposes disjoint inclusive date ranges for a new review.
// The operation cannot supply a missing bound or choose a clock. There
// is no automatic fan-out at a provider ceiling or a local stop.
func SplitPubMed(t Template, p Page) ([]Template, error) {
	q := t.Query
	if q.Op != "search" || q.Provider != "pubmed" || q.Page != 0 || q.Clock == "" || p.Status != "partial" || p.Warning != pubmedDepth || p.Total == nil || *p.Total <= 10000 {
		return nil, library.Invalid
	}
	valid, err := Translate(q)
	if err != nil || library.Digest(valid) != library.Digest(t) {
		return nil, library.Invalid
	}
	a, _ := time.Parse(time.DateOnly, q.From)
	b, _ := time.Parse(time.DateOnly, q.To)
	days := (b.Unix() - a.Unix()) / 86400
	if days < 1 {
		return nil, library.Invalid
	}
	mid := a.AddDate(0, 0, int(days/2))
	first, last := q, q
	first.To = mid.Format(time.DateOnly)
	last.From = mid.AddDate(0, 0, 1).Format(time.DateOnly)
	var proposed []Template
	for _, span := range []Query{first, last} {
		item, e := Translate(span)
		if e != nil {
			return nil, e
		}
		proposed = append(proposed, item)
	}
	return proposed, nil
}

func pubmedSearch(q Query, root obj) (Page, error) {
	s := dict(root["esearchresult"])
	var p Page
	if root["error"] != nil || root["ERROR"] != nil || s["errorlist"] != nil || s["ERROR"] != nil || s["error"] != nil ||
		numbered(&p, q, s["count"]) != nil || !expectedCount(s, "retstart", q.Page*pageSize(q)) {
		return Page{}, library.Invalid
	}
	rows := arr(s["idlist"])
	if rows == nil || len(rows) > pageSize(q) {
		return Page{}, library.Invalid
	}
	if raw, ok := s["retmax"]; ok {
		n, ok := countValue(raw)
		if !ok || n < len(rows) || n > pageSize(q) {
			return Page{}, library.Invalid
		}
	}
	for _, v := range rows {
		id, ok := v.(string)
		if !ok || !number.MatchString(id) {
			return Page{}, library.Invalid
		}
		p.Items = append(p.Items, Record{ID: id, Type: "identifier"})
	}
	trans, present := s["querytranslation"].(string)
	if s["querytranslation"] != nil && !present {
		return Page{}, library.Invalid
	}
	if len(trans) > 8192 || strings.IndexFunc(trans, unicode.IsControl) >= 0 {
		return Page{}, library.Invalid
	}
	p.Translation = trans
	switch {
	case s["warninglist"] != nil:
		p.Status, p.Warning = "partial", "provider warning · review translation"
	case s["retstart"] == nil || len(rows) > 0 && strings.TrimSpace(trans) == "":
		p.Status, p.Warning = "partial", "missing returned offset or query translation"
	case *p.Total > 10000:
		p.Status, p.Warning = "partial", pubmedDepth
	}
	return p, nil
}

// PubMedSummary constructs a proposed batch only from a complete returned
// page. The caller must still compare it to the authorized operation.
func PubMedSummary(t Template, p Page) (Template, error) {
	q := t.Query
	if q.Provider != "pubmed" || q.Op != "search" || p.Status != "ok" || p.Translation == "" || len(p.Items) == 0 || len(p.Items) > pageSize(q) {
		return Template{}, library.Invalid
	}
	ids := make([]string, 0, len(p.Items))
	for _, r := range p.Items {
		if !number.MatchString(r.ID) || r.Type != "identifier" {
			return Template{}, library.Invalid
		}
		ids = append(ids, r.ID)
	}
	return Translate(Query{Provider: q.Provider, Op: "resolve", ID: strings.Join(ids, ","), Language: q.Language})
}

func pubmedSummaries(q Query, root obj) (Page, error) {
	ids, ok := pubmedIDs(q.ID)
	m := dict(root["result"])
	order := arr(m["uids"])
	if !ok || root["error"] != nil || root["ERROR"] != nil || len(order) != len(ids) || len(m) != len(ids)+1 {
		return Page{}, library.Invalid
	}
	// ESummary order is not a relevance judgment. Bind by uid, then
	// reconstruct the exact search order, even if the response was shuffled.
	seen := map[string]bool{}
	for _, uid := range order {
		id, ok := uid.(string)
		if !ok || seen[id] || !slices.Contains(ids, id) {
			return Page{}, library.Conflict
		}
		seen[id] = true
	}
	var p Page
	for _, id := range ids {
		r, err := pubmedCitation(id, dict(m[id]))
		if err != nil {
			return Page{}, err
		}
		p.Items = append(p.Items, r)
	}
	return p, nil
}

// Preserve the provider's date string separately. A season or range is
// never narrowed to a guessed calendar day or to a sorting sentinel.
func citationDate(raw string) string {
	tokens := strings.Fields(raw)
	if len(tokens) == 0 {
		return ""
	}
	for _, format := range [][2]string{
		{"2006 Jan 2", time.DateOnly}, {"2006 Jan", "2006-01"}, {"2006", "2006"},
		{"2006/01/02", time.DateOnly}, {"2006/01/02 15:04", time.DateOnly},
		{"2006/01/02 15:04:05", time.DateOnly},
	} {
		if t, e := time.Parse(format[0], raw); e == nil {
			return t.Format(format[1])
		}
	}
	if len(tokens) == 2 && slices.Contains([]string{"Winter", "Spring", "Summer", "Autumn", "Fall"}, tokens[1]) && len(tokens[0]) == 4 && library.Date(tokens[0]) {
		return tokens[0]
	}
	if len(raw) >= 4 && library.Date(raw) {
		return raw
	}
	return ""
}

func pubmedCitation(id string, m obj) (Record, error) {
	var r Record
	if m["uid"] != id || m["error"] != nil || m["ERROR"] != nil {
		return r, library.Conflict
	}
	// Decode only citation facts. Descriptions and abstracts are never
	// copied to a Record, observation, edition, or export.
	var x struct {
		Title, PubDate, EPubDate, Source, FullJournalName string
		Volume, Issue, Pages, ELocationID                 string
		PubType, Lang                                     []string
		Authors                                           []struct{ Name, AuthType string }
		ArticleIDs                                        []struct{ IDType, Value string }
		History                                           []struct{ PubStatus, Date string }
	}
	if json.Unmarshal(library.JSON(m), &x) != nil || strings.TrimSpace(x.Title) == "" || len(x.Title) > 4096 ||
		len(x.Authors) > 512 || len(x.ArticleIDs) > 64 || len(x.PubType) > 64 || len(x.History) > 128 || len(x.Lang) > 32 {
		return r, library.Invalid
	}
	r = Record{ID: id, Title: x.Title, Type: "article", Journal: x.FullJournalName, Date: citationDate(x.PubDate), Link: "https://pubmed.ncbi.nlm.nih.gov/" + id + "/"}
	info := &Citation{Publication: x.PubDate, Electronic: x.EPubDate, Volume: x.Volume, Issue: x.Issue, Pages: x.Pages, Source: x.Source, Types: x.PubType, Languages: x.Lang}
	r.Citation = info
	if len(x.Lang) > 0 {
		r.Language = map[string]string{"eng": "en", "tur": "tr"}[x.Lang[0]]
	}
	for _, author := range x.Authors {
		if author.AuthType != "" && !slices.Contains([]string{"Author", "CollectiveName"}, author.AuthType) {
			continue
		}
		if strings.TrimSpace(author.Name) == "" || len(author.Name) > 256 {
			return Record{}, library.Invalid
		}
		info.Authors = append(info.Authors, author.Name)
	}
	var rawDOI string
	if strings.HasPrefix(strings.ToLower(x.ELocationID), "doi:") {
		rawDOI = strings.TrimSpace(x.ELocationID[4:])
		info.DOIPath = "elocationid"
		if library.DOI(rawDOI) == "" {
			return Record{}, library.Invalid
		}
	}
	for _, identifier := range x.ArticleIDs {
		value := identifier.Value
		switch identifier.IDType {
		case "pubmed":
			if value != id {
				return Record{}, library.Conflict
			}
		case "doi":
			if library.DOI(value) == "" || rawDOI != "" && library.DOI(value) != library.DOI(rawDOI) {
				return Record{}, library.Conflict
			}
			rawDOI = value
			info.DOIPath = "articleids/doi"
		case "pmc":
			if !pmcBase.MatchString(value) && !pmcID.MatchString(value) || info.PMCID != "" && info.PMCID != value {
				return Record{}, library.Conflict
			}
			info.PMCID = value
		}
	}
	r.DOI = rawDOI
	for _, h := range x.History {
		var date *string
		switch h.PubStatus {
		case "pubmed":
			date = &info.Entry
		case "revised":
			date = &info.ManuscriptRevision
		default:
			continue
		}
		if citationDate(h.Date) == "" || *date != "" && *date != h.Date {
			return Record{}, library.Conflict
		}
		*date = h.Date
	}
	for _, kind := range x.PubType {
		switch kind {
		case "Retracted Publication":
			r.Status = "retraction"
		case "Retraction of Publication", "Published Erratum", "Expression of Concern":
			r.Type = "notice"
		}
	}
	if len(library.JSON(info)) > 64<<10 || len(r.Journal) > 2048 {
		return Record{}, library.Invalid
	}
	return r, nil
}

// A scheduled or fresh result is still an authored sample. Use reserved
// links even for numeric IDs that look like real citations.
func keepCitation(m *library.Edition, r Record) {
	data := r.Citation
	m.Work = "pmid:" + r.ID
	m.Basis = "publication"
	m.Link = "https://example.org/biomed/" + r.ID
	// The retraction belongs to a notice event. Its type is still present
	// in the original observation, including a subsequent omission.
	types := slices.DeleteFunc(slices.Clone(data.Types), func(s string) bool { return s == "Retracted Publication" })
	parts := []string{"PMID " + r.ID}
	for _, part := range []string{data.PMCID, r.Journal, data.Publication, strings.Join(types, ", ")} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	m.Note = strings.Join(parts, " · ")
	csl := obj{"id": "PMID:" + r.ID, "type": "article-journal", "title": r.Title, "URL": m.Link}
	for k, v := range map[string]string{"DOI": r.DOI, "container-title": r.Journal, "volume": data.Volume, "issue": data.Issue, "page": data.Pages, "language": r.Language} {
		if v != "" {
			csl[k] = v
		}
	}
	if data.Publication != "" {
		csl["issued"] = obj{"raw": data.Publication}
	}
	if len(data.Authors) > 0 {
		authors := []obj{}
		for _, name := range data.Authors {
			authors = append(authors, obj{"literal": name})
		}
		csl["author"] = authors
	}
	m.CSL = library.JSON(csl)
}

func citationAssertions(o *library.Observation, r Record) {
	m := r.Citation
	o.Basis = "publication"
	for k, v := range map[string]string{
		"pmid": r.ID, "pmcid": m.PMCID, "doi": r.DOI, "journal": r.Journal, "source": m.Source, "publication": m.Publication,
		"electronic_publication": m.Electronic, "entry": m.Entry, "manuscript_revision": m.ManuscriptRevision,
		"last_revision": "", "types": strings.Join(m.Types, " · "), "authors": strings.Join(m.Authors, " · "),
		"languages": strings.Join(m.Languages, ", "), "volume": m.Volume, "issue": m.Issue, "pages": m.Pages,
	} {
		o.Fields[k] = v
	}
}

func citationPath(r Record, k string) string {
	key := map[string]string{
		"pmid": "uid", "title": "title", "language": "lang/0", "languages": "lang", "link": "uid", "pmcid": "articleids/pmc",
		"doi": "articleids/doi", "journal": "fulljournalname", "source": "source", "date": "pubdate", "publication": "pubdate",
		"electronic_publication": "epubdate", "entry": "history/pubmed/date", "manuscript_revision": "history/revised/date",
		"types": "pubtype", "status": "pubtype", "authors": "authors/name", "volume": "volume", "issue": "issue", "pages": "pages",
	}[k]
	if k == "doi" && r.Citation != nil && r.Citation.DOIPath != "" {
		key = r.Citation.DOIPath
	}
	if key == "" {
		return "record/" + k
	}
	return "/result/" + r.ID + "/" + key
}

// The authored study discloses both operations before consent. The later
// operation is conditional on the returned IDs. Nothing discovered on the
// wire may silently widen or replace that approved set.
func biomedicalPlan(bilingual bool) []Template {
	var out []Template
	for _, language := range []string{"en", "tr"} {
		if language == "tr" && !bilingual {
			continue
		}
		terms, ids := `shade[tiab] AND (heat[tiab] OR "heat stress"[MeSH Terms])`, "32001,32002"
		if language == "tr" {
			terms, ids = "gölge[tiab] AND sıcaklık[tiab]", "32003"
		}
		out = append(out, mustTemplate(Query{Provider: "pubmed", Op: "search", Language: language, Terms: terms}),
			mustTemplate(Query{Provider: "pubmed", Op: "resolve", Language: language, ID: ids}))
	}
	return out
}

type summaryPlan struct {
	summary Template
	search  string
	offset  int
	empty   bool
}

// An interrupted summary can be retried using the original successful
// selection. A changed, missing or partial list has no such authority.
func (x *simulationState) selectPMIDs(t Template, c library.Coverage) {
	if x.pubmed == nil {
		x.pubmed = map[string]summaryPlan{}
	}
	lang := t.Query.Language
	delete(x.pubmed, lang)
	if c.Status == "empty" && c.Total != nil && *c.Total == 0 && len(c.Selection) == 0 {
		x.pubmed[lang] = summaryPlan{empty: true}
		return
	}
	if c.Status != "ok" || c.Observed != len(c.Selection) || c.Fingerprint != library.Digest(t) {
		return
	}
	page := Page{Status: c.Status, Total: c.Total, Translation: c.Translated}
	for _, id := range c.Selection {
		page.Items = append(page.Items, Record{ID: id, Type: "identifier"})
	}
	next, e := PubMedSummary(t, page)
	if e == nil {
		x.pubmed[lang] = summaryPlan{summary: next, search: c.Fingerprint, offset: t.Query.Page * pageSize(t.Query)}
	}
}

func (x *simulationState) summaryAllowed(t Template) (Template, library.Coverage) {
	proposal, ok := x.pubmed[t.Query.Language]
	if ok && proposal.empty {
		return Template{}, library.Coverage{Status: "empty", Reason: "no PMIDs selected"}
	}
	if !ok || library.Digest(proposal.summary) != library.Digest(t) {
		return Template{}, library.Coverage{Status: "denied", Reason: "missing or changed PMID selection · review a new batch"}
	}
	return proposal.summary, library.Coverage{}
}
