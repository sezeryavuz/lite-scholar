// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Anonymous DOI reads cover Findable records. Deposited rights describe a
// resource and cannot expand the reader's local grant for a file.
func dataCiteRequest(t *Template) error {
	q := t.Query
	if q.Op == "resolve" {
		key := library.DOI(q.ID)
		if key == "" || !factText(key, 256) || q.Terms != "" || q.Tag != "" || q.From != "" || q.Language != "" || q.Cursor != "" {
			return library.Invalid
		}
		t.Path += "/" + key
		return nil
	}
	if q.ID != "" || q.Tag != "" && q.Tag != "dataset" && q.Tag != "software" {
		return library.Invalid
	}
	put := t.Parameters.Set
	query := q.Terms
	t.Loss = "Findable DOI metadata only · no file access"
	if q.From != "" {
		if q.Clock == "updated" {
			query = "(" + query + ") AND updated:[" + q.From + " TO " + q.To + "]"
		} else {
			query = "(" + query + ") AND publicationYear:[" + q.From[:4] + " TO " + q.To[:4] + "]"
			t.Loss += " · publication years only, review boundary days"
		}
	}
	if q.Tag != "" {
		put("resource-type-id", q.Tag)
	}
	put("query", query)
	put("sort", "-updated")
	put("page[size]", strconv.Itoa(pageSize(q)))
	if q.Cursor != "" {
		if !safeToken(q.Cursor) || q.Page == 0 && q.Cursor != "1" || q.Page != 0 && q.Cursor == "1" {
			return library.Invalid
		}
		put("page[cursor]", q.Cursor)
	} else {
		put("page[number]", strconv.Itoa(q.Page+1))
	}
	return nil
}

// If an operator chose cursor mode, take only the token from a matching
// query. Numbered pages are reconstructed from totals and local limits.
func dataCiteCursor(q Query, raw string) (string, error) {
	current, e := Translate(q)
	if e != nil || q.Cursor == "" || len(raw) > 8192 {
		return "", library.Invalid
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != current.Host || u.User != nil || u.Opaque != "" || u.EscapedPath() != current.Path || u.Fragment != "" || strings.Contains(raw, "#") {
		return "", library.Denied
	}
	args, e := url.ParseQuery(u.RawQuery)
	key := "page[cursor]"
	next := args.Get(key)
	if e != nil || len(args[key]) != 1 || !safeToken(next) || next == "1" || next == q.Cursor {
		return "", library.Invalid
	}
	current.Parameters.Set(key, next)
	if args.Encode() != current.Parameters.Encode() {
		return "", library.Conflict
	}
	return next, nil
}

func dataCiteRecord(q Query, a obj) (Record, error) {
	v := dict(a["attributes"])
	if a["type"] != "dois" || v["state"] != "findable" {
		return Record{}, library.Denied
	}
	id, doi := str(a["id"]), str(v["doi"])
	if !factText(id, 256) || library.DOI(id) == "" || library.DOI(id) != library.DOI(doi) {
		return Record{}, library.Conflict
	}
	d := &Deposit{State: "findable", Resource: str(dict(v["types"])["resourceTypeGeneral"])}
	kind := map[string]string{"Dataset": "dataset", "Software": "software", "JournalArticle": "article", "Preprint": "preprint", "Report": "report"}[d.Resource]
	if kind == "" || q.Tag != "" && kind != q.Tag {
		return Record{}, library.Conflict
	}
	r := Record{ID: library.DOI(id), DOI: doi, Title: str(dict(first(v["titles"]))["title"]), Type: kind, Version: str(v["version"]), Date: str(v["publicationYear"]), Link: str(v["url"]), Language: str(v["language"]), Deposit: d}
	if len(r.Date) != 4 || !library.Date(r.Date) || r.Date == "0000" || q.From != "" && q.Clock != "updated" && (r.Date < q.From[:4] || r.Date > q.To[:4]) {
		return Record{}, library.Invalid
	}
	for _, k := range []string{"url", "language", "version"} {
		if v[k] != nil && str(v[k]) == "" {
			return Record{}, library.Invalid
		}
	}
	var e error
	if d.Published, e = depositTime(v["published"], true); e != nil {
		return Record{}, e
	}
	if e = d.timestamps(v); e != nil {
		return Record{}, e
	}
	if r.Updated, e = depositTime(v["updated"], false); e != nil {
		return Record{}, e
	}
	if d.Creators, e = depositCreators(v["creators"]); e != nil {
		return Record{}, e
	}
	if entries := arr(v["rightsList"]); len(entries) > 32 || entries == nil && v["rightsList"] != nil {
		return Record{}, library.Invalid
	}
	for _, value := range arr(v["rightsList"]) {
		entry := dict(value)
		name := str(entry["rightsIdentifier"])
		if name == "" {
			name = str(entry["rights"])
		}
		if !factText(name, 512) {
			return Record{}, library.Invalid
		}
		d.Rights = append(d.Rights, name)
	}
	if entries := arr(v["relatedIdentifiers"]); len(entries) > 64 || entries == nil && v["relatedIdentifiers"] != nil {
		return Record{}, library.Invalid
	}
	for _, value := range arr(v["relatedIdentifiers"]) {
		entry := dict(value)
		if e = d.relation(&r, str(entry["relationType"]), str(entry["relatedIdentifier"]), str(entry["relatedIdentifierType"])); e != nil {
			return Record{}, e
		}
	}
	if e = prepareDeposit(&r); e != nil {
		return Record{}, e
	}
	return r, nil
}
