// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func instituteControl(op string) bool { return op == "identify" || op == "sets" }

func instituteReady(checked map[string]bool, op string) bool {
	if op == "identify" {
		return true
	}
	if !checked["oai_demo/identify"] {
		return false
	}
	return op == "sets" || checked["oai_demo/sets"]
}

func instituteReceipt(t Template, c *library.Coverage, items []Record) {
	if instituteControl(t.Query.Op) {
		return
	}
	for _, r := range items {
		m := library.CatalogHeader{Identifier: r.ID, Datestamp: r.Updated, Deleted: r.Status == "deleted"}
		c.CatalogRecords = append(c.CatalogRecords, m)
		if m.Deleted || r.Repository == nil || r.Repository.Match == "" {
			c.Skipped++
		}
	}
}

func keepInstitution(m *library.Edition, r Record) {
	m.Work = "collection:" + r.ID
	m.Basis = "reported date"
	if m.Date == "" {
		m.Basis = "unknown"
	}
	m.Note = "Catalog entry · " + instituteSet
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = instituteName + " · " + instituteSet + " · " + r.ID
	m.Rights.Limits = "Authored pointer only · no document or abstract rights"
}

func institutionFields(o *library.Observation, t Template, m library.Edition, r Record) {
	prefix := t.Parameters.Get("verb") + "/record/"
	header := prefix + "header/"
	dc := prefix + "metadata/oai_dc:dc/dc:"
	info := r.Repository
	o.Basis = m.Basis
	add := func(label, value, raw, path, transform string) {
		if value == "" {
			return
		}
		o.Fields[label] = value
		o.Assertions[label] = library.Assertion{Normal: value, Raw: raw, Origin: o.ID, Path: path, Transform: mapper(t.Query.Provider) + " · " + transform, Confidence: "parsed fixture"}
	}
	add("title", r.Title, r.ID, header+"identifier", "generated catalog label")
	add("institution", instituteName, instituteName, "Identify/repositoryName", "verified fixture binding")
	add("set", instituteSet, instituteSet, header+"setSpec", "selected set only")
	add("oai_id", r.ID, r.ID, header+"identifier", "repository scoped")
	add("datestamp", r.Updated, r.Updated, header+"datestamp", "record change")
	add("deleted_record", instituteDeleted, instituteDeleted, "Identify/deletedRecord", "deletion policy")
	add("granularity", instituteGrain, instituteGrain, "Identify/granularity", "day")
	add("date", m.Date, r.Date, dc+"date", "reported date · role unspecified")
	add("language", m.Language, r.Language, dc+"language", "reported")
	add("reported_doi", info.DOI, info.DOI, dc+"identifier", "reported pointer only")
	if info.Handle != "" {
		add("link", m.Link, info.Handle, dc+"identifier", "reviewed handle shape")
	} else {
		add("link", m.Link, r.ID, header+"identifier", "synthetic path")
	}
	matchPath := dc + info.Match
	if info.Match == "identifier" {
		matchPath = header + "identifier"
	}
	add("local_match", info.Match, "", matchPath, "matching text discarded")
	o.Reason = "Record datestamp · local " + info.Match + " match"
}

// OAI page lengths need not equal the declared page cap. Compare the
// returned count with its predecessor, including a retained first page.
func instituteSequence(previous []library.Coverage, c *library.Coverage, items []Record) {
	if c.Status != "ok" || len(previous) == 0 {
		return
	}
	last := previous[len(previous)-1]
	if last.Total == nil || c.Total == nil || *last.Total != *c.Total {
		c.Status, c.Reason = "partial", "reported collection size changed between pages"
		return
	}
	for _, old := range previous {
		for _, h := range old.CatalogRecords {
			for _, r := range items {
				if h.Identifier == r.ID {
					c.Status, c.Reason = "partial", "repeated catalog header across pages"
					return
				}
			}
		}
	}
}
