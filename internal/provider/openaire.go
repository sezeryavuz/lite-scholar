// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A research product can combine several manifestations. Keep the graph's
// own date and identifier apart from any reported date on a copy.
type ResearchProduct struct {
	Kind, RawLanguage, Collected, RawCollection, DOIPath, RepositoryField string
	Authors, Repositories                                                 []string
	Instances                                                             []ProductInstance
}

type ProductInstance struct {
	Date   string   `json:"date,omitempty"`
	Source string   `json:"source,omitempty"`
	Links  []string `json:"links,omitempty"`
}

func (p *ResearchProduct) clone() *ResearchProduct {
	if p == nil {
		return nil
	}
	v := *p
	v.Authors = slices.Clone(v.Authors)
	v.Repositories = slices.Clone(v.Repositories)
	v.Instances = slices.Clone(v.Instances)
	for i := range v.Instances {
		v.Instances[i].Links = slices.Clone(v.Instances[i].Links)
	}
	return &v
}

const productSelect = "id,mainTitle,type,pids,publicationDate,dateOfCollection,language,authors.fullName,collectedFrom,instances"

var (
	productDOI    = regexp.MustCompile("^10[.][0-9]{4,9}/[a-z0-9._()/+-]+$")
	productID     = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]{0,95}(::[a-zA-Z0-9_.-]{1,128})?$")
	graphLanguage = regexp.MustCompile("^[a-z]{3}$")
)

func productKind(value string) string {
	switch value {
	case "publication":
		return "article"
	case "dataset", "software", "other":
		return value
	}
	return ""
}

func productRequest(t *Template) error {
	q := t.Query
	v := t.Parameters
	v.Set("page_size", "50")
	v.Set("select", productSelect)
	// V4 has no separate DOI path. Only a single value may enter a filter.
	if q.Op == "resolve" {
		id := library.DOI(q.ID)
		if !productDOI.MatchString(id) || q.Terms != "" || q.Tag != "" || q.From != "" || q.Cursor != "" || q.Language != "" {
			return library.Invalid
		}
		v.Set("filter", "ids.doi:"+id)
		v.Set("page", "1")
		t.Loss = "one unambiguous product only · no copy resolution"
		return nil
	}
	if q.ID != "" || q.Tag != "" && productKind(q.Tag) == "" || q.Cursor != "" && (q.Cursor == "*") != (q.Page == 0) {
		return library.Invalid
	}
	v.Set("search", q.Terms)
	var filters []string
	if q.Tag != "" {
		filters = append(filters, "type:"+q.Tag)
	}
	if q.From != "" {
		if strings.HasPrefix(q.From, "0000") {
			return library.Invalid
		}
		filters = append(filters, "from_publication_year:"+q.From[:4], "to_publication_year:"+q.To[:4])
		t.Loss = "publication years only · the product date can precede the cited version · verify exact days locally"
	}
	if len(filters) > 0 {
		v.Set("filter", strings.Join(filters, ","))
	}
	if q.Cursor != "" {
		v.Set("cursor", q.Cursor)
	} else {
		v.Set("page", strconv.Itoa(q.Page+1))
	}
	return nil
}

func productPage(p *Page, q Query, m obj, size int) error {
	h := dict(m["header"])
	n, ok := countValue(h["numFound"])
	if !ok || h["pageSize"] == nil || !expectedCount(h, "pageSize", pageSize(q)) || size > pageSize(q) || m["error"] != nil || m["errors"] != nil {
		return library.Invalid
	}
	if q.Op == "resolve" && (n > 1 || size > 1) {
		return library.Conflict
	}
	if q.Cursor == "" {
		if h["page"] == nil || !expectedCount(h, "page", q.Page+1) || h["nextCursor"] != nil {
			return library.Conflict
		}
		return numbered(p, q, h["numFound"])
	}
	if h["page"] != nil {
		return library.Conflict
	}
	p.Total = &n
	seen := q.Page*pageSize(q) + size
	if seen > n {
		return library.Conflict
	}
	next, valid := h["nextCursor"].(string)
	if h["nextCursor"] != nil && (!valid || !safeToken(next)) {
		return library.Invalid
	}
	if next == q.Cursor || next == "" {
		if seen < n {
			p.Status, p.Warning = "partial", "cursor ended before reported total"
		}
		return nil
	}
	if next == "*" || seen == n || size != pageSize(q) {
		p.Status, p.Warning = "partial", "inconsistent cursor and product count"
		return nil
	}
	p.Next = next
	return nil
}

