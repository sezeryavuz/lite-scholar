// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Keep versioned preprints separate from any reported journal publication.
// This is descriptive metadata. It never requests an enclosure or a paper.
type Preprint struct {
	Base, Abstract, Primary, JournalDOI string
	Authors, Categories                 []string
}

var (
	legacyID     = regexp.MustCompile(`^([a-z][a-z0-9-]{0,23}(?:\.[A-Z]{2})?/([0-9]{2}(?:0[1-9]|1[012]))([0-9]{3}))(v[1-9][0-9]{0,7})?$`)
	arxivWord    = regexp.MustCompile(`^(?:(ti|abs|cat|au|all):)?("[\p{L}\p{M}0-9 _.',/-]+"|[\p{L}\p{M}0-9_][\p{L}\p{M}0-9_.'/-]*)`)
	categoryName = regexp.MustCompile(`^[A-Za-z][a-zA-Z-]*(?:\.[A-Z]{2})?$`)
)

func preprintID(s string) (base, version string, ok bool) {
	if g := arxivID.FindStringSubmatch(s); g != nil {
		ym := g[1][:4]
		seq := g[1][5:]
		digits := 5
		if ym >= "0704" && ym <= "1412" {
			digits = 4
		}
		if ym < "0704" || len(seq) != digits || strings.Trim(seq, "0") == "" {
			return
		}
		return g[1], g[2], true
	}
	if g := legacyID.FindStringSubmatch(s); g != nil && g[3] != "000" && (g[2] >= "9107" || g[2] <= "0703") {
		return g[1], g[4], true
	}
	return
}

// Only documented fields enter the grammar. A user-supplied prefix cannot
// turn a term into an identifier lookup or introduce a different parameter.
func arxivExpression(input, field string) (string, error) {
	if field == "" {
		field = "all"
	}
	if !slices.Contains([]string{"all", "ti", "abs", "au", "cat"}, field) {
		return "", library.Invalid
	}
	var terms []string
	depth := 0
	operand := true
	for input = strings.TrimSpace(input); len(input) > 0; input = strings.TrimSpace(input) {
		switch input[0] {
		case '(':
			if !operand {
				terms = append(terms, "AND")
			}
			depth++
			if depth > 4 {
				return "", library.Invalid
			}
			terms = append(terms, "(")
			input = input[1:]
			operand = true
			continue
		case ')':
			if operand || depth == 0 {
				return "", library.Invalid
			}
			terms = append(terms, ")")
			depth--
			input = input[1:]
			continue
		}
		m := arxivWord.FindStringSubmatch(input)
		if m == nil {
			return "", library.Invalid
		}
		input = input[len(m[0]):]
		if len(input) > 0 && !strings.ContainsAny(input[:1], " \t)") {
			return "", library.Invalid
		}
		if m[1] == "" && (m[2] == "AND" || m[2] == "OR" || m[2] == "ANDNOT") {
			if operand {
				return "", library.Invalid
			}
			terms = append(terms, m[2])
			operand = true
			continue
		}
		f := m[1]
		if f == "" {
			f = field
		}
		if f == "cat" && !categoryName.MatchString(m[2]) || strings.Trim(m[2], "\" ") == "" {
			return "", library.Invalid
		}
		if !operand {
			terms = append(terms, "AND")
		}
		terms = append(terms, f+":"+m[2])
		operand = false
	}
	if operand || depth != 0 {
		return "", library.Invalid
	}
	return strings.Join(terms, " "), nil
}

// Atom text fields carry one plain string. encoding/xml otherwise drops
// nested content and could silently turn two fragments into a different ID.
type atomValues []string

func (v *atomValues) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for _, a := range start.Attr {
		if a.Name.Local == "type" && a.Value != "text" && a.Value != "text/plain" {
			return library.Invalid
		}
	}
	var field struct {
		Text     string     `xml:",chardata"`
		Children []struct{} `xml:",any"`
	}
	if err := d.DecodeElement(&field, &start); err != nil || len(field.Children) > 0 {
		return library.Invalid
	}
	*v = append(*v, field.Text)
	return nil
}

