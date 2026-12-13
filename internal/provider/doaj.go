// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/xml"
	"regexp"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Only article metadata, restricted to the advertised Dublin Core format.
// A datestamp records catalogue activity. A deleted header says nothing
// about whether the article itself was corrected or retracted.
type oaRecord struct {
	Headers []struct {
		Sets   []string `xml:"http://www.openarchives.org/OAI/2.0/ setSpec"`
		Keys   []string `xml:"http://www.openarchives.org/OAI/2.0/ identifier"`
		Dates  []string `xml:"http://www.openarchives.org/OAI/2.0/ datestamp"`
		Status string   `xml:"status,attr"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ header"`
	Metadata []struct {
		DC []struct {
			Subjects []string `xml:"http://purl.org/dc/elements/1.1/ subject"`
			Titles   []string `xml:"http://purl.org/dc/elements/1.1/ title"`
			Language []string `xml:"http://purl.org/dc/elements/1.1/ language"`
			Date     []string `xml:"http://purl.org/dc/elements/1.1/ date"`
			IDs      []string `xml:"http://purl.org/dc/elements/1.1/ identifier"`
			Sources  []string `xml:"http://purl.org/dc/elements/1.1/ source"`
		} `xml:"http://www.openarchives.org/OAI/2.0/oai_dc/ dc"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ metadata"`
}

type oaToken struct {
	Value   string  `xml:",chardata"`
	Expires string  `xml:"expirationDate,attr"`
	Cursor  *string `xml:"cursor,attr"`
	Size    *string `xml:"completeListSize,attr"`
}

var doajArticle = regexp.MustCompile(`^oai:doaj\.org/article:[0-9a-f]{32}$`)
var issnKey = regexp.MustCompile(`^[0-9]{4}-[0-9]{3}[0-9X]$`)

func validISSN(s string) bool {
	if !issnKey.MatchString(s) {
		return false
	}
	code := strings.ReplaceAll(s, "-", "")
	total := 0
	for i, v := range code {
		n := int(v - '0')
		if v == 'X' {
			n = 10
		}
		total += n * (8 - i)
	}
	return total%11 == 0
}

func oaDate(raw string, day bool) bool {
	if day && len(raw) == 10 {
		_, e := time.Parse(time.DateOnly, raw)
		return e == nil
	}
	_, e := time.Parse("2006-01-02T15:04:05Z", raw)
	return e == nil && len(raw) == 20
}

func (v oaRecord) article() (Record, error) {
	var r Record
	if len(v.Headers) != 1 {
		return r, library.Invalid
	}
	h := v.Headers[0]
	if len(h.Keys) != 1 || len(h.Dates) != 1 {
		return r, library.Invalid
	}
	r.ID, r.Updated = strings.TrimSpace(h.Keys[0]), strings.TrimSpace(h.Dates[0])
	if !doajArticle.MatchString(r.ID) || !oaDate(r.Updated, true) {
		return r, library.Invalid
	}
	if h.Status == "deleted" && len(v.Metadata) == 0 {
		r.Status = "deleted"
		return r, nil
	}
	if h.Status != "" || len(v.Metadata) != 1 || len(v.Metadata[0].DC) != 1 {
		return r, library.Invalid
	}
	d := v.Metadata[0].DC[0]
	if len(d.Titles) < 1 || len(d.Titles) > 8 || len(d.IDs) > 16 || len(d.Sources) > 16 || len(d.Language) > 8 || len(d.Date) > 1 {
		return r, library.Invalid
	}
	r.Title = strings.TrimSpace(d.Titles[0])
	r.Type = "article"
	if r.Title == "" || len(r.Title) > 4096 {
		return r, library.Invalid
	}
	for _, s := range d.Titles[1:] {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > 4096 {
			return r, library.Invalid
		}
		r.OtherTitles = append(r.OtherTitles, s)
	}
	if len(d.Language) > 0 {
		r.Language = strings.TrimSpace(d.Language[0])
		if len(r.Language) > 32 || strings.ContainsAny(r.Language, " \r\n\t") {
			return r, library.Invalid
		}
	}
	if len(d.Date) > 0 {
		r.Date = strings.TrimSpace(d.Date[0])
	}
	for _, raw := range d.IDs {
		s := strings.TrimSpace(raw)
		if id := library.DOI(s); id != "" {
			if r.DOI != "" && library.DOI(r.DOI) != id {
				return r, library.Conflict
			}
			r.DOI = s
		}
		if r.Link == "" && library.SafeLink(s) {
			r.Link = s
		}
	}
	for _, raw := range d.Sources {
		s := strings.TrimSpace(raw)
		if len(s) > 512 {
			return r, library.Invalid
		}
		if validISSN(s) {
			r.Serials = append(r.Serials, s)
		} else if s != "" && !issnKey.MatchString(s) && !strings.Contains(s, "://") && r.Journal == "" {
			r.Journal = s
		}
	}
	return r, nil
}

func doajPage(t Template, b []byte) (Page, error) {
	var msg struct {
		XMLName xml.Name `xml:"http://www.openarchives.org/OAI/2.0/ OAI-PMH"`
		Errors  []struct {
			Code string `xml:"code,attr"`
		} `xml:"http://www.openarchives.org/OAI/2.0/ error"`
		Lists []struct {
			Items  []oaRecord `xml:"http://www.openarchives.org/OAI/2.0/ record"`
			Tokens []oaToken  `xml:"http://www.openarchives.org/OAI/2.0/ resumptionToken"`
		} `xml:"http://www.openarchives.org/OAI/2.0/ ListRecords"`
	}
	var p Page
	if xml.Unmarshal(b, &msg) != nil {
		return p, library.Invalid
	}
	if len(msg.Errors) > 0 {
		if len(msg.Errors) != 1 || len(msg.Lists) != 0 {
			return p, library.Invalid
		}
		switch msg.Errors[0].Code {
		case "noRecordsMatch":
			if t.Query.Page == 0 {
				return p, nil
			}
		case "badResumptionToken":
			if t.Query.Page > 0 {
				p.Status, p.Warning = "partial", "resumption token invalid · restart the date window"
				return p, nil
			}
		}
		return p, library.Invalid
	}
	if len(msg.Lists) != 1 {
		return p, library.Invalid
	}
	list := msg.Lists[0]
	if len(list.Tokens) > 1 || len(list.Items) == 0 || len(list.Items) > 100 {
		return p, library.Invalid
	}
	for _, v := range list.Items {
		r, err := v.article()
		if err != nil {
			return Page{}, err
		}
		if r.Status == "deleted" {
			p.Warning = "deleted directory entry · no source retraction inferred"
		}
		p.Items = append(p.Items, r)
	}
	if len(list.Tokens) == 1 {
		token := list.Tokens[0]
		p.Next = token.Value
		if token.Expires != "" {
			if p.Next == "" || !oaDate(token.Expires, false) {
				return Page{}, library.Invalid
			}
			p.Expires = token.Expires
		}
		if token.Cursor != nil {
			cursor, ok := countValue(*token.Cursor)
			if !ok || (cursor == 0) != (t.Query.Page == 0) {
				return Page{}, library.Invalid
			}
			if token.Size != nil {
				size, ok := countValue(*token.Size)
				if !ok || size < cursor+len(list.Items) {
					return Page{}, library.Invalid
				}
				if (size > cursor+len(list.Items)) != (p.Next != "") {
					p.Status, p.Warning = "partial", "inconsistent directory page size"
				}
			}
		} else if token.Size != nil {
			if size, ok := countValue(*token.Size); !ok || size < len(list.Items) {
				return Page{}, library.Invalid
			}
		}
	}
	return p, nil
}
