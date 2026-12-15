// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Compact work identity excludes abstracts, copies, affiliations in the
// retained projection and citation graphs. A DOI must match the work itself.
const openAlexSelection = "id,doi,ids,display_name,type,publication_year,publication_date,publication_date_precision,language,is_retracted,is_pulled,authorships"

// A validated selector must affect either the request or its local checks.
// Language labels identify reviewed variants. They do not restrict records.
func worksRequest(t *Template) error {
	q := t.Query
	put := t.Parameters.Set
	if q.Op != "search" {
		if q.Provider == "openalex" && q.Op == "resolve" && q.Tag == "citation" {
			if library.DOI(q.ID) == "" {
				return library.Invalid
			}
			put("select", openAlexSelection)
			t.Loss = "work DOI only · no copy, license, graph or file check"
			q.Tag = ""
		}
		if q.Terms != "" || q.Language != "" || q.From != "" || q.To != "" || q.Tag != "" || q.Cursor != "" || q.Page > 0 && q.Op != "incoming" {
			return library.Invalid
		}
		if q.Provider == "openalex" {
			if q.Op == "incoming" {
				if !work.MatchString(q.ID) {
					return library.Invalid
				}
				put("filter", "cites:"+q.ID)
				put("per_page", "10")
				put("page", strconv.Itoa(q.Page+1))
				return nil
			}
			if work.MatchString(q.ID) {
				t.Path += "/" + q.ID
				return nil
			}
			if q.Op != "resolve" && q.Op != "locate" {
				return library.Invalid
			}
		}
		key := library.DOI(q.ID)
		if key == "" {
			return library.Invalid
		}
		if q.Provider == "openalex" {
			t.Path += "/https://doi.org/" + key
		} else {
			t.Path += "/" + key
		}
		return nil
	}
	if q.ID != "" || q.Language != "" && q.Language != "en" && q.Language != "tr" || !feedPlain(q.Terms, 512) {
		return library.Invalid
	}
	if q.Provider == "openalex" {
		switch q.Tag {
		case "":
			put("search", q.Terms)
			t.Loss = "may match keywords or a full-text mention · inspect the edition"
		case "topic":
			put("search", q.Terms)
			put("select", openAlexSelection)
			t.Loss = "ten metadata records per page · matches may occur outside the title · no copy or graph check"
		case "title_abstract":
			put("search.title_and_abstract", q.Terms)
			t.Loss = "title and abstract only · confirm an abstract is available"
		default:
			return library.Invalid
		}
		put("per_page", strconv.Itoa(pageSize(q)))
		put("page", strconv.Itoa(q.Page+1))
		if q.From != "" {
			put("filter", "from_publication_date:"+q.From+",to_publication_date:"+q.To)
		}
		return nil
	}
	if q.Page == 0 && q.Cursor != "" {
		return library.Invalid
	}
	switch q.Tag {
	case "":
		put("query.bibliographic", q.Terms)
		t.Loss = "bibliographic approximation · review Boolean and field loss"
	case "topic":
		if q.Clock == "index" {
			return library.Invalid
		}
		put("query.bibliographic", q.Terms)
		put("select", "DOI,title,type,issued,author,container-title,update-to,updated-by")
		put("sort", "score")
		put("order", "desc")
		t.Loss = "journal articles only · ten citations by provider score · terms can match separately · language and full references not requested"
	case "title":
		put("query.title", q.Terms)
		t.Loss = "title words only · review phrase and Boolean loss"
	default:
		return library.Invalid
	}
	put("rows", strconv.Itoa(pageSize(q)))
	if q.From != "" {
		if q.Clock == "index" {
			put("filter", "from-index-date:"+q.From+",until-index-date:"+q.To)
		} else {
			put("filter", "from-pub-date:"+q.From+",until-pub-date:"+q.To)
		}
	}
	if q.Tag == "topic" {
		filter := "type:journal-article"
		if v := t.Parameters.Get("filter"); v != "" {
			filter += "," + v
		}
		put("filter", filter)
	}
	if q.Cursor != "" {
		put("cursor", q.Cursor)
	} else {
		put("cursor", "*")
	}
	return nil
}

var recordLanguage = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8}){0,3}$`)

func bibText(value any, limit int) (string, error) {
	if value == nil {
		return "", nil
	}
	raw, ok := value.(string)
	if !ok || !feedPlain(raw, limit) || !factText(raw, limit) {
		return "", library.Invalid
	}
	return raw, nil
}

func bibList(v any, limit int) ([]any, error) {
	if v == nil {
		return nil, nil
	}
	entries := arr(v)
	if entries == nil || len(entries) > limit {
		return nil, library.Invalid
	}
	return entries, nil
}

func bibLanguage(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	raw, ok := v.(string)
	if !ok || !recordLanguage.MatchString(raw) {
		return "", library.Invalid
	}
	return raw, nil
}
func bibDOI(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok || len(s) > 512 || library.DOI(s) == "" {
		return "", library.Invalid
	}
	return s, nil
}
func measuredInt(v any) (int, bool) {
	if _, ok := v.(json.Number); !ok {
		return 0, false
	}
	return countValue(v)
}
func bibBool(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	b, ok := v.(bool)
	if !ok {
		return "", library.Invalid
	}
	return strconv.FormatBool(b), nil
}

// A partial publication date can overlap a requested window. An index date
// cannot be substituted for the publication date.
func publicationOverlap(q Query, when string) bool {
	if q.From == "" || q.Clock == "index" || when == "" {
		return true
	}
	n := min(len(when), 10)
	return when[:n] >= q.From[:n] && when[:n] <= q.To[:n]
}

func bibSafeLink(v any) string {
	if link, ok := v.(string); ok && library.SafeLink(link) {
		return link
	}
	return ""
}

func bibJoin(vals []string) string { return strings.Join(vals, " · ") }
