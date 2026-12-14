// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"strings"
)

const jatsReader = "JATS/2"
const pmcCC0 = "https://creativecommons.org/publicdomain/zero/1.0/"

func pmcEnvelope(t Template, root *pmcPart) (*pmcPart, string, error) {
	id := t.Parameters.Get("identifier")
	req := root.one("request")
	when := root.value("responseDate")
	if !pmcID.MatchString(t.Query.ID) || id != "oai:pubmedcentral.nih.gov:"+strings.Split(t.Query.ID[3:], ".")[0] || !oaDate(when, false) ||
		req == nil || req.text() != "https://pmc.ncbi.nlm.nih.gov/api/oai/v1/mh/" || req.attr["identifier"] != id ||
		req.attr["verb"] != "GetRecord" || req.attr["metadataPrefix"] != "pmc" {
		return nil, "", library.Conflict
	}
	record := root.one("GetRecord").one("record")
	h := record.one("header")
	stamp := h.value("datestamp")
	if h.value("identifier") != id || !oaDate(stamp, true) || stamp > when {
		return nil, "", library.Conflict
	}
	sets := map[string]bool{}
	for _, part := range h.parts {
		if part.tag == "setSpec" {
			v := part.text()
			if !feedPlain(v, 256) || sets[v] {
				return nil, "", library.Conflict
			}
			sets[v] = true
		}
	}
	if !sets["pmc-open"] {
		return nil, "", library.Denied
	}
	article := record.one("metadata").one("article")
	if article == nil || article.attr["article-type"] != "research-article" {
		return nil, "", library.Denied
	}
	return article, stamp, nil
}

func pmcArticle(q Query, article *pmcPart, stamp string) (Record, error) {
	x := &PMCRecord{Stamp: stamp, Open: true}
	r := Record{Type: "article", Archive: x, Updated: stamp}
	meta := article.one("front").one("article-meta")
	grant := meta.one("permissions").one("license")
	if grant == nil || grant.attr["xlink:href"] != pmcCC0 {
		return r, library.Denied
	}
	r.License = pmcCC0
	seen := map[string]bool{}
	for _, part := range meta.parts {
		if part.tag != "article-id" {
			continue
		}
		field, v := part.attr["pub-id-type"], part.text()
		if seen[field] {
			return r, library.Conflict
		}
		seen[field] = true
		switch field {
		case "pmcid":
			// A publisher version can be a free-form description. Require
			// a separately versioned archive ID in this reading profile.
			if v != q.ID {
				return r, library.Conflict
			}
			r.ID, r.Version, _ = strings.Cut(v, ".")
		case "pmid":
			if !number.MatchString(v) {
				return r, library.Invalid
			}
			x.PMID = v
		case "doi":
			if library.DOI(v) == "" {
				return r, library.Invalid
			}
			r.DOI = v
		default:
			return r, library.Denied
		}
	}
	if r.ID == "" || meta.value("article-version") != r.Version {
		return r, library.Conflict
	}
	r.Title = meta.one("title-group").value("article-title")
	var e error
	r.Language, e = bibLanguage(article.attr["xml:lang"])
	if e != nil || r.Language == "" || !feedPlain(r.Title, 4096) {
		return r, library.Invalid
	}
	date := meta.one("pub-date")
	if date == nil || date.attr["date-type"] != "pub" {
		return r, library.Invalid
	}
	r.Date = date.attr["iso-8601-date"]
	if len(r.Date) != 10 || !library.Date(r.Date) || r.Date > stamp {
		return r, library.Invalid
	}
	group := meta.one("contrib-group")
	if group == nil || len(group.parts) == 0 || len(group.parts) > 64 {
		return r, library.Invalid
	}
	names := []string{}
	for _, author := range group.parts {
		name := author.one("name")
		given, family := name.value("given-names"), name.value("surname")
		if author.attr["contrib-type"] != "author" || !feedPlain(given, 128) || !feedPlain(family, 128) {
			return r, library.Invalid
		}
		names = append(names, given+" "+family)
	}
	x.Author = strings.Join(names, " · ")
	return r, nil
}

// Each heading and paragraph starts its own line. Replace layout line
// breaks inside paragraphs with spaces, preserve inline characters, and
// retain the original bytes independently of the UTF-8 derivative.
func pmcBody(body *pmcPart) ([]byte, error) {
	if body == nil || len(body.parts) == 0 {
		return nil, library.Invalid
	}
	var out strings.Builder
	seen := map[string]bool{}
	lines := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")
	var walk func(*pmcPart) error
	walk = func(section *pmcPart) error {
		id := section.attr["id"]
		if id != "" {
			if seen[id] {
				return library.Conflict
			}
			seen[id] = true
		}
		if len(section.parts) < 2 || section.parts[0].tag != "title" || !feedPlain(section.parts[0].text(), 512) {
			return library.Invalid
		}
		for _, part := range section.parts {
			if part.tag == "sec" {
				if err := walk(part); err != nil {
					return err
				}
				continue
			}
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(lines.Replace(part.text()))
			if out.Len() > 8*library.MiB {
				return library.Capacity
			}
		}
		return nil
	}
	for _, section := range body.parts {
		if e := walk(section); e != nil {
			return nil, e
		}
	}
	return []byte(out.String()), nil
}

func jats(t Template, b []byte) (Page, error) {
	root, err := pmcTree(b)
	if err != nil {
		return Page{}, err
	}
	a, stamp, err := pmcEnvelope(t, root)
	if err != nil {
		return Page{}, err
	}
	r, err := pmcArticle(t.Query, a, stamp)
	if err != nil {
		return Page{}, err
	}
	text, err := pmcBody(a.one("body"))
	if err != nil {
		return Page{}, err
	}
	return Page{Items: []Record{r}, Text: text}, nil
}
