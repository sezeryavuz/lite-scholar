// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A version identifier, its parent and a linked article have distinct roles.
// Keep named relationships as assertions. No file access follows from them.
type Deposit struct {
	State, Resource, Created, Registered, Published          string
	Parent, Concept, Access, DOIPath, StatePath, LicensePath string
	RawCreated, RawRegistered, RawUpdated                    string
	Relations                                                []DepositRelation
	Creators, Rights, Parents                                []string
	OtherIDs                                                 int
}

type DepositRelation struct {
	Kind string `json:"kind"`
	DOI  string `json:"doi"`
}

func (d *Deposit) clone() *Deposit {
	if d == nil {
		return nil
	}
	v := *d
	v.Relations = slices.Clone(v.Relations)
	v.Creators = slices.Clone(v.Creators)
	v.Rights = slices.Clone(v.Rights)
	v.Parents = slices.Clone(v.Parents)
	return &v
}

func factText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= limit && !strings.Contains(s, "@") && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Preserve author order. Do not copy identifiers, affiliations or contact fields.
func depositCreators(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	list := arr(value)
	if list == nil || len(list) > 256 {
		return nil, library.Invalid
	}
	var names []string
	for _, item := range list {
		entry := dict(item)
		name := str(entry["name"])
		if name == "" {
			name = strings.TrimSpace(str(entry["givenName"]) + " " + str(entry["familyName"]))
		}
		if !factText(name, 320) {
			return nil, library.Invalid
		}
		names = append(names, name)
	}
	return names, nil
}

func depositTime(raw any, publication bool) (string, error) {
	if raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok || !library.Date(s) || strings.HasPrefix(s, "0000") {
		return "", library.Invalid
	}
	if !publication {
		v, e := time.Parse(time.RFC3339Nano, s)
		if e != nil {
			return "", library.Invalid
		}
		s = v.UTC().Format(time.RFC3339Nano)
	}
	return s, nil
}

func (d *Deposit) relation(r *Record, kind, id, scheme string) error {
	if !factText(kind, 80) || len(id) > 512 || strings.TrimSpace(id) == "" || len(r.Related)+d.OtherIDs >= 64 {
		return library.Invalid
	}
	if !strings.EqualFold(scheme, "DOI") {
		d.OtherIDs++
		return nil
	}
	if !factText(id, 512) {
		return library.Invalid
	}
	doi := library.DOI(id)
	if doi == "" || doi == library.DOI(r.DOI) {
		return library.Conflict
	}
	// Match version and citation roles without flattening their direction.
	switch strings.ToLower(kind) {
	case "isversionof":
		if !slices.Contains(d.Parents, doi) {
			d.Parents = append(d.Parents, doi)
		}
	case "hasversion", "isnewversionof", "ispreviousversionof", "issupplementto", "issupplementedby",
		"references", "isreferencedby", "cites", "iscitedby", "haspart", "ispartof", "issourceof", "isderivedfrom",
		"isdescribedby", "describes", "isidenticalto", "isdocumentedby", "documents", "iscompiledby", "compiles",
		"isvariantformof", "isoriginalformof", "isrequiredby", "requires", "ispublishedin",
		"iscontinuedby", "continues", "isreviewedby", "reviews", "other", "iscollectedby", "collects", "isobsoletedby", "obsoletes":
	default:
		d.OtherIDs++
		return nil
	}
	label := kind + ":" + id
	if !slices.Contains(r.Related, label) {
		r.Related = append(r.Related, label)
		d.Relations = append(d.Relations, DepositRelation{Kind: kind, DOI: id})
	}
	return nil
}

func prepareDeposit(r *Record) error {
	d := r.Deposit
	if !factText(r.Title, 4096) || r.Version != "" && !factText(r.Version, 256) || r.DOI != "" && (!factText(r.DOI, 512) || library.DOI(r.DOI) == "") || r.Language != "" && !factText(r.Language, 35) ||
		r.Link != "" && !library.SafeLink(r.Link) || len(library.JSON(d)) > 64<<10 {
		return library.Invalid
	}
	r.License = strings.Join(d.Rights, " · ")
	return nil
}

func keepDeposit(m *library.Edition, r Record) {
	d := r.Deposit
	m.Work = m.Source + ":" + r.ID
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = strings.Join(d.Creators, " · ")
	m.Rights.Limits = "Authored metadata only · no file permission"
	m.Basis = "publication"
	// Only these authored versions share a reviewed relationship. Keep the
	// deposited version, the concept and cited articles independently keyed.
	if m.Source == "datacite" && slices.Contains([]string{"10.0000/sensor.2", "10.0000/sensor.3"}, r.ID) &&
		slices.Equal(d.Parents, []string{"10.0000/sensor"}) {
		m.Work = "sim-sensor-series"
	}
	if m.Source == "zenodo" && slices.Contains([]string{"321", "322"}, r.ID) && d.Parent == "320" && d.Concept == "10.0000/plot-dataset" {
		m.Work = "sim-plot-data"
	}
	m.Link = "https://example.org/" + m.Source + "/" + r.ID
	m.Note = d.Resource + " · " + d.State + " · metadata only"
	if len(d.Parents) > 0 {
		m.Note += " · Version of " + strings.Join(d.Parents, ", ")
	}
	if d.Parent != "" {
		m.Note += " · Parent record " + d.Parent
	}
	csl := obj{"id": m.Source + ":" + r.ID, "title": m.Title, "URL": m.Link, "type": map[string]string{"dataset": "dataset", "software": "software", "article": "article-journal", "preprint": "article", "report": "report"}[r.Type]}
	for k, v := range map[string]string{"DOI": r.DOI, "version": r.Version, "language": r.Language} {
		if v != "" {
			csl[k] = v
		}
	}
	if r.Date != "" {
		csl["issued"] = obj{"raw": r.Date}
	}
	if len(d.Creators) > 0 {
		authors := make([]obj, 0, len(d.Creators))
		for _, name := range d.Creators {
			authors = append(authors, obj{"literal": name})
		}
		csl["author"] = authors
	}
	m.CSL = library.JSON(csl)
}

