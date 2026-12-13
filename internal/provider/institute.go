// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	instituteHost    = "archive.example.org"
	instituteName    = "Example Field Institute"
	instituteBase    = "https://" + instituteHost + "/oai"
	instituteSet     = "field:canopy"
	instituteKey     = "oai:" + instituteHost + ":"
	instituteRecord  = instituteKey + "701"
	instituteFilter  = "shade OR gölge"
	instituteCursor  = "field+2/"
	instituteDeleted = "persistent"
	instituteGrain   = "YYYY-MM-DD"
)

var instituteID = regexp.MustCompile(`^oai:archive[.]example[.]org:([1-9][0-9]{0,10})$`)

// Only the selected fictional collection has a declared deletion policy,
// granularity and access rule. Do not generalize to a new site or set.
func instituteRequest(t *Template) error {
	q := t.Query
	if t.Host != instituteHost || t.Path != "/oai" || q.Language != "" || q.Tag != "" || q.Op != "resolve" && q.ID != "" {
		return library.Denied
	}
	if q.Op != "pages" && (q.Page != 0 || q.Cursor != "" || q.Terms != "" || q.From != "" || q.To != "" || q.Clock != "") {
		return library.Invalid
	}
	put := t.Parameters.Set
	switch q.Op {
	case "identify":
		put("verb", "Identify")
		t.Loss = "check the selected repository, daily granularity and persistent deleted headers"
	case "sets":
		put("verb", "ListSets")
		t.Loss = "check one fixed collection · avoid other sets"
	case "resolve":
		if q.ID != instituteRecord {
			return library.Denied
		}
		put("verb", "GetRecord")
		put("identifier", q.ID)
		put("metadataPrefix", "oai_dc")
		t.Loss = "one named record · require matching repository, identifier and collection"
	case "pages":
		from, err := time.Parse(time.DateOnly, q.From)
		to, fail := time.Parse(time.DateOnly, q.To)
		if q.Terms != instituteFilter || q.Clock != "datestamp" || err != nil || fail != nil || q.From < "2025-01-01" || to.Before(from) || to.Sub(from) > 29*24*time.Hour {
			return library.Invalid
		}
		put("verb", "ListRecords")
		if q.Page > 0 {
			// The only issued token in this corpus is opaque and short lived.
			if q.Page != 1 || q.Cursor != instituteCursor {
				return library.Denied
			}
			put("resumptionToken", q.Cursor)
		} else {
			if q.Cursor != "" {
				return library.Invalid
			}
			put("set", instituteSet)
			put("metadataPrefix", "oai_dc")
			put("from", q.From)
			put("until", q.To)
		}
		t.Loss = "inclusive record datestamps · check titles and subjects locally · no abstract or document access"
	default:
		return library.Invalid
	}
	return nil
}

func instituteTemplates(sc Scenario) ([]Template, error) {
	records := Query{Op: "pages", Terms: instituteFilter, Clock: "datestamp", From: "2026-12-01", To: "2026-12-10"}
	switch sc.Collection {
	case "record":
		if sc.PageGap == "oai_demo" {
			return nil, library.Invalid
		}
		records = Query{Op: "resolve", ID: instituteRecord}
	case "":
	default:
		return nil, library.Invalid
	}
	var out []Template
	for _, q := range []Query{{Op: "identify"}, {Op: "sets"}, records} {
		q.Provider = "oai_demo"
		t, e := Translate(q)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, nil
}

type RepositoryRecord struct {
	Match  string
	DOI    string
	Handle string
}

func (v oaRecord) institutional(q Query, response string) (Record, error) {
	var r Record
	if len(v.Headers) != 1 {
		return r, library.Invalid
	}
	h := v.Headers[0]
	if len(h.Keys) != 1 || len(h.Dates) != 1 || len(h.Sets) != 1 || h.Sets[0] != instituteSet {
		return r, library.Conflict
	}
	key := instituteID.FindStringSubmatch(h.Keys[0])
	if len(key) != 2 || q.Op == "resolve" && h.Keys[0] != q.ID {
		return r, library.Conflict
	}
	date := h.Dates[0]
	if len(date) != 10 || !oaDate(date, true) || date < "2025-01-01" || date > response[:10] || q.Op == "pages" && (date < q.From || date > q.To) {
		return r, library.Conflict
	}
	r.ID, r.Updated = h.Keys[0], date
	if h.Status == "deleted" && len(v.Metadata) == 0 {
		r.Status = "deleted"
		return r, nil
	}
	if h.Status != "" || len(v.Metadata) != 1 || len(v.Metadata[0].DC) != 1 {
		return r, library.Invalid
	}
	dc := v.Metadata[0].DC[0]
	if len(dc.Titles) < 1 || len(dc.Titles) > 8 || len(dc.Subjects) > 32 || len(dc.Language) > 1 || len(dc.Date) > 1 || len(dc.IDs) > 8 {
		return r, library.Invalid
	}
	info := new(RepositoryRecord)
	// Match transient fields, retaining only which field matched.
	for _, fields := range [][]string{dc.Titles, dc.Subjects} {
		for _, text := range fields {
			if !feedPlain(text, 1024) || strings.TrimSpace(text) == "" {
				return r, library.Invalid
			}
		}
	}
	match := func(text string) bool {
		value := strings.ToLower(text)
		return strings.Contains(value, "shade") || strings.Contains(value, "gölge")
	}
	switch {
	case q.Op == "resolve":
		info.Match = "identifier"
	case slices.ContainsFunc(dc.Titles, match):
		info.Match = "title"
	case slices.ContainsFunc(dc.Subjects, match):
		info.Match = "subject"
	}
	if len(dc.Date) > 0 {
		if !library.Date(dc.Date[0]) || dc.Date[0] == "" {
			return r, library.Invalid
		}
		r.Date = dc.Date[0]
	}
	if len(dc.Language) > 0 {
		if !feedLanguage.MatchString(dc.Language[0]) {
			return r, library.Invalid
		}
		r.Language = dc.Language[0]
	}
	for _, id := range dc.IDs {
		switch {
		case id == "https://"+instituteHost+"/handle/0000/"+key[1]:
			if info.Handle != "" {
				return r, library.Conflict
			}
			info.Handle = id
		case strings.HasPrefix(id, "10.") || strings.HasPrefix(id, "https://doi.org/"):
			doi := library.DOI(id)
			if !productDOI.MatchString(doi) || info.DOI != "" && info.DOI != doi {
				return r, library.Conflict
			}
			info.DOI = doi
		case strings.HasPrefix(id, "https://"+instituteHost+"/handle/"):
			return r, library.Conflict
		}
	}
	r.Repository = info
	r.Title = instituteName + " · record " + key[1]
	r.Link = "https://" + instituteHost + "/records/" + key[1]
	if info.Handle != "" {
		r.Link = info.Handle
	}
	r.Type = "report"
	return r, nil
}
