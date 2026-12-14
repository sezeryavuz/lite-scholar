// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strconv"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func zenodoRequest(t *Template) error {
	q := t.Query
	if q.Op == "resolve" {
		if !number.MatchString(q.ID) || q.Terms != "" || q.Tag != "" || q.From != "" || q.Language != "" {
			return library.Invalid
		}
		t.Path += "/" + q.ID
		return nil
	}
	if q.ID != "" || q.Tag != "" && q.Tag != "dataset" && q.Tag != "software" {
		return library.Invalid
	}
	query := q.Terms
	if q.Tag != "" {
		query = "(" + query + ") AND resource_type.type:" + q.Tag
	}
	if q.From != "" {
		field := "publication_date"
		if q.Clock == "updated" {
			field = "updated"
		}
		query = "(" + query + ") AND " + field + ":[" + q.From + " TO " + q.To + "]"
	}
	put := t.Parameters.Set
	put("q", query)
	put("all_versions", "true")
	put("sort", "-mostrecent")
	put("size", strconv.Itoa(pageSize(q)))
	put("page", strconv.Itoa(q.Page+1))
	t.Loss = "published open metadata only · guest eligibility unverified · no files"
	return nil
}

// Accept the reviewed public shape only. An open access label on a draft
// cannot substitute for affirmative publication. Do not copy contact
// fields, descriptions, distribution links or file metadata.
func zenodoRecord(q Query, a obj) (Record, error) {
	v := dict(a["metadata"])
	d := &Deposit{Access: str(v["access_right"]), State: "published", Parent: str(a["conceptrecid"]), Concept: str(a["conceptdoi"]), Resource: str(dict(v["resource_type"])["type"])}
	for _, k := range []string{"status", "is_published", "submitted"} {
		if raw, exists := a[k]; exists {
			if k == "status" && raw != "published" || k != "status" && raw != true {
				return Record{}, library.Denied
			}
			if k != "submitted" && d.StatePath == "" {
				d.StatePath = k
			}
		}
	}
	if d.StatePath == "" || d.Access != "open" || v["embargo_date"] != nil || a["deleted"] != nil && a["deleted"] != false || a["draft"] != nil && a["draft"] != false {
		return Record{}, library.Denied
	}
	if a["access"] != nil {
		access := dict(a["access"])
		if access["record"] != "public" || access["files"] != "public" || access["embargo"] != nil && dict(access["embargo"])["active"] != false {
			return Record{}, library.Denied
		}
	}
	kind := map[string]string{"dataset": "dataset", "software": "software", "publication": "article", "report": "report"}[d.Resource]
	if kind == "" || q.Tag != "" && kind != q.Tag {
		return Record{}, library.Conflict
	}
	r := Record{ID: str(a["id"]), Title: str(v["title"]), Type: kind, Version: str(v["version"]), Language: str(v["language"]), Deposit: d}
	if !number.MatchString(r.ID) || a["conceptrecid"] != nil && (!number.MatchString(d.Parent) || d.Parent == r.ID) {
		return Record{}, library.Invalid
	}
	if a["conceptdoi"] != nil && (!factText(d.Concept, 512) || library.DOI(d.Concept) == "") {
		return Record{}, library.Invalid
	}
	for _, key := range []string{"language", "version"} {
		if v[key] != nil && str(v[key]) == "" {
			return Record{}, library.Invalid
		}
	}
	for i, value := range []any{a["doi"], v["doi"], dict(dict(a["pids"])["doi"])["identifier"]} {
		if value == nil {
			continue
		}
		doi := str(value)
		if library.DOI(doi) == "" || library.DOI(doi) == library.DOI(d.Concept) || r.DOI != "" && library.DOI(r.DOI) != library.DOI(doi) {
			return Record{}, library.Conflict
		}
		if r.DOI == "" {
			r.DOI = doi
			d.DOIPath = []string{"doi", "metadata/doi", "pids/doi/identifier"}[i]
		}
	}
	if v["license"] != nil {
		label := str(v["license"])
		d.LicensePath = "metadata/license"
		if label == "" {
			label = str(dict(v["license"])["id"])
			d.LicensePath += "/id"
		}
		if !factText(label, 256) {
			return Record{}, library.Invalid
		}
		d.Rights = []string{label}
	}
	var e error
	if d.Published, e = depositTime(v["publication_date"], true); e != nil || len(d.Published) != 10 {
		return Record{}, library.Invalid
	}
	r.Date = d.Published
	if q.From != "" && q.Clock != "updated" && (r.Date < q.From || r.Date > q.To) {
		return Record{}, library.Conflict
	}
	if e = d.timestamps(obj{"created": a["created"], "updated": a["updated"]}); e != nil {
		return Record{}, e
	}
	if r.Updated, e = depositTime(a["updated"], false); e != nil {
		return Record{}, e
	}
	if d.Creators, e = depositCreators(v["creators"]); e != nil {
		return Record{}, e
	}
	if entries := arr(v["related_identifiers"]); len(entries) > 64 || entries == nil && v["related_identifiers"] != nil {
		return Record{}, library.Invalid
	}
	for _, value := range arr(v["related_identifiers"]) {
		entry := dict(value)
		if e = d.relation(&r, str(entry["relation"]), str(entry["identifier"]), str(entry["scheme"])); e != nil {
			return Record{}, e
		}
	}
	if e = prepareDeposit(&r); e != nil {
		return Record{}, e
	}
	return r, nil
}
