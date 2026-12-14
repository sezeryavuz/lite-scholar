// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var nationalLanguages = map[string]string{"tr": "TUR", "en": "ENG", "de": "GER", "fr": "FRE", "ar": "ARA", "ru": "RUS", "it": "ITA", "es": "SPA", "ku": "KUR", "az": "AZE", "kk": "KAZ", "und": "OTH"}
var nationalTypes = []string{"RESEARCH", "COMPILATION", "FACT_PRESENTATION", "OTHER", "BOOK_PRESENTATION", "CORRECTION", "EDITORIAL", "LETTER", "LETTER_TO_EDITOR", "MEETING_SUMMARY", "REPORT", "SHORT_REPORT", "TRANSLATION", "RETRACTED", "NOTE"}

// The language of a search expression is independent of a restriction on
// the publication language. A translated title may point to the same paper.
func nationalRequest(t *Template) error {
	q := t.Query
	put := t.Parameters.Set
	if q.Op == "resolve" {
		doi := library.DOI(q.ID)
		if doi == "" || q.Terms != "" || q.Tag != "" || q.From != "" || q.RecordLanguage != "" || q.Language != "" {
			return library.Invalid
		}
		t.Path = "/api/public/yayin/doi/"
		put("doi", doi)
		return nil
	}
	if q.ID != "" || q.Tag != "" && !slices.Contains(nationalTypes, q.Tag) {
		return library.Invalid
	}
	put("q", q.Terms)
	put("order", "relevance-DESC")
	put("page", strconv.Itoa(q.Page+1))
	put("limit", strconv.Itoa(pageSize(q)))
	if q.Tag != "" {
		put("facet-publicationType", q.Tag)
	}
	if q.RecordLanguage != "" {
		code := nationalLanguages[q.RecordLanguage]
		if code == "" {
			return library.Invalid
		}
		put("facet-publicationLanguage", code)
	}
	t.Loss = "year precision · review full dates locally"
	if q.From != "" {
		first, _ := strconv.Atoi(q.From[:4])
		last, _ := strconv.Atoi(q.To[:4])
		if first < 1 || last-first > 11 {
			return library.Invalid
		}
		for year := first; year <= last; year++ {
			t.Parameters.Add("facet-publication_year", fmt.Sprintf("%04d", year))
		}
		if q.From[4:] != "-01-01" || q.To[4:] != "-12-31" {
			t.Loss = "whole publication years · boundary records need date review"
		}
	}
	return nil
}

func nationalLanguage(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	if nationalLanguages[raw] != "" {
		return raw, true
	}
	for k, v := range nationalLanguages {
		if raw == v {
			return k, true
		}
	}
	return "", false
}

// A deliberately small synthetic response contract. Keep links derived
// from publication codes, never redirects, abstracts or document URLs.
func nationalPublication(q Query, a obj) (Record, error) {
	var x struct {
		Title, Language, PublicationType, DOI string
		OtherTitles                           []string
	}
	id, year := str(a["id"]), str(a["year"])
	fields := obj{"title": a["title"], "language": a["language"], "publicationType": a["publicationType"], "doi": a["doi"], "otherTitles": a["otherTitles"]}
	if !number.MatchString(id) || library.Decode(library.JSON(fields), &x) != nil || strings.TrimSpace(x.Title) == "" || len(x.Title) > 4096 ||
		strings.IndexFunc(x.Title, unicode.IsControl) >= 0 || len(x.OtherTitles) > 12 || x.PublicationType != "" && !slices.Contains(nationalTypes, x.PublicationType) {
		return Record{}, library.Invalid
	}
	for _, title := range x.OtherTitles {
		if strings.TrimSpace(title) == "" || len(title) > 4096 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return Record{}, library.Invalid
		}
	}
	if raw, ok := a["year"]; ok && raw != nil && (len(year) != 4 || year == "0000" || !library.Date(year)) {
		return Record{}, library.Invalid
	}
	lang, ok := nationalLanguage(x.Language)
	if !ok || x.DOI != "" && library.DOI(x.DOI) == "" {
		return Record{}, library.Invalid
	}
	if q.RecordLanguage != "" && lang != q.RecordLanguage || q.Tag != "" && q.Tag != x.PublicationType ||
		q.From != "" && (len(q.From) != 10 || len(q.To) != 10 || year < q.From[:4] || year > q.To[:4]) ||
		q.Op == "resolve" && library.DOI(x.DOI) != library.DOI(q.ID) {
		return Record{}, library.Conflict
	}
	r := Record{ID: id, Title: x.Title, Language: lang, Date: year, DOI: x.DOI, OtherTitles: x.OtherTitles, Type: "article", Link: "https://search.trdizin.gov.tr/tr/yayin/detay/" + id, Index: &NationalIndex{Kind: x.PublicationType, Language: x.Language}}
	switch x.PublicationType {
	case "RETRACTED":
		r.Status = "retraction"
	case "CORRECTION":
		r.Type = "notice"
	}
	return r, nil
}

type NationalIndex struct{ Kind, Language string }

func nationalPage(q Query, m obj) (Page, error) {
	var p Page
	if m["error"] != nil || m["errors"] != nil {
		return p, library.Invalid
	}
	if q.Op == "resolve" {
		if m["items"] != nil {
			return p, library.Conflict
		}
		r, e := nationalPublication(q, m)
		if e != nil {
			return p, e
		}
		p.Items = []Record{r}
		return p, nil
	}
	rows := arr(m["items"])
	if rows == nil || len(rows) > pageSize(q) || !expectedCount(m, "page", q.Page+1) || !expectedCount(m, "limit", pageSize(q)) {
		return Page{}, library.Invalid
	}
	if e := pageDetails(&p, q, m, len(rows)); e != nil {
		return Page{}, e
	}
	if p.Total == nil || m["page"] == nil {
		p.Status, p.Warning = "partial", "missing TR Dizin count or page"
	}
	for _, v := range rows {
		r, e := nationalPublication(q, dict(v))
		if e != nil {
			return Page{}, e
		}
		p.Items = append(p.Items, r)
	}
	return p, nil
}

func nationalObservation(o *library.Observation, item Record) {
	o.Basis = "publication year"
	o.Fields["doi"] = item.DOI
	o.Fields["other_titles"] = strings.Join(item.OtherTitles, " · ")
	o.Fields["publication_type"] = item.Index.Kind
	o.Fields["publication_id"] = item.ID
	o.Fields["year"] = item.Date
}

func nationalAssertion(a *library.Assertion, k string, q Query, item Record) {
	prefix := "/items/"
	if q.Op == "resolve" {
		prefix = "/"
	}
	if key := map[string]string{"doi": "doi", "date": "year", "year": "year", "publication_id": "id", "other_titles": "otherTitles", "publication_type": "publicationType", "link": "id", "status": "publicationType", "language": "language", "title": "title"}[k]; key != "" {
		a.Path = prefix + key
	}
	switch k {
	case "language":
		a.Raw = item.Index.Language
	case "link":
		a.Raw = item.ID
		a.Transform += " · synthetic link"
	case "status":
		a.Raw = item.Index.Kind
	}
}