type classification struct {
	Term string `xml:"term,attr"`
}
type atomArticle struct {
	IDs        atomValues       `xml:"http://www.w3.org/2005/Atom id"`
	Titles     atomValues       `xml:"http://www.w3.org/2005/Atom title"`
	Summary    atomValues       `xml:"http://www.w3.org/2005/Atom summary"`
	First      atomValues       `xml:"http://www.w3.org/2005/Atom published"`
	Revised    atomValues       `xml:"http://www.w3.org/2005/Atom updated"`
	DOI        atomValues       `xml:"http://arxiv.org/schemas/atom doi"`
	Journal    atomValues       `xml:"http://arxiv.org/schemas/atom journal_ref"`
	Primary    []classification `xml:"http://arxiv.org/schemas/atom primary_category"`
	Categories []classification `xml:"http://www.w3.org/2005/Atom category"`
	Authors    []struct {
		Names atomValues `xml:"http://www.w3.org/2005/Atom name"`
	} `xml:"http://www.w3.org/2005/Atom author"`
	Links []struct {
		Rel string `xml:"rel,attr"`
		URL string `xml:"href,attr"`
	} `xml:"http://www.w3.org/2005/Atom link"`
}

func (a atomArticle) record(requested string) (Record, error) {
	var r Record
	for _, v := range []struct {
		k string
		n int
	}{{"id", len(a.IDs)}, {"title", len(a.Titles)}, {"published", len(a.First)}, {"updated", len(a.Revised)}, {"author", len(a.Authors)}} {
		if v.n == 0 {
			return r, fieldFault(v.k, library.Missing)
		}
	}
	if len(a.IDs) != 1 || len(a.Titles) != 1 || len(a.First) != 1 || len(a.Revised) != 1 ||
		len(a.Summary) > 1 || len(a.DOI) > 1 || len(a.Journal) > 1 || len(a.Primary) > 1 ||
		len(a.Authors) == 0 || len(a.Authors) > 512 || len(a.Categories) > 96 || len(a.Links) > 16 {
		return r, library.Invalid
	}
	url := strings.TrimSpace(a.IDs[0])
	if !matchArxiv(url, requested) {
		return r, fieldFault("id", library.Invalid)
	}
	_, suffix, _ := strings.Cut(url, "/abs/")
	base, version, ok := preprintID(suffix)
	if !ok || version == "" {
		return r, fieldFault("id", library.Invalid)
	}
	for _, link := range a.Links {
		if link.Rel != "" && link.Rel != "alternate" {
			continue
		}
		if !matchArxiv(link.URL, suffix) {
			return r, fieldFault("link", library.Conflict)
		}
	}
	r.ID = url
	r.Link = "https://arxiv.org/abs/" + suffix
	r.Version = version
	r.Type = "preprint"
	r.Date, r.Updated = strings.TrimSpace(a.First[0]), strings.TrimSpace(a.Revised[0])
	issued, e := time.Parse(time.RFC3339, r.Date)
	changed, err := time.Parse(time.RFC3339, r.Updated)
	if e != nil || err != nil || changed.Before(issued) {
		return Record{}, fieldFault("published-or-updated", library.Invalid)
	}
	clean := func(value string) string { return strings.Join(strings.Fields(value), " ") }
	r.Title = clean(a.Titles[0])
	if r.Title == "" || len(r.Title) > 2048 {
		return Record{}, fieldFault("title", library.Invalid)
	}
	m := &Preprint{Base: base}
	r.Preprint = m
	if len(a.Summary) > 0 {
		m.Abstract = clean(a.Summary[0])
	}
	if len(a.Journal) > 0 {
		r.Journal = clean(a.Journal[0])
	}
	if len(m.Abstract) > 32768 || len(r.Journal) > 2048 {
		return Record{}, library.Invalid
	}
	if len(a.DOI) > 0 {
		m.JournalDOI = strings.TrimSpace(a.DOI[0])
		if library.DOI(m.JournalDOI) == "" {
			return Record{}, fieldFault("doi", library.Invalid)
		}
	}
	for _, author := range a.Authors {
		if len(author.Names) != 1 {
			return Record{}, library.Invalid
		}
		name := clean(author.Names[0])
		if name == "" || len(name) > 256 {
			return Record{}, library.Invalid
		}
		m.Authors = append(m.Authors, name)
	}
	for _, c := range a.Categories {
		if c.Term == "" || len(c.Term) > 96 || strings.IndexFunc(c.Term, unicode.IsControl) >= 0 {
			return Record{}, library.Invalid
		}
		if !slices.Contains(m.Categories, c.Term) {
			m.Categories = append(m.Categories, c.Term)
		}
	}
	if len(a.Primary) == 1 {
		m.Primary = a.Primary[0].Term
		if !slices.Contains(m.Categories, m.Primary) {
			return Record{}, library.Conflict
		}
	}
	return r, nil
}