func productSources(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	if arr(v) == nil || len(arr(v)) > 16 {
		return nil, library.Invalid
	}
	var out []string
	for _, entry := range arr(v) {
		name, ok := dict(entry)["value"].(string)
		if !ok || !factText(name, 96) {
			return nil, library.Invalid
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

func productInstance(raw any) (ProductInstance, error) {
	var out ProductInstance
	a := dict(raw)
	if a == nil || a["urls"] != nil && arr(a["urls"]) == nil || len(arr(a["urls"])) > 8 {
		return out, library.Invalid
	}
	var e error
	if out.Date, e = depositTime(a["publicationDate"], true); e != nil {
		return out, e
	}
	if a["hostedby"] != nil {
		name, ok := dict(a["hostedby"])["value"].(string)
		if !ok || !factText(name, 96) {
			return out, library.Invalid
		}
		out.Source = name
	}
	for _, raw := range arr(a["urls"]) {
		link, ok := raw.(string)
		if !ok || !library.SafeLink(link) || len(link) > 512 {
			return out, library.Invalid
		}
		if !slices.Contains(out.Links, link) {
			out.Links = append(out.Links, link)
		}
	}
	return out, nil
}

func productRecord(q Query, a obj) (Record, error) {
	title, ok := a["mainTitle"].(string)
	id, _ := a["id"].(string)
	if !ok || !factText(title, 512) || !productID.MatchString(id) || strings.Contains(id, "..") {
		return Record{}, library.Invalid
	}
	p := &ResearchProduct{Kind: str(a["type"]), RawCollection: str(a["dateOfCollection"]), RepositoryField: "collectedFrom"}
	r := Record{ID: id, Title: title, Type: productKind(p.Kind), Product: p}
	if a["private"] != nil && a["private"] != false || a["visibility"] != nil && a["visibility"] != "public" {
		return Record{}, library.Denied
	}
	if r.Type == "" || q.Tag != "" && p.Kind != q.Tag {
		return Record{}, library.Conflict
	}
	for key, limit := range map[string]int{"pids": 32, "authors": 32, "instances": 12} {
		if a[key] != nil && (arr(a[key]) == nil || len(arr(a[key])) > limit) {
			return Record{}, library.Invalid
		}
	}
	for i, entry := range arr(a["pids"]) {
		key, valid := dict(entry)["scheme"].(string)
		value, present := dict(entry)["value"].(string)
		if !valid || !present || !factText(key, 48) || !factText(value, 256) {
			return Record{}, library.Invalid
		}
		if !strings.EqualFold(key, "doi") {
			continue
		}
		if library.DOI(value) == "" || r.DOI != "" && library.DOI(r.DOI) != library.DOI(value) {
			return Record{}, library.Conflict
		}
		if r.DOI == "" {
			r.DOI = value
			p.DOIPath = "/results/pids/" + strconv.Itoa(i) + "/value"
		}
	}
	if q.Op == "resolve" && library.DOI(r.DOI) != library.DOI(q.ID) || a["doi"] != nil &&
		(library.DOI(str(a["doi"])) == "" || library.DOI(str(a["doi"])) != library.DOI(r.DOI)) {
		return Record{}, library.Conflict
	}
	var e error
	if r.Date, e = depositTime(a["publicationDate"], true); e != nil {
		return Record{}, e
	}
	if q.From != "" && (len(r.Date) < 4 || r.Date[:4] < q.From[:4] || r.Date[:4] > q.To[:4]) {
		return Record{}, library.Conflict
	}
	if p.Collected, e = depositTime(a["dateOfCollection"], false); e != nil {
		return Record{}, e
	}
	if a["language"] != nil {
		p.RawLanguage = str(dict(a["language"])["code"])
		if !graphLanguage.MatchString(p.RawLanguage) {
			return Record{}, library.Invalid
		}
		r.Language = map[string]string{"tur": "tr", "eng": "en"}[p.RawLanguage]
		if r.Language == "" {
			r.Language = p.RawLanguage
		}
	}
	for _, entry := range arr(a["authors"]) {
		name, valid := dict(entry)["fullName"].(string)
		if !valid || !factText(name, 128) {
			return Record{}, library.Invalid
		}
		p.Authors = append(p.Authors, name)
	}
	// The model and the selector use different capitalization. Reject any
	// disagreement because the reported repository credit is ambiguous.
	p.Repositories, e = productSources(a["collectedFrom"])
	if e != nil {
		return Record{}, e
	}
	if a["collectedfrom"] != nil {
		other, e := productSources(a["collectedfrom"])
		if e != nil || a["collectedFrom"] != nil && !slices.Equal(other, p.Repositories) {
			return Record{}, library.Conflict
		}
		if a["collectedFrom"] == nil {
			p.RepositoryField = "collectedfrom"
		}
		p.Repositories = other
	}
	for _, raw := range arr(a["instances"]) {
		instance, e := productInstance(raw)
		if e != nil {
			return Record{}, e
		}
		p.Instances = append(p.Instances, instance)
	}
	// A grouped result is never a verified edition. Keep each instance
	// pointer inert and distinguish it from the product's DOI landing page.
	if doi := library.DOI(r.DOI); doi != "" && library.SafeLink("https://doi.org/"+doi) {
		r.Link = "https://doi.org/" + doi
	}
	return r, nil
}

func keepProduct(m *library.Edition, r Record) {
	p := r.Product
	m.Work = "openaire:" + r.ID
	m.Basis = "product publication"
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Limits = "Synthetic metadata only · no grant for related files"
	credit := append([]string{"OpenAIRE Graph"}, p.Repositories...)
	credit = append(credit, p.Authors...)
	m.Rights.Attribution = strings.Join(credit, " · ")
	m.Note = "Graph product · may group several versions · metadata only"
	csl := obj{"id": m.Work, "title": r.Title, "type": map[string]string{"publication": "article-journal", "dataset": "dataset", "software": "software", "other": "document"}[p.Kind]}
	if r.DOI != "" {
		csl["DOI"] = r.DOI
	}
	if r.Date != "" {
		csl["issued"] = obj{"raw": r.Date}
	}
	if r.Link != "" {
		csl["URL"] = r.Link
	}
	if r.Language != "" {
		csl["language"] = r.Language
	}
	if len(p.Authors) > 0 {
		authors := make([]obj, 0, len(p.Authors))
		for _, name := range p.Authors {
			authors = append(authors, obj{"literal": name})
		}
		csl["author"] = authors
	}
	m.CSL = library.JSON(csl)
}

func productFields(o *library.Observation, r Record) {
	p := r.Product
	o.Fields["product_id"] = r.ID
	o.Fields["product_type"] = p.Kind
	o.Fields["doi"] = r.DOI
	o.Fields["collected"] = p.Collected
	o.Fields["authors"] = strings.Join(p.Authors, " · ")
	o.Fields["repositories"] = strings.Join(p.Repositories, " · ")
	if len(p.Instances) > 0 {
		o.Fields["instances"] = string(library.JSON(p.Instances))
	}
	o.Basis = "product publication"
}

func productAssertion(a *library.Assertion, k string, r Record) {
	field := map[string]string{"product_id": "id", "title": "mainTitle", "date": "publicationDate", "product_type": "type", "collected": "dateOfCollection", "authors": "authors/fullName", "repositories": r.Product.RepositoryField + "/value", "language": "language/code", "instances": "instances"}[k]
	if field != "" {
		a.Path = "/results/" + field
	}
	if k == "collected" {
		a.Raw = r.Product.RawCollection
	}
	if k == "language" {
		a.Raw = r.Product.RawLanguage
	}
	if k == "doi" || k == "link" {
		a.Path = "/results/pids"
		if r.Product.DOIPath != "" {
			a.Path = r.Product.DOIPath
		}
		if k == "link" {
			a.Raw = r.DOI
			a.Confidence = "derived DOI link · availability unchecked"
		}
	}
}

func productFixture(filter string, refresh bool) string {
	rows := []obj{{"id": "demo_2026::canopy", "type": "publication", "mainTitle": "Outdoor shade measurements", "publicationDate": "2024", "dateOfCollection": "2026-11-04T15:00:00Z", "language": obj{"code": "eng"}, "authors": []obj{{"fullName": "Canopy fixture group"}}, "collectedFrom": []obj{{"value": "Example repository"}}, "pids": []obj{{"scheme": "doi", "value": "10.0000/outdoor-16"}}, "instances": []obj{{"hostedby": obj{"value": "Example preprint archive"}, "publicationDate": "2024-10-08", "urls": []string{"https://example.org/preprint/16"}}, {"hostedby": obj{"value": "Example journal"}, "publicationDate": "2026-02-01", "urls": []string{"https://example.org/publication/16"}}}}}
	if refresh {
		rows[0]["dateOfCollection"] = "2026-12-11T09:00:00Z"
		if !strings.Contains(filter, "ids.doi:") {
			rows = append(rows, obj{"id": "demo_2026::deposit", "type": "dataset", "mainTitle": "Gölge deneyinin açık ölçümleri", "publicationDate": "2025-10", "dateOfCollection": "2026-12-11T09:00:00Z", "language": obj{"code": "tur"}, "collectedFrom": []obj{{"value": "Example repository"}}, "pids": []obj{{"scheme": "doi", "value": "10.0000/outdoor-data"}}})
		}
	}
	// Simulate the submitted filters, including the year change during
	// a multi-week exercise. The parser independently checks the response.
	for clause := range strings.SplitSeq(filter, ",") {
		name, value, _ := strings.Cut(clause, ":")
		rows = slices.DeleteFunc(rows, func(r obj) bool {
			year := str(r["publicationDate"])[:4]
			switch name {
			case "from_publication_year":
				return year < value
			case "to_publication_year":
				return year > value
			case "type":
				return str(r["type"]) != value
			case "ids.doi":
				pids, _ := r["pids"].([]obj)
				return !slices.ContainsFunc(pids, func(id obj) bool { return id["scheme"] == "doi" && id["value"] == value })
			}
			return false
		})
	}
	return string(library.JSON(obj{"header": obj{"numFound": len(rows), "page": 1, "pageSize": 50}, "results": rows}))
}
