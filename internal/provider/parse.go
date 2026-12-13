package provider

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Record struct {
	Journal                                                                                         string   `json:"Journal,omitempty"`
	Serials                                                                                         []string `json:"Serials,omitempty"`
	OtherTitles                                                                                     []string `json:"OtherTitles,omitempty"`
	ID, Title, Type, Language, Date, Updated, Link, DOI, Version, Status, Parent, External, License string
	Kids, References, Related                                                                       []string
	Manuscript                                                                                      bool
}
type Page struct {
	Expires         string `json:"Expires,omitempty"`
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
func ids(v any) (out []string) {
	for _, a := range arr(v) {
		if s := str(a); s != "" {
			out = append(out, s)
		}
	}
	return
}
func unix(v any) string {
	sec, e := strconv.ParseInt(str(v), 10, 64)
	if e != nil || sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).UTC().Format(time.RFC3339)
}
func dateParts(v any) string {
	var a []string
	for i, n := range arr(first(dict(v)["date-parts"])) {
		s := str(n)
		if i > 0 && len(s) == 1 {
			s = "0" + s
		}
		a = append(a, s)
	}
	return strings.Join(a, "-")
}
func Parse(t Template, b []byte) (Page, error) {
	if len(b) == 0 || len(b) > t.MaxBytes {
		return Page{}, library.Invalid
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
	if t.Query.Op == "feed" || t.Query.Op == "jats" || t.Query.Provider == "arxiv" || t.Query.Provider == "doaj" {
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
		if t.Query.Clock == "index" || t.Query.Clock == "datestamp" {
			when = r.Updated
		}
		if t.Query.Clock != "" && (len(when) < 10 || when[:10] < t.Query.From || when[:10] > t.Query.To) {
			return Page{}, library.Invalid
		}
		if seen[r.ID] {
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
	if p.Total != nil {
		offset := t.Query.Page * pageSize(t.Query)
		if *p.Total < 0 || len(p.Items) > 0 && *p.Total < offset+len(p.Items) {
			return Page{}, library.Invalid
		}
		if *p.Total > offset+len(p.Items) && (p.Next == "" || len(p.Items) < pageSize(t.Query)) {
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
	if library.Decode(b, &raw) != nil {
		return Page{}, library.Invalid
	}
	m := dict(raw)
	var p Page
	var items any
	bad := library.Invalid
	switch q.Provider {
	case "openalex":
		if q.Op == "search" || q.Op == "incoming" {
			items = m["results"]
			if n, e := strconv.Atoi(str(dict(m["meta"])["count"])); e != nil {
				return p, bad
			} else {
				p.Total = &n
				if n > pageSize(q)*(q.Page+1) {
					p.Next = strconv.Itoa(q.Page + 1)
				}
			}
		} else {
			items = []any{m}
		}
	case "crossref", "crossref_polite":
		if m["status"] != "ok" {
			return p, bad
		}
		msg := dict(m["message"])
		if q.Op == "search" {
			items = msg["items"]
			p.Next = str(msg["next-cursor"])
			if n, e := strconv.Atoi(str(msg["total-results"])); e != nil {
				return p, bad
			} else {
				p.Total = &n
				if len(arr(items)) < 50 && n <= 50*(q.Page+1) {
					p.Next = ""
				}
			}
		} else {
			items = []any{msg}
		}
	case "hn_search":
		items = m["hits"]
		n, e := strconv.Atoi(str(m["nbPages"]))
		if e != nil || n < 0 || str(m["page"]) != strconv.Itoa(q.Page) {
			return p, bad
		}
		if n > q.Page+1 {
			p.Next = strconv.Itoa(q.Page + 1)
		}
	case "hn_official":
		if q.Op == "recent" {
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
	case "pmc_cloud", "unpaywall":
		items = []any{m}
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
		items = m["items"]
	case "pubmed":
		if q.Op == "search" {
			search := dict(m["esearchresult"])
			items = search["idlist"]
			n, e := strconv.Atoi(str(search["count"]))
			if e != nil {
				return p, bad
			}
			p.Total = &n
			if n > (q.Page+1)*pageSize(q) {
				p.Next = strconv.Itoa(q.Page + 1)
			}
		} else {
			items = []any{dict(m["result"])[q.ID]}
		}
	case "europepmc":
		items = dict(m["resultList"])["result"]
		p.Next = str(m["nextCursorMark"])
	case "opencitations":
		items = raw
	case "github", "stack":
		items = m["items"]
		if q.Op == "releases" {
			items = raw
		}

	case "openml":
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
			r.ID = strings.TrimPrefix(r.ID, "https://openalex.org/")
			if !work.MatchString(r.ID) {
				return p, bad
			}
			r.Title = str(a["display_name"])
			r.Date = str(a["publication_date"])
			var err error
			if r.References, err = checkWorkIDs(a["referenced_works"]); err != nil {
				return p, err
			}
			if r.Related, err = checkWorkIDs(a["related_works"]); err != nil {
				return p, err
			}
			loc := dict(a["primary_location"])
			r.Version = str(loc["version"])
			r.License = str(loc["license"])
			r.Link = str(loc["landing_page_url"])
		case "crossref", "crossref_polite":
			r.DOI = str(a["DOI"])
			r.ID = library.DOI(r.DOI)
			r.Title = str(first(a["title"]))
			r.Date = dateParts(a["published"])
			r.Updated = str(dict(a["indexed"])["date-time"])
			r.Link = str(a["URL"])
			for _, k := range []string{"updated-by", "update-to"} {
				for _, u := range arr(a[k]) {
					rel := dict(u)
					r.References = append(r.References, k+":"+str(rel["DOI"]))
					r.Status = str(rel["type"])
				}
			}
		case "hn_search":
			r.ID = str(a["objectID"])
			if !number.MatchString(r.ID) {
				return p, bad
			}
			r.Date = unix(a["created_at_i"])
			if r.Date == "" {
				return p, bad
			}
			r.Type = q.Tag
			r.Status = "unconfirmed"
			r.Parent = str(a["story_id"])
			r.External = r.Link
			r.Link = "https://news.ycombinator.com/item?id=" + r.ID
			if r.Type == "comment" {
				r.Title = "Comment " + r.ID
			}
		case "hn_official":
			if q.Op == "recent" {
				r.ID = str(v)
			} else if r.ID != q.ID {
				return p, bad
			}
			if !number.MatchString(r.ID) {
				return p, bad
			}
			r.Type = str(a["type"])
			r.Date = unix(a["time"])
			r.External = r.Link
			r.Link = "https://news.ycombinator.com/item?id=" + r.ID
			r.Parent = str(a["parent"])
			r.Kids = ids(a["kids"])
			if a["dead"] == true || a["deleted"] == true {
				r = Record{ID: r.ID, Status: "deleted", Link: r.Link}
				p.Status = "partial"
				p.Warning = "removed item"
			} else if q.Op == "item" && (r.Type == "" || r.Date == "") {
				return p, bad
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
		case "pmc_cloud":
			r.ID = str(a["pmcid"])
			r.Version = str(a["version"])
			r.License = str(a["license_code"])
			manuscript, ok := a["is_manuscript"].(bool)
			r.Manuscript = manuscript
			if !ok || r.ID+"."+r.Version != q.ID || r.License == "" {
				return p, library.Denied
			}
		case "datacite":
			d := dict(a["attributes"])
			r.DOI = str(d["doi"])
			r.Title = str(dict(first(d["titles"]))["title"])
			r.Date = str(d["publicationYear"])
			r.Version = str(d["version"])
			r.Type = "dataset"
			r.Link = str(d["url"])
			for _, x := range arr(d["relatedIdentifiers"]) {
				r.Related = append(r.Related, str(dict(x)["relationType"])+":"+str(dict(x)["relatedIdentifier"]))
			}
		case "zenodo":
			d := dict(a["metadata"])
			r.Title = str(d["title"])
			r.Version = str(d["version"])
			r.Date = str(d["publication_date"])
			r.Type = "dataset"
			if d["access_right"] != "open" {
				return p, library.Denied
			}
		case "trdizin":
			r.Date = str(a["year"])
		case "pubmed":
			if q.Op == "search" {
				r.ID = str(v)
			} else {
				r.ID = str(a["uid"])
			}
			if !number.MatchString(r.ID) {
				return p, bad
			}
		case "europepmc":
			source := str(a["source"])
			if r.ID == "" || len(source) < 2 || len(source) > 12 || strings.Trim(source, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
				return p, bad
			}
			r.ID = source + ":" + r.ID
			r.Date = str(a["firstPublicationDate"])
		case "opencitations":
			r.ID = str(a["oci"])
			r.Type = "citation"
			r.Parent = str(a["citing"])
			r.Related = []string{str(a["cited"])}
			r.Date = str(a["creation"])
		case "unpaywall":
			r.ID = library.DOI(r.DOI)
			loc := dict(a["best_oa_location"])
			r.License = str(loc["license"])
			r.Link = str(loc["url_for_pdf"])
			r.Version = str(loc["version"])
		case "github":
			if !number.MatchString(r.ID) || a["private"] != nil && a["private"] != false || a["pull_request"] != nil || a["draft"] == true || q.Op == "repositories" && a["private"] != false || q.Op == "issues" && a["repository_url"] != "https://api.github.com/repos/"+q.ID || q.Op == "releases" && (a["draft"] != false || str(a["tag_name"]) == "") {
				return p, library.Denied
			}
			r.Type = q.Op
			if r.Title == "" {
				r.Title = str(a["name"])
			}
			r.Link = str(a["html_url"])
			r.Date = str(a["created_at"])
			r.Updated = str(a["updated_at"])
			if q.Op == "releases" {
				r.Date = str(a["published_at"])
				r.Version = str(a["tag_name"])
			}
		case "stack":
			r.ID = str(a["question_id"])
			if !number.MatchString(r.ID) {
				return p, bad
			}
			r.ID = "stackoverflow:" + r.ID
			r.License = str(a["content_license"])
			r.Link = str(a["link"])
			r.Type = "question"
			r.Date = unix(a["creation_date"])
			r.Updated = unix(a["last_activity_date"])
		case "openml":
			r.ID = str(a["did"])
			if q.Op == "resolve" {
				r.ID = str(a["id"])
			}
			r.Title = str(a["name"])
			r.Version = str(a["version"])
			r.Status = str(a["status"])
			r.Type = "dataset"
		case "openaire":
			r.Title = str(a["mainTitle"])
			switch str(a["type"]) {
			case "dataset", "software":
				r.Type = str(a["type"])
			}
			for _, rawID := range arr(a["pids"]) {
				pid := dict(rawID)
				if pid["scheme"] != "doi" {
					continue
				}
				value := str(pid["value"])
				if library.DOI(value) == "" || r.DOI != "" && library.DOI(r.DOI) != library.DOI(value) {
					return p, library.Conflict
				}
				r.DOI = value
			}
			r.Date = str(a["publicationDate"])
		}
		if err := validateIdentity(q, r); err != nil {
			return p, err
		}
		if r.External != "" && !library.SafeLink(r.External) {
			r.External = ""
		}
		p.Items = append(p.Items, r)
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
		case xml.StartElement:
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

type entry struct {
	ID        string `xml:"id"`
	GUID      string `xml:"guid"`
	Title     string `xml:"title"`
	Date      string `xml:"pubDate"`
	Published string `xml:"published"`
	Updated   string `xml:"updated"`
	Link      struct {
		Href string `xml:"href,attr"`
		Text string `xml:",chardata"`
	} `xml:"link"`
}

func parseXML(t Template, b []byte) (Page, error) {
	var p Page
	if e := xmlSafe(b); e != nil {
		return p, e
	}
	if t.Query.Op == "jats" {
		return jats(t, b)
	}
	if t.Query.Provider == "doaj" {
		return doajPage(t, b)
	}
	var x struct {
		XMLName xml.Name
		Total   *string `xml:"http://a9.com/-/spec/opensearch/1.1/ totalResults"`
		Offset  *string `xml:"http://a9.com/-/spec/opensearch/1.1/ startIndex"`
		Channel *struct {
			Items []entry `xml:"item"`
			Lang  string  `xml:"language"`
		} `xml:"channel"`
		Entries []entry `xml:"entry"`
	}
	if xml.Unmarshal(b, &x) != nil {
		return p, library.Invalid
	}
	if t.Query.Provider == "arxiv" && t.Query.Op == "search" {
		if x.Total != nil || x.Offset != nil {
			if x.Total == nil || x.Offset == nil || strings.TrimSpace(*x.Offset) != strconv.Itoa(t.Query.Page*pageSize(t.Query)) || numbered(&p, t.Query, strings.TrimSpace(*x.Total)) != nil {
				return p, library.Invalid
			}
		} else if len(x.Entries) >= pageSize(t.Query) {
			p.Status, p.Warning = "partial", "missing OpenSearch count"
		}
	}
	entries := x.Entries
	lang := ""
	if x.XMLName.Local == "rss" && x.Channel != nil {
		entries = x.Channel.Items
		lang = x.Channel.Lang
	} else if x.XMLName.Local != "feed" {
		return p, library.Invalid
	}
	for i, item := range entries {
		if i >= 100 || t.Query.Provider == "arxiv" && i >= 50 {
			p.Status = "truncated"
			p.Warning = "entry cap"
			break
		}
		link := strings.TrimSpace(item.Link.Text)
		if link == "" {
			link = item.Link.Href
		}
		id := item.GUID
		if id == "" {
			id = item.ID
		}
		if id == "" {
			id = link
		}
		if t.Query.Provider != "arxiv" && strings.Contains(id, "://") && !library.SafeLink(id) {
			id = "redacted-" + library.Hash([]byte(id))
			p.Warning = "untrusted source key · local digest only"
			p.Status = "partial"
		}
		if id == "" {
			id = library.Hash([]byte(item.Title + item.Date))
			p.Warning = "weak key · review collisions"
			p.Status = "partial"
		}
		date := item.Published
		if item.Date != "" {
			date = item.Date
			for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z} {
				if parsed, e := time.Parse(layout, item.Date); e == nil {
					date = parsed.UTC().Format(time.RFC3339)
					break
				}
			}
		}
		typ := "news"
		if t.Query.Provider == "arxiv" {
			typ = "preprint"
			requested := ""
			if t.Query.Op == "resolve" {
				requested = t.Query.ID
			}
			if !matchArxiv(id, requested) || requested != "" && len(entries) != 1 {
				return p, library.Invalid
			}
		}
		if item.Title == "" {
			return p, library.Invalid
		}
		p.Items = append(p.Items, Record{ID: id, Link: link, Title: item.Title, Language: lang, Date: date, Updated: item.Updated, Type: typ})
	}
	return p, nil
}
func jats(t Template, b []byte) (Page, error) {
	var p Page
	var a struct {
		XMLName xml.Name
		IDs     []struct {
			Type  string `xml:"pub-id-type,attr"`
			Value string `xml:",chardata"`
		} `xml:"front>article-meta>article-id"`
		Version string `xml:"front>article-meta>article-version"`
		Title   string `xml:"front>article-meta>title-group>article-title"`
		License struct {
			Href string `xml:"href,attr"`
		} `xml:"front>article-meta>permissions>license"`
		Sections []struct {
			Title string   `xml:"title"`
			Paras []string `xml:"p"`
		} `xml:"body>sec"`
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	found := false
	for {
		v, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return p, library.Invalid
		}
		if tag, ok := v.(xml.StartElement); ok && tag.Name.Local == "article" {
			if found || d.DecodeElement(&a, &tag) != nil {
				return p, library.Invalid
			}
			found = true
		}
	}
	r := Record{Version: a.Version, Title: a.Title, License: a.License.Href, Type: "article"}
	for _, id := range a.IDs {
		switch id.Type {
		case "pmc", "pmcid":
			if r.ID != "" {
				return p, library.Conflict
			}
			r.ID = "PMC" + strings.TrimPrefix(id.Value, "PMC")
		case "doi":
			if r.DOI != "" || library.DOI(id.Value) == "" {
				return p, library.Conflict
			}
			r.DOI = id.Value
		}
	}
	if !found || r.ID+"."+r.Version != t.Query.ID || r.Title == "" || r.License != "https://creativecommons.org/publicdomain/zero/1.0/" {
		return p, library.Denied
	}
	var text strings.Builder
	for _, sect := range a.Sections {
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		fmt.Fprint(&text, sect.Title)
		for _, para := range sect.Paras {
			fmt.Fprint(&text, "\n", para)
		}
	}
	if text.Len() == 0 || text.Len() > 8*library.MiB {
		return p, library.Invalid
	}
	p.Items = []Record{r}
	p.Text = []byte(text.String())
	return p, nil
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
