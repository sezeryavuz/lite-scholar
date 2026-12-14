// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"encoding/xml"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	atomNS   = "http://www.w3.org/2005/Atom"
	textNS   = "http://www.w3.org/XML/1998/namespace"
	dublinNS = "http://purl.org/dc/elements/1.1/"
	termsNS  = "http://purl.org/dc/terms/"
)

var (
	feedLanguage = regexp.MustCompile(`^[a-zA-Z]{2,8}(-[a-zA-Z0-9]{1,8}){0,6}$`)
	feedToken    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.,:_/-]{0,239}$`)
	feedOffset   = regexp.MustCompile(`^[+-]([01][0-9]|2[0-3])[0-5][0-9]$`)
)

// Fields from a publisher must stay distinct from the observer's clock.
// Category labels are checked transiently. The raw page and article bodies
// never enter a record, and a link is not a request template.
type FeedEntry struct {
	Forum, Topic, Post, Position                                                     string `json:",omitempty"`
	Role, Study, RawStudy, Standard, Stage, StandardDate                             string
	Format, Key, LangPath, Language, DatePath, Published, UpdatePath, Changed, Match string
}

type feedItem struct {
	relations, relatedLinks []string
	fields                  map[string]string
	categories              []string
	links                   []alternate
	lang, langPath          string
}
type alternate struct{ href, lang string }

func feedAttr(s xml.StartElement, ns, name string) string {
	for _, a := range s.Attr {
		if a.Name.Space == ns && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func feedText(d *xml.Decoder, root xml.StartElement, maxBytes int) (string, error) {
	var body strings.Builder
	for {
		tok, e := d.Token()
		if e != nil {
			return "", library.Invalid
		}
		switch v := tok.(type) {
		case xml.EndElement:
			if v.Name != root.Name {
				return "", library.Invalid
			}
			return strings.TrimSpace(body.String()), nil
		case xml.CharData:
			if body.Len()+len(v) > maxBytes {
				return "", library.Invalid
			}
			body.Write(v)
		case xml.Comment:
		default:
			return "", library.Invalid
		}
	}
}

// Go's RFC1123 parser can silently assign zero offset to an unknown zone.
// Convert only unambiguous documented suffixes, leaving the original intact.
func feedTime(raw string, rss bool) (string, error) {
	if raw == "" {
		return "", nil
	}
	var stamp time.Time
	var err error
	if rss {
		part := strings.Fields(raw)
		if len(part) < 5 || len(raw) > 96 {
			return "", library.Invalid
		}
		zone := part[len(part)-1]
		offsets := map[string]string{"UT": "+0000", "UTC": "+0000", "GMT": "+0000", "EST": "-0500", "EDT": "-0400", "CST": "-0600", "CDT": "-0500", "MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700"}
		if v, ok := offsets[zone]; ok {
			part[len(part)-1] = v
		} else if !feedOffset.MatchString(zone) {
			return "", library.Invalid
		}
		stamp, err = mail.ParseDate(strings.Join(part, " "))
	} else {
		if len(raw) < 20 || len(raw) > 35 || raw[len(raw)-1] != 'Z' && (!strings.Contains(raw[len(raw)-6:], ":") || !feedOffset.MatchString(strings.ReplaceAll(raw[len(raw)-6:], ":", ""))) {
			return "", library.Invalid
		}
		stamp, err = time.Parse(time.RFC3339Nano, raw)
	}
	if err != nil || stamp.UTC().Year() <= 0 || stamp.UTC().Year() > 9999 {
		return "", library.Invalid
	}
	return stamp.UTC().Format(time.RFC3339Nano), nil
}

func feedURL(raw string) string {
	if !library.SafeLink(raw) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

func (f feedItem) displayLink() (string, bool) {
	best, conflict, priority := "", false, 0
	for _, l := range f.links {
		score := 1
		if l.lang != "" {
			if !strings.EqualFold(l.lang, f.lang) {
				continue
			}
			score = 2
		}
		if score < priority {
			continue
		}
		clean := feedURL(l.href)
		if score > priority {
			best, priority, conflict = clean, score, clean == ""
		} else if best != clean {
			conflict = true
		}
	}
	if conflict {
		return "", true
	}
	return best, false
}
func feedIdentity(fields map[string]string, link string, atom bool) (string, string, string) {
	key := "guid"
	if atom {
		key = "id"
	}
	raw := fields[key]
	switch {
	case raw != "" && strings.Contains(raw, "://"):
		if library.SafeLink(raw) && len(raw) <= 512 {
			return raw, key, ""
		}
		return "redacted-" + library.Hash([]byte(raw)), "digest", "untrusted entry key · digest only"
	case raw != "":
		if feedToken.MatchString(raw) && !strings.Contains(raw, "..") && !strings.Contains(raw, "//") {
			return raw, key, ""
		}
		return "redacted-" + library.Hash([]byte(raw)), "digest", "untrusted entry key · digest only"
	case link != "":
		if len(link) > 512 {
			return "link-" + library.Hash([]byte(link)), "URL digest", ""
		}
		return link, "URL", ""
	default:
		return "weak-" + library.Digest([]string{fields["title"], fields["published"], fields["pubDate"]}), "weak", "weak entry key · check possible collisions"
	}
}

func feedMatch(text string, categories []string) string {
	matches := func(s string) bool {
		s = strings.ToLower(s)
		return strings.Contains(s, "shade") || strings.Contains(s, "gölge")
	}
	if matches(text) {
		return "title"
	}
	if slices.ContainsFunc(categories, matches) {
		return "category"
	}
	return ""
}

func feedPlain(raw string, limit int) bool {
	if len(raw) == 0 || len(raw) > limit || strings.ContainsAny(raw, "<>") {
		return false
	}
	return strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zp, unicode.Zl) }) < 0
}

func (f *feedItem) read(d *xml.Decoder, root xml.StartElement, atom bool) error {
	f.fields = map[string]string{}
	prefix := "channel/item/"
	if atom {
		prefix = "feed/entry/"
	}
	f.lang = feedAttr(root, textNS, "lang")
	if f.lang != "" {
		f.langPath = prefix + "@xml:lang"
	}
	for {
		tok, e := d.Token()
		if e != nil {
			return library.Invalid
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name == root.Name {
			return nil
		}
		node, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		id := node.Name.Local
		ns := node.Name.Space
		switch {
		case atom && ns == atomNS && (id == "title" || id == "id" || id == "published" || id == "updated"):
		case !atom && ns == "" && (id == "title" || id == "guid" || id == "pubDate" || id == "link"):
		case !atom && ns == termsNS && (id == "modified" || id == "issued"):
		case !atom && ns == dublinNS && id == "relation":
			if len(f.relations) >= 16 {
				return library.Invalid
			}
			raw, e := feedText(d, node, 2048)
			if e != nil {
				return e
			}
			f.relations = append(f.relations, raw)
			continue
		case !atom && ns == dublinNS && id == "language":
		case id == "category" && ((atom && ns == atomNS) || (!atom && ns == "")):
			value := feedAttr(node, "", "term")
			if !atom {
				value, e = feedText(d, node, 256)
			} else {
				e = d.Skip()
			}
			if e != nil || len(f.categories) >= 64 || !feedPlain(value, 256) {
				return library.Invalid
			}
			f.categories = append(f.categories, value)
			continue
		case atom && ns == atomNS && id == "link":
			rel, kind := feedAttr(node, "", "rel"), feedAttr(node, "", "type")
			if rel == "related" {
				if len(f.relatedLinks) >= 16 {
					return library.Invalid
				}
				f.relatedLinks = append(f.relatedLinks, feedAttr(node, "", "href"))
			}
			if (rel == "" || rel == "alternate") && (kind == "" || kind == "text/html" || kind == "application/xhtml+xml") {
				if len(f.links) >= 16 {
					return library.Invalid
				}
				f.links = append(f.links, alternate{feedAttr(node, "", "href"), feedAttr(node, "", "hreflang")})
			}
			if d.Skip() != nil {
				return library.Invalid
			}
			continue
		default:
			if d.Skip() != nil {
				return library.Invalid
			}
			continue
		}
		if _, seen := f.fields[id]; seen {
			return library.Conflict
		}
		value, e := feedText(d, node, 4096)
		if e != nil || value == "" {
			return library.Invalid
		}
		if id == "title" {
			if atom && feedAttr(node, "", "type") != "" && feedAttr(node, "", "type") != "text" {
				return library.Invalid
			}
			value = strings.Join(strings.Fields(value), " ")
			if lang := feedAttr(node, textNS, "lang"); lang != "" {
				f.lang, f.langPath = lang, prefix+"title/@xml:lang"
			}
		}
		if id == "link" {
			f.links = append(f.links, alternate{href: value})
		}
		f.fields[id] = value
	}
}

func (f feedItem) record(atom bool, lang, langPath string) (Record, string, error) {
	a := f.fields
	info := &FeedEntry{Format: "RSS", DatePath: "channel/item/pubDate", Published: a["pubDate"], UpdatePath: "channel/item/dcterms:modified", Changed: a["modified"]}
	if atom {
		info.Format, info.DatePath, info.Published = "Atom", "feed/entry/published", a["published"]
		info.UpdatePath, info.Changed = "feed/entry/updated", a["updated"]
	} else if a["issued"] != "" {
		if info.Published != "" {
			return Record{}, "", library.Conflict
		}
		info.Published, info.DatePath = a["issued"], "channel/item/dcterms:issued"
	}
	if a["language"] != "" {
		if f.lang != "" && !strings.EqualFold(f.lang, a["language"]) {
			return Record{}, "", library.Conflict
		}
		f.lang, f.langPath = a["language"], "channel/item/dc:language"
	}
	if f.lang == "" {
		f.lang, f.langPath = lang, langPath
	}
	if f.lang != "" && !feedLanguage.MatchString(f.lang) || !feedPlain(a["title"], 1024) {
		return Record{}, "", library.Invalid
	}
	info.Language, info.LangPath = f.lang, f.langPath
	info.Match = feedMatch(a["title"], f.categories)
	r := Record{Title: a["title"], Type: "news", Language: f.lang, Feed: info}
	var e error
	if r.Date, e = feedTime(info.Published, !atom && a["pubDate"] != ""); e != nil {
		return Record{}, "", e
	}
	if r.Updated, e = feedTime(info.Changed, false); e != nil {
		return Record{}, "", e
	}
	if r.Date != "" && r.Updated != "" {
		first, _ := time.Parse(time.RFC3339, r.Date)
		next, _ := time.Parse(time.RFC3339, r.Updated)
		if next.Before(first) {
			return Record{}, "", library.Conflict
		}
	}
	link, unclear := f.displayLink()
	r.Link = link
	id, scheme, warning := feedIdentity(a, link, atom)
	if unclear {
		if scheme == "weak" && len(f.links) > 0 {
			id = "redacted-" + library.Hash([]byte(f.links[0].href))
			scheme = "digest"
		}
		warning = "ambiguous or unsafe article link · omitted"
	}
	if atom && (a["id"] == "" || info.Changed == "") {
		warning = "incomplete Atom identity or modification time"
	}
	r.ID, info.Key = id, scheme
	return r, warning, nil
}

func readSyndication(t Template, b []byte) (Page, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	var root xml.StartElement
	for {
		tok, e := d.Token()
		if e != nil {
			return Page{}, library.Invalid
		}
		if start, ok := tok.(xml.StartElement); ok {
			root = start
			break
		}
	}
	atom := root.Name == (xml.Name{Space: atomNS, Local: "feed"})
	if !atom && root.Name != (xml.Name{Local: "rss"}) {
		return Page{}, library.Invalid
	}
	lang, langPath := feedAttr(root, textNS, "lang"), "feed/@xml:lang"
	if !atom {
		langPath = "rss/@xml:lang"
		if ver := feedAttr(root, "", "version"); ver != "" && ver != "2.0" {
			return Page{}, library.Invalid
		}
	}
	var items []feedItem
	var p Page
	channel, closed, seenLang := false, false, false
	for {
		tok, e := d.Token()
		if e != nil {
			return Page{}, library.Invalid
		}
		if end, ok := tok.(xml.EndElement); ok {
			if end.Name == root.Name {
				break
			}
			if !atom && end.Name == (xml.Name{Local: "channel"}) {
				closed = true
				continue
			}
			return Page{}, library.Invalid
		}
		node, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		id, ns := node.Name.Local, node.Name.Space
		switch {
		case !atom && ns == "" && id == "channel":
			if channel {
				return Page{}, library.Conflict
			}
			channel = true
			if value := feedAttr(node, textNS, "lang"); value != "" {
				lang, langPath = value, "channel/@xml:lang"
			}
		case !atom && ns == "" && id == "language":
			if !channel || closed || seenLang {
				return Page{}, library.Conflict
			}
			lang, e = feedText(d, node, 64)
			if e != nil || !feedLanguage.MatchString(lang) {
				return Page{}, library.Invalid
			}
			seenLang, langPath = true, "channel/language"
		case (atom && ns == atomNS && id == "entry") || (!atom && ns == "" && id == "item"):
			if !atom && (!channel || closed) {
				return Page{}, library.Invalid
			}
			if len(items) >= 100 {
				p.Status, p.Warning = "truncated", "entry cap"
				if d.Skip() != nil {
					return Page{}, library.Invalid
				}
				continue
			}
			var row feedItem
			if e := row.read(d, node, atom); e != nil {
				return Page{}, e
			}
			items = append(items, row)
		case id == "link" && ns == atomNS && feedAttr(node, "", "rel") == "next":
			if p.Status == "" {
				p.Status, p.Warning = "partial", "latest feed · additional page not read"
			}
			if d.Skip() != nil {
				return Page{}, library.Invalid
			}
		case id == "deleted-entry" && ns == "http://purl.org/atompub/tombstones/1.0":
			if p.Status == "" {
				p.Status, p.Warning = "partial", "withdrawal signal · review source history"
			}
			if d.Skip() != nil {
				return Page{}, library.Invalid
			}
		case id == "channel" || id == "entry" || id == "item" || id == "error" || id == "errors" || id == "html":
			return Page{}, library.Conflict
		default:
			if d.Skip() != nil {
				return Page{}, library.Invalid
			}
		}
	}
	if !atom && !closed || lang != "" && !feedLanguage.MatchString(lang) {
		return Page{}, library.Invalid
	}
	for _, row := range items {
		item, warning, e := row.record(atom, lang, langPath)
		if e != nil {
			return Page{}, e
		}
		if warning != "" && p.Status == "" {
			p.Status, p.Warning = "partial", warning
		}
		if e := publisherFields(&item, row, t); e != nil {
			return Page{}, e
		}
		p.Items = append(p.Items, item)
	}
	if t.Query.Provider == "discourse_demo" && !forumConsistent(p.Items) {
		return Page{}, library.Conflict
	}
	return p, nil
}
