// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type DOIUpdate struct {
	Direction string `json:"direction"`
	Affected  string `json:"affected"`
	Notice    string `json:"notice"`
	Type      string `json:"type"`
	Date      string `json:"date,omitempty"`
	Source    string `json:"source"`
}

type DOIResource struct {
	URL     string `json:"url"`
	Format  string `json:"media,omitempty"`
	Version string `json:"version,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	Start   string `json:"start,omitempty"`
}

type DOIDeposit struct {
	Publication, Online, Print, Issued, Posted, Created, Deposited string
	DatePath                                                       string
	Authors, Funders, ReferenceDOIs                                []string
	MissingReferences                                              int
	Journal, Publisher, Kind                                       string
	Notices                                                        []DOIUpdate
	Licenses, Links                                                []DOIResource
	OmittedLinks                                                   int
}

func (d *DOIDeposit) clone() *DOIDeposit {
	if d == nil {
		return nil
	}
	c := *d
	c.Authors = slices.Clone(d.Authors)
	c.Funders = slices.Clone(d.Funders)
	c.ReferenceDOIs = slices.Clone(d.ReferenceDOIs)
	c.Notices = slices.Clone(d.Notices)
	c.Licenses = slices.Clone(d.Licenses)
	c.Links = slices.Clone(d.Links)
	return &c
}

func crossrefPage(p *Page, q Query, m obj) (any, error) {
	if m["status"] != "ok" || dict(m["message"]) == nil {
		return nil, library.Invalid
	}
	msg := dict(m["message"])
	if q.Op != "search" {
		if value, exists := m["message-type"]; exists && value != "work" {
			return nil, library.Invalid
		}
		return []any{msg}, nil
	}
	if value, exists := m["message-type"]; exists && value != "work-list" {
		return nil, library.Invalid
	}
	n, ok := measuredInt(msg["total-results"])
	if !ok {
		return nil, library.Invalid
	}
	p.Total = &n
	if raw := msg["next-cursor"]; raw != nil {
		token, ok := raw.(string)
		if !ok || !safeToken(token) {
			return nil, library.Invalid
		}
		p.Next = token
	}
	rows := arr(msg["items"])
	if rows == nil || len(rows) > 50 {
		return nil, library.Invalid
	}
	if query := dict(msg["query"]); query != nil && query["start-index"] != nil {
		if _, ok := measuredInt(query["start-index"]); !ok {
			return nil, library.Invalid
		}
	}
	// A Crossref cursor may be returned on the last page too. A short
	// response alone cannot erase a larger declared count.
	if len(rows) < 50 && n <= q.Page*50+len(rows) {
		p.Next = ""
	}
	return rows, nil
}

// Keep precision. A supplied year never becomes a January publication.
func depositDateParts(raw any) (string, error) {
	if raw == nil {
		return "", nil
	}
	parts := arr(dict(raw)["date-parts"])
	if len(parts) != 1 {
		return "", library.Invalid
	}
	date := arr(parts[0])
	if len(date) < 1 || len(date) > 3 {
		return "", library.Invalid
	}
	var s string
	for i, v := range date {
		n, numeric := measuredInt(v)
		if !numeric || n < 1 || n > 9999 {
			return "", library.Invalid
		}
		if i == 0 {
			s = fmt.Sprintf("%04d", n)
		} else {
			s += fmt.Sprintf("-%02d", n)
		}
	}
	if !library.Date(s) {
		return "", library.Invalid
	}
	return s, nil
}

func crossrefStamp(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	a := dict(value)
	stamp, err := depositTime(a["date-time"], false)
	if err != nil || stamp == "" {
		return "", library.Invalid
	}
	if a["date-parts"] != nil {
		d, e := depositDateParts(value)
		if e != nil || !strings.HasPrefix(stamp, d) {
			return "", library.Conflict
		}
	}
	if a["timestamp"] != nil {
		n, ok := measuredInt(a["timestamp"])
		t, err := time.Parse(time.RFC3339Nano, stamp)
		if !ok || err != nil || int64(n)/1000 != t.Unix() {
			return "", library.Conflict
		}
	}
	return stamp, nil
}

func (d *DOIDeposit) dates(r *Record, a obj) error {
	for _, p := range []struct {
		key    string
		target *string
	}{
		{"published", &d.Publication}, {"published-online", &d.Online}, {"published-print", &d.Print}, {"issued", &d.Issued}, {"posted", &d.Posted},
	} {
		date, err := depositDateParts(a[p.key])
		if err != nil {
			return err
		}
		*p.target = date
		if r.Date == "" && date != "" {
			r.Date = date
			d.DatePath = p.key
		}
	}
	for _, p := range []struct {
		key    string
		target *string
	}{{"created", &d.Created}, {"deposited", &d.Deposited}, {"indexed", &r.Updated}} {
		stamp, err := crossrefStamp(a[p.key])
		if err != nil {
			return err
		}
		*p.target = stamp
	}
	return nil
}

func crossrefTitles(v any) ([]string, error) {
	list, err := bibList(v, 32)
	if err != nil {
		return nil, err
	}
	var titles []string
	for _, entry := range list {
		title, e := bibText(entry, 4096)
		if e != nil || title == "" {
			return nil, library.Invalid
		}
		titles = append(titles, title)
	}
	return titles, nil
}

func crossrefNames(v any) ([]string, error) {
	list, e := bibList(v, 256)
	if e != nil {
		return nil, e
	}
	var names []string
	for _, entry := range list {
		a := dict(entry)
		name, e := bibText(a["name"], 320)
		if e != nil {
			return nil, e
		}
		if name == "" {
			first, e1 := bibText(a["given"], 160)
			last, e2 := bibText(a["family"], 160)
			if e1 != nil || e2 != nil || last == "" {
				return nil, library.Invalid
			}
			name = strings.TrimSpace(first + " " + last)
		}
		names = append(names, name)
	}
	return names, nil
}

func (d *DOIDeposit) references(a obj) error {
	list, e := bibList(a["reference"], 2000)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, entry := range list {
		doi, e := bibDOI(dict(entry)["DOI"])
		if e != nil {
			return e
		}
		key := library.DOI(doi)
		if key == "" {
			d.MissingReferences++
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(d.ReferenceDOIs) < 128 {
			d.ReferenceDOIs = append(d.ReferenceDOIs, doi)
		} else {
			d.MissingReferences++
		}
	}
	if raw := a["reference-count"]; raw != nil {
		n, ok := measuredInt(raw)
		if !ok || n < len(list) || n > 1000000 {
			return library.Conflict
		}
		d.MissingReferences += n - len(list)
	}
	return nil
}

func (d *DOIDeposit) resources(a obj, k string) error {
	list, e := bibList(a[k], 32)
	if e != nil {
		return e
	}
	for _, v := range list {
		row := dict(v)
		x := DOIResource{URL: bibSafeLink(row["URL"])}
		if x.URL == "" {
			d.OmittedLinks++
			continue
		}
		for key, target := range map[string]*string{"content-type": &x.Format, "content-version": &x.Version, "intended-application": &x.Purpose} {
			value, err := bibText(row[key], 128)
			if err != nil {
				return err
			}
			*target = value
		}
		if k == "link" {
			d.Links = append(d.Links, x)
			continue
		}
		if data := row["start"]; data != nil {
			var err error
			if dict(data)["date-parts"] != nil {
				x.Start, err = depositDateParts(data)
			} else {
				x.Start, err = crossrefStamp(data)
			}
			if err != nil {
				return err
			}
		}
		d.Licenses = append(d.Licenses, x)
	}
	return nil
}

// A notice points to an affected article. Never issue a warning on the
// notice's own DOI merely because its outgoing relation names an action.
func (d *DOIDeposit) updates(r *Record, a obj) error {
	unique := map[DOIUpdate]bool{}
	for _, direction := range []string{"updated-by", "update-to"} {
		entries, err := bibList(a[direction], 64)
		if err != nil {
			return err
		}
		for _, raw := range entries {
			u := dict(raw)
			doi, e := bibDOI(u["DOI"])
			if e != nil || doi == "" || library.DOI(doi) == r.ID {
				return library.Conflict
			}
			kind, e := bibText(u["type"], 80)
			if e != nil || kind == "" {
				return library.Invalid
			}
			date, e := depositDateParts(u["updated"])
			if e != nil {
				return e
			}
			if u["updated"] != nil && dict(u["updated"])["date-time"] != nil {
				if _, e := crossrefStamp(u["updated"]); e != nil {
					return e
				}
			}
			src := "unspecified"
			if value, exists := u["source"]; exists {
				if value != "publisher" && value != "retraction-watch" {
					return library.Invalid
				}
				src = str(value)
			}
			event := DOIUpdate{Direction: direction, Affected: r.ID, Notice: library.DOI(doi), Type: kind, Date: date, Source: src}
			if direction == "update-to" {
				r.Type = "notice"
				event.Notice, event.Affected = event.Affected, event.Notice
			}
			if unique[event] {
				continue
			}
			unique[event] = true
			d.Notices = append(d.Notices, event)
			r.Related = append(r.Related, direction+":"+doi)
		}
	}
	return nil
}

func crossrefRecord(q Query, a obj) (Record, error) {
	var r Record
	var e error
	d := new(DOIDeposit)
	r.Crossref = d
	r.DOI, e = bibDOI(a["DOI"])
	if e != nil || r.DOI == "" {
		return Record{}, library.Invalid
	}
	r.ID = library.DOI(r.DOI)
	r.Language, e = bibLanguage(a["language"])
	if e != nil {
		return Record{}, e
	}
	r.Type = "article"
	r.Link = bibSafeLink(a["URL"])
	if r.Link == "" {
		r.Link = bibSafeLink("https://doi.org/" + r.ID)
	}
	if strings.HasPrefix(r.Link, "https://doi.org/") && library.DOI(r.Link) != r.ID {
		return Record{}, library.Conflict
	}
	if d.Kind, e = bibText(a["type"], 96); e != nil {
		return Record{}, e
	}
	if d.Publisher, e = bibText(a["publisher"], 512); e != nil {
		return Record{}, e
	}
	labels, e := crossrefTitles(a["title"])
	if e != nil {
		return Record{}, e
	}
	if len(labels) > 0 {
		r.Title = labels[0]
		r.OtherTitles = labels[1:]
	}
	journal, e := crossrefTitles(a["container-title"])
	if e != nil {
		return Record{}, e
	}
	if len(journal) > 0 {
		d.Journal = journal[0]
	}
	if d.Authors, e = crossrefNames(a["author"]); e != nil {
		return Record{}, e
	}
	if d.Funders, e = crossrefNames(a["funder"]); e != nil {
		return Record{}, e
	}
	if e = d.dates(&r, a); e != nil {
		return Record{}, e
	}
	if !publicationOverlap(q, r.Date) {
		return Record{}, library.Conflict
	}
	if e = d.references(a); e != nil {
		return Record{}, e
	}
	r.References = slices.Clone(d.ReferenceDOIs)
	for _, k := range []string{"license", "link"} {
		if e = d.resources(a, k); e != nil {
			return Record{}, e
		}
	}
	if e = d.updates(&r, a); e != nil {
		return Record{}, e
	}
	return r, nil
}

// Only fixed categories leave the broker. Never retain upstream error text,
// rejected titles, URLs or the body itself.
func depositFailure(t Template, data []byte, err error) string {
	if err == library.Denied {
		return "response rejected by disclosure or rights check"
	}
	if err == library.Conflict {
		return "conflicting deposit identity, date, reference count or query constraint"
	}
	var raw any
	if !library.ValidJSONEscapes(data) || !library.JSONWithin(data, 2_000_000) || library.Decode(data, &raw) != nil {
		return "invalid or oversized JSON structure"
	}
	var p Page
	rows, e := crossrefPage(&p, t.Query, dict(raw))
	if e != nil {
		return "unrecognized deposit envelope or cursor"
	}
	if p.Total != nil && len(arr(rows)) > 0 && *p.Total < t.Query.Page*pageSize(t.Query)+len(arr(rows)) {
		return "deposit count conflicts with page"
	}
	return "deposit fields or identity rejected"
}