func parsePreprints(t Template, body []byte) (Page, error) {
	q := t.Query
	var feed struct {
		XMLName xml.Name      `xml:"http://www.w3.org/2005/Atom feed"`
		Total   atomValues    `xml:"http://a9.com/-/spec/opensearch/1.1/ totalResults"`
		Offset  atomValues    `xml:"http://a9.com/-/spec/opensearch/1.1/ startIndex"`
		Entries []atomArticle `xml:"http://www.w3.org/2005/Atom entry"`
	}
	var page Page
	if xml.Unmarshal(body, &feed) != nil || len(feed.Total) > 1 || len(feed.Offset) > 1 || len(feed.Total) != len(feed.Offset) {
		return page, library.Invalid
	}
	if len(feed.Total) == 1 {
		if strings.TrimSpace(feed.Offset[0]) != strconv.Itoa(q.Page*pageSize(q)) {
			return Page{}, issue("envelope", "/feed/startIndex", library.Conflict)
		}
		if numbered(&page, q, strings.TrimSpace(feed.Total[0])) != nil {
			return Page{}, issue("envelope", "/feed/totalResults", library.Invalid)
		}
	} else if q.Op == "search" {
		page.Status, page.Warning = "partial", "missing OpenSearch count"
	}
	requested := ""
	if q.Op == "resolve" {
		if len(feed.Entries) != 1 {
			return Page{}, library.Invalid
		}
		requested = q.ID
	}
	if page.Total != nil && len(feed.Entries) > 0 && *page.Total < q.Page*pageSize(q)+len(feed.Entries) {
		return Page{}, issue("envelope", "/feed/totalResults", library.Conflict)
	}
	var issues selectionErrors
	seen := map[string]bool{}
	for i, item := range feed.Entries {
		if i >= pageSize(q) {
			page.Status, page.Warning = "truncated", "entry cap"
			break
		}
		r, e := item.record(requested)
		if e == nil {
			if err := checkRow(t, &r); err != nil {
				e = fieldFault("identity-or-date", err)
			}
		}
		if e == nil && seen[r.Link] {
			e = fieldFault("id", library.Conflict)
		}
		if e != nil {
			if fail := issues.reject(t, &page, i, e); fail != nil {
				return Page{}, fail
			}
			continue
		}
		if page.Omitted > 0 {
			r.PagePosition = i + 1
		}
		seen[r.Link] = true
		page.Items = append(page.Items, r)
	}
	return issues.finish(page)
}

// Store the scholarly relationship as a reported reference. A DOI alone
// does not make the version of record equivalent to this preprint.
func keepPreprint(m *library.Edition, r Record) {
	data := r.Preprint
	m.Native = data.Base + r.Version
	m.Work = "arxiv:" + data.Base
	m.Basis = "first submission"
	m.Abstract = data.Abstract
	// The discovery harness owns only authored responses. Its example link
	// must never point the reader to an unrelated real paper with that ID.
	m.Link = "https://example.org/preprints/" + m.Native
	m.Note = "Authored preprint · revision " + r.Updated
	if r.Journal != "" {
		m.Note += " · reported journal reference " + r.Journal
	}
	if data.JournalDOI != "" {
		m.Note += " · reported journal DOI " + data.JournalDOI
	}
	var authors []obj
	for _, name := range data.Authors {
		authors = append(authors, obj{"literal": name})
	}
	csl := obj{"id": "arXiv:" + m.Native, "type": "article", "title": m.Title, "URL": m.Link, "version": m.Version,
		"issued": obj{"raw": r.Date}, "author": authors, "keyword": data.Categories}
	if data.Abstract != "" {
		csl["abstract"] = data.Abstract
	}
	m.CSL = library.JSON(csl)
}

func preprintAssertions(o *library.Observation, r Record) {
	m := r.Preprint
	o.Basis = "first submission"
	o.Fields["base_id"] = m.Base
	o.Fields["revision_time"] = r.Updated
	o.Fields["authors"] = strings.Join(m.Authors, " · ")
	o.Fields["categories"] = strings.Join(m.Categories, ", ")
	o.Fields["primary_category"] = m.Primary
	o.Fields["abstract"] = m.Abstract
	o.Fields["journal"] = r.Journal
	o.Fields["journal_doi"] = m.JournalDOI
}

func preprintPath(key string) string {
	tag := map[string]string{
		"title": "title", "date": "published", "base_id": "id", "version": "id", "link": "id", "revision_time": "updated",
		"authors": "author/name", "categories": "category/@term", "primary_category": "arxiv:primary_category/@term",
		"abstract": "summary", "journal": "arxiv:journal_ref", "journal_doi": "arxiv:doi",
	}[key]
	if tag == "" {
		return "record/" + key
	}
	return "feed/entry/" + tag
}