func (d *Deposit) timestamps(a obj) error {
	d.RawCreated, d.RawRegistered, d.RawUpdated = str(a["created"]), str(a["registered"]), str(a["updated"])
	var e error
	d.Created, e = depositTime(a["created"], false)
	if e != nil {
		return e
	}
	d.Registered, e = depositTime(a["registered"], false)
	return e
}

func depositFields(o *library.Observation, q Query, item Record) {
	d := item.Deposit
	if q.Clock != "" {
		o.Variant += "/" + q.Clock
		o.Basis = q.Clock
	}
	for k, v := range map[string]string{"doi": item.DOI, "resource_type": d.Resource, "publication": d.Published, "created": d.Created, "registered": d.Registered, "updated": item.Updated, "state": d.State, "access": d.Access, "version_of": strings.Join(d.Parents, ", "), "concept_doi": d.Concept, "parent_record": d.Parent, "creators": strings.Join(d.Creators, " · ")} {
		if v != "" {
			o.Fields[k] = v
		}
	}
	if len(d.Relations) > 0 {
		o.Fields["relationships"] = string(library.JSON(d.Relations))
	}
	if d.OtherIDs > 0 {
		o.Fields["omitted_identifiers"] = strconv.Itoa(d.OtherIDs)
	}
}

func depositAssertion(a *library.Assertion, k string, q Query, item Record) {
	d := item.Deposit
	root := "/data/"
	paths := map[string]string{"title": "attributes/titles/0/title", "doi": "attributes/doi", "resource_type": "attributes/types/resourceTypeGeneral", "date": "attributes/publicationYear", "publication": "attributes/published", "version": "attributes/version", "link": "id", "state": "attributes/state", "language": "attributes/language", "license": "attributes/rightsList", "creators": "attributes/creators", "created": "attributes/created", "registered": "attributes/registered", "updated": "attributes/updated", "related": "attributes/relatedIdentifiers"}
	if q.Provider == "zenodo" {
		root = "/hits/hits/"
		if q.Op == "resolve" {
			root = "/"
		}
		paths = map[string]string{"title": "metadata/title", "doi": d.DOIPath, "resource_type": "metadata/resource_type/type", "date": "metadata/publication_date", "publication": "metadata/publication_date", "version": "metadata/version", "link": "id", "state": d.StatePath, "language": "metadata/language", "license": d.LicensePath, "creators": "metadata/creators", "created": "created", "updated": "updated", "related": "metadata/related_identifiers", "access": "metadata/access_right", "concept_doi": "conceptdoi", "parent_record": "conceptrecid"}
	}
	switch k {
	case "link":
		a.Raw = item.ID
		a.Transform += " · synthetic link"
	case "created":
		a.Raw = d.RawCreated
	case "registered":
		a.Raw = d.RawRegistered
	case "updated":
		a.Raw = d.RawUpdated
	case "state":
		if d.StatePath == "is_published" {
			a.Raw = "true"
		}
	case "version_of", "relationships", "omitted_identifiers":
		a.Path = root + paths["related"]
		a.Transform += " · selected DOI roles"
		if k == "omitted_identifiers" {
			a.Raw = ""
			a.Omission = "unsupported identifier or relationship"
		}
	}
	if path := paths[k]; path != "" {
		a.Path = root + path
	}
}

// A refresh revisits the exact pinned version without broadening a retry.
// Schedules disclose only the bounded searches, with their own calendar.
func (sc Scenario) depositPlan(id string) []Template {
	var out []Template
	refresh := sc.Base != "" && (!sc.Resume || sc.rechecks[id])
	if refresh && !sc.Scheduled {
		key := map[string]string{"datacite": "10.0000/sensor.2", "zenodo": "321"}[id]
		out = append(out, mustTemplate(Query{Provider: id, Op: "resolve", ID: key}))
	}
	q := Query{Op: "search", Provider: id, Tag: "dataset", Language: "en", Terms: "noon sensor", Clock: "publication", From: "2024-01-01", To: "2026-12-31"}
	if id == "zenodo" {
		q.Terms = "shade canopy temperature"
		q.From, q.To = "2026-11-14", "2026-12-13"
	}
	add := func(q Query) {
		out = append(out, mustTemplate(q))
		if sc.Bilingual {
			q.Terms, q.Language = "gölgeleme yaprak sıcaklığı", "tr"
			out = append(out, mustTemplate(q))
		}
	}
	if !refresh || id == "zenodo" {
		add(q)
	}
	if refresh {
		q.Clock, q.From, q.To = "updated", "2026-11-14", "2026-12-13"
		add(q)
	}
	return out
}
