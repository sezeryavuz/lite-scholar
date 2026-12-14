package provider

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"slices"
	"unicode/utf8"
)

type Record struct {
	PagePosition                                                                                    int               `json:"-"` // retain upstream rank across omitted deposits
	Archive                                                                                         *PMCRecord        `json:"archive,omitempty"`
	Crossref                                                                                        *DOIDeposit       `json:"doi_deposit,omitempty"`
	Work                                                                                            *OpenWork         `json:"work,omitempty"`
	HN                                                                                              *HNIdentity       `json:"hn,omitempty"`
	Repository                                                                                      *RepositoryRecord `json:"repository,omitempty"`
	Feed                                                                                            *FeedEntry        `json:"feed,omitempty"`
	Post                                                                                            *StackPost        `json:"post,omitempty"`
	Project                                                                                         *ProjectChange    `json:"project,omitempty"`
	Product                                                                                         *ResearchProduct  `json:"product,omitempty"`
	Dataset                                                                                         *Dataset          `json:"dataset,omitempty"`
	Deposit                                                                                         *Deposit          `json:"deposit,omitempty"`
	Life                                                                                            *LifeIndex        `json:"life_index,omitempty"`
	Index                                                                                           *NationalIndex    `json:"national_index,omitempty"`
	Citation                                                                                        *Citation         `json:"citation,omitempty"`
	Preprint                                                                                        *Preprint         `json:"Preprint,omitempty"`
	Journal                                                                                         string            `json:"Journal,omitempty"`
	Serials                                                                                         []string          `json:"Serials,omitempty"`
	OtherTitles                                                                                     []string          `json:"OtherTitles,omitempty"`
	ID, Title, Type, Language, Date, Updated, Link, DOI, Version, Status, Parent, External, License string
	Kids, References, Related                                                                       []string
	Manuscript                                                                                      bool
}
type Page struct {
	Omitted         int             `json:"omitted,omitempty"`
	Locations       *LocationReview `json:"-"`
	Translation     string          `json:"translation,omitempty"`
	Expires         string          `json:"Expires,omitempty"`
	Items           []Record
	Next            string
	Total           *int
	Status, Warning string
	Text            []byte
}
type obj = map[string]any

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func dict(v any) obj  { m, _ := v.(obj); return m }
func arr(v any) []any { a, _ := v.([]any); return a }
func first(v any) any {
	if a := arr(v); len(a) > 0 {
		return a[0]
	}
	return nil
}
func Parse(t Template, b []byte) (Page, error) {
	if len(b) == 0 || len(b) > t.MaxBytes {
		return Page{}, library.Invalid
	}
	if t.Query.Provider == "opencitations" && t.Query.Tag == "count" {
		var data []struct{ Count any }
		if library.Decode(b, &data) != nil || len(data) != 1 {
			return Page{}, library.Invalid
		}
		n, ok := countValue(str(data[0].Count))
		if !ok {
			return Page{}, library.Invalid
		}
		return Page{Status: "ok", Total: &n}, nil
	}
	if t.Query.Op == "pdf" {
		if !bytes.HasPrefix(b, []byte("%PDF-")) {
			return Page{}, library.Invalid
		}
		return Page{Status: "ok"}, nil
	}
	if !utf8.Valid(b) {
		return Page{}, library.Invalid
	}
	var p Page
	var e error
	if t.Query.Op == "feed" || t.Query.Op == "jats" || t.Query.Provider == "arxiv" || t.Query.Provider == "doaj" || t.Query.Provider == "oai_demo" {
		p, e = parseXML(t, b)
	} else {
		p, e = parseJSON(t, b)
	}
	if e != nil {
		return Page{}, e
	}
	if p.Next != "" && !safeToken(p.Next) {
		return Page{}, library.Invalid
	}
	seen := map[string]bool{}
	for i := range p.Items {
		r := &p.Items[i]
		if r.ID == "" || len(r.ID) > 512 || r.Date != "" && !library.Date(r.Date) || r.Updated != "" && !library.Date(r.Updated) {
			return Page{}, library.Invalid
		}
		if r.Link != "" && !library.SafeLink(r.Link) && !((t.Query.Provider == "hn_search" || t.Query.Provider == "hn_official") && number.MatchString(r.ID) && r.Link == "https://news.ycombinator.com/item?id="+r.ID) {
			r.Link = ""
		}
		when := r.Date
		if r.Work != nil && r.Work.RawDate != "" {
			when = r.Work.RawDate
		}
		if t.Query.Clock == "index" || t.Query.Clock == "updated" || t.Query.Clock == "datestamp" {
			when = r.Updated
		}
		if t.Query.Clock != "" && !(t.Query.Provider == "datacite" && t.Query.Clock == "publication") && t.Query.Provider != "pubmed" && t.Query.Provider != "europepmc" && (len(when) < 10 || when[:10] < t.Query.From || when[:10] > t.Query.To) {
			return Page{}, library.Invalid
		}
		if seen[r.ID] {
			if t.Query.Provider == "hn_official" {
				return Page{}, library.Conflict
			}
			p.Status = "partial"
			p.Warning = "repeated source key"
		}
		seen[r.ID] = true
	}
	if p.Status == "" {
		p.Status = "ok"
		if len(p.Items) == 0 {
			p.Status = "empty"
		}
	}
	// An empty page can be a legitimate end. A positive count, continuation
	// or failed single-edition lookup is different and must keep a gap.
	if p.Total != nil && t.Query.Provider != "oai_demo" {
		offset := t.Query.Page * pageSize(t.Query)
		if *p.Total < 0 || len(p.Items) > 0 && *p.Total < offset+len(p.Items) {
			return Page{}, library.Invalid
		}
		if p.Warning == "" && *p.Total > offset+len(p.Items) && (p.Next == "" || len(p.Items) < pageSize(t.Query)) {
			p.Status, p.Warning = "partial", "reported total exceeds visible page"
		}
	}
	if len(p.Items) == 0 && (p.Next != "" || t.Query.Op == "resolve" || t.Query.Op == "locate") {
		p.Status, p.Warning = "partial", "missing page or identifier"
	}
	if p.Next != "" && p.Next == t.Query.Cursor {
		p.Status = "partial"
		p.Warning = "repeated cursor"
	}
	return p, nil
}
func parseJSON(t Template, b []byte) (Page, error) {
	q := t.Query
	var raw any
	if !library.ValidJSONEscapes(b) || !library.JSONWithin(b, 2_000_000) || library.Decode(b, &raw) != nil {
		return Page{}, library.Invalid
	}
	m := dict(raw)
	var p Page
	var items any
	bad := library.Invalid
	switch q.Provider {
	case "openalex":
		var e error
		if items, e = openalexPage(&p, q, m); e != nil {
			return p, e
		}
	case "crossref", "crossref_polite":
		var e error
		if items, e = crossrefPage(&p, q, m); e != nil {
			return p, e
		}
	case "hn_search":
		if e := hnSearchPage(&p, q, m); e != nil {
			return p, e
		}
		items = m["hits"]
	case "hn_official":
		if q.Op == "recent" {
			if len(arr(raw)) > 500 {
				return p, bad
			}
			items = raw
		} else if raw == nil {
			return Page{Status: "partial", Warning: "absent item", Items: []Record{{ID: q.ID, Status: "absent"}}}, nil
		} else {
			items = []any{m}
		}
	case "pmc_id":
		if m["status"] != "ok" {
			return p, bad
		}
		items = m["records"]
		if len(arr(items)) > 1 {
			return p, bad
		}
	case "unpaywall":
		return locationPage(q, m)
	case "pmc_cloud":
		return pmcLocation(q, m)
	case "datacite":
		items = m["data"]
		if q.Op == "resolve" {
			items = []any{items}
		}
	case "zenodo":
		items = dict(m["hits"])["hits"]
		if q.Op == "resolve" {
			items = []any{m}
		}
	case "trdizin":
		return nationalPage(q, m)
	case "pubmed":
		if q.Op == "search" {
			return pubmedSearch(q, m)
		}
		return pubmedSummaries(q, m)
	case "europepmc":
		return literaturePage(q, m)
	case "opencitations":
		items = raw
	case "github", "stack":
		items = m["items"]
		if q.Op == "releases" || q.Op == "since" {
			items = raw
		}
		if q.Op == "tag" {
			items = []any{raw}
		}

	case "openml":
		if m["error"] != nil {
			return p, bad
		}
		items = dict(m["data"])["dataset"]
		if q.Op == "resolve" {
			items = []any{m["data_set_description"]}
		}
	case "openaire":
		items = m["results"]
	default:
		return p, library.Denied
	}
	if arr(items) == nil {
		return p, bad
	}
	if (q.Provider == "crossref" || q.Provider == "crossref_polite") && p.Total != nil && len(arr(items)) > 0 && *p.Total < q.Page*pageSize(q)+len(arr(items)) {
		return Page{}, library.Invalid
	}
	if e := pageDetails(&p, q, m, len(arr(items))); e != nil {
		return Page{}, e
	}
	limit := pageSize(q)
	if q.Op == "recent" {
		limit = 500
	}
	for i, v := range arr(items) {
		if i >= limit {
			p.Status = "truncated"
			p.Warning = "page limit"
			break
		}
		a := dict(v)
		r := Record{ID: str(a["id"]), Title: str(a["title"]), Type: "article", Language: str(a["language"]), DOI: str(a["doi"]), Link: str(a["url"])}
		switch q.Provider {
		case "openalex":
			var e error
			if r, e = openalexRecord(q, a); e != nil {
				return p, e
			}
			if r.Work.LocationCount > len(r.Work.Locations) {
				p.Status, p.Warning = "partial", "reported locations exceed selected copies"
			}
		case "crossref", "crossref_polite":
			var e error
			if r, e = crossrefRecord(q, a); e != nil {
				// The response envelope is already validated. A malformed
				// deposit cannot supply metadata, notices or file rights.
				// Never advance a singleton lookup or an all-invalid page.
				if t.connected && q.Op == "search" && len(arr(items)) > 1 && e == library.Invalid {
					p.Omitted++
					p.Status, p.Warning = "partial", "unusable deposit omitted · metadata and notices incomplete"
					continue
				}
				return p, e
			}
			if p.Omitted > 0 {
				r.PagePosition = i + 1
			}
		case "hn_search":
			var e error
			if r, e = hnIndexed(q, a); e != nil {
				return p, e
			}
			if q.Op == "newest" && len(p.Items) > 0 && r.Date > p.Items[len(p.Items)-1].Date {
				return p, library.Conflict
			}
		case "hn_official":
			var e error
			if r, e = hnOfficial(q, v); e != nil {
				return p, e
			}
			if r.Status == "deleted" {
				p.Status, p.Warning = "partial", "removed item"
			}
			if r.Status == "unsupported" {
				p.Status, p.Warning = "partial", "item outside story and comment scope"
			}
		case "pmc_id":
			var err error
			if r, err = pmcVersion(q, a); err != nil {
				return p, err
			}
			if r.Version == "" {
				p.Status = "partial"
				p.Warning = "edition unresolved"
			}
		case "datacite", "zenodo":
			var e error
			if q.Provider == "datacite" {
				r, e = dataCiteRecord(q, a)
			} else {
				r, e = zenodoRecord(q, a)
			}
			if e != nil {
				return Page{}, e
			}
		case "opencitations":
			r.ID = str(a["oci"])
			r.Type = "citation"
			r.Parent = edgeDOI(str(a["citing"]))
			r.Related = []string{edgeDOI(str(a["cited"]))}
			r.Date = str(a["creation"])
		case "github":
			if q.Op == "since" {
				keep, e := projectDateFilter(q, a, t.connected)
				if e != nil {
					return Page{}, e
				}
				if !keep {
					p.Omitted++
					continue
				}
			}
			var e error
			if r, e = projectRecord(q, a); e != nil {
				return Page{}, e
			}
		case "stack":
			var e error
			if r, e = stackRecord(q, a); e != nil {
				return Page{}, e
			}
			if len(p.Items) > 0 {
				before := p.Items[len(p.Items)-1]
				if q.Clock == "creation" && before.Date < r.Date || q.Clock != "creation" && before.Updated < r.Updated {
					return Page{}, library.Conflict
				}
			}
			if r.Post.IsAccepted && slices.ContainsFunc(p.Items, func(x Record) bool { return x.Post.IsAccepted }) {
				return Page{}, library.Conflict
			}
		case "openml":
			var e error
			if r, e = mlRecord(q, a); e != nil {
				return Page{}, e
			}
		case "openaire":
			var e error
			if r, e = productRecord(q, a); e != nil {
				return Page{}, e
			}
		}
		if err := validateIdentity(q, r); err != nil {
			return p, err
		}
		if r.External != "" && !library.SafeLink(r.External) {
			r.External = ""
		}
		p.Items = append(p.Items, r)
	}
	if (q.Provider == "crossref" || q.Provider == "crossref_polite") && p.Omitted > 0 && len(p.Items) == 0 {
		return Page{}, library.Invalid
	}
	return p, nil
}
func xmlSafe(b []byte) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	depth := 0
	roots := 0
	for {
		v, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return library.Invalid
		}
		switch x := v.(type) {
		case xml.Directive:
			return library.Denied
		case xml.ProcInst:
			if x.Target != "xml" {
				return library.Denied
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(x)) > 0 {
				return library.Invalid
			}
		case xml.StartElement:
			if len(x.Attr) > 128 {
				return library.Invalid
			}
			attrs := map[xml.Name]bool{}
			for _, a := range x.Attr {
				if attrs[a.Name] {
					return library.Invalid
				}
				attrs[a.Name] = true
			}
			if depth == 0 {
				roots++
				if roots > 1 {
					return library.Invalid
				}
			}
			depth++
			if depth > 16 || x.Name.Local == "script" || x.Name.Local == "iframe" {
				return library.Invalid
			}
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func parseXML(t Template, b []byte) (Page, error) {
	var p Page
	if e := xmlSafe(b); e != nil {
		return p, e
	}
	if t.Query.Op == "jats" {
		return jats(t, b)
	}
	if t.Query.Provider == "arxiv" {
		return parsePreprints(t.Query, b)
	}
	if t.Query.Provider == "oai_demo" {
		return institutePage(t, b)
	}
	if t.Query.Provider == "doaj" {
		return doajPage(t, b)
	}
	return readSyndication(t, b)
}
func pageSize(q Query) int {
	switch q.Provider {
	case "hn_search", "zenodo":
		return 25
	case "openalex":
		if q.Op == "incoming" {
			return 10
		}
	}
	return 50
}
