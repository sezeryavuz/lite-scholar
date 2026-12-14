// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/json"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type HNIdentity struct {
	Story      string
	Created    string
	TargetPath string
}

func hnRequest(t *Template) error {
	q := t.Query
	if q.Provider == "hn_official" {
		if q.Terms != "" || q.Language != "" || q.From != "" || q.To != "" || q.Tag != "" || q.Page != 0 || q.Cursor != "" {
			return library.Invalid
		}
		if q.Op == "recent" && q.ID == "" {
			t.Path += "newstories.json"
			t.Loss = "recent sample only · no historic comment search"
		} else if q.Op == "item" && number.MatchString(q.ID) {
			t.Path += "item/" + q.ID + ".json"
		} else {
			return library.Invalid
		}
		return nil
	}
	if q.Page >= 2 || q.Tag != "story" && q.Tag != "comment" || q.Language != "" && q.Language != "en" && q.Language != "tr" || !feedPlain(q.Terms, 512) {
		return library.Invalid
	}
	if q.Op == "newest" {
		t.Path += "_by_date"
	}
	tags := q.Tag
	if q.ID != "" {
		if q.Tag != "comment" || !number.MatchString(q.ID) {
			return library.Invalid
		}
		tags += ",story_" + q.ID
	}
	put := t.Parameters.Set
	put("query", q.Terms)
	put("tags", tags)
	put("hitsPerPage", "25")
	put("page", strconv.Itoa(q.Page))
	if q.From != "" {
		a, _ := time.Parse(time.DateOnly, q.From)
		b, _ := time.Parse(time.DateOnly, q.To)
		if a.Unix() < 0 || b.Year() > 9998 {
			return library.Invalid
		}
		put("numericFilters", "created_at_i>="+strconv.FormatInt(a.Unix(), 10)+",created_at_i<"+strconv.FormatInt(b.AddDate(0, 0, 1).Unix(), 10))
	}
	t.Loss = "creation time · incomplete index possible · no claim about publication or index lag"
	return nil
}

func hnPositive(value any) string {
	n, ok := value.(json.Number)
	if !ok || !number.MatchString(n.String()) {
		return ""
	}
	return n.String()
}
func hnLink(id string) string { return "https://news.ycombinator.com/item?id=" + id }

func hnTime(r *Record, q Query, value any) error {
	raw := hnPositive(value)
	sec, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || sec > 253402300799 {
		return library.Invalid
	}
	r.Date = time.Unix(sec, 0).UTC().Format(time.RFC3339)
	if q.From != "" && (r.Date[:10] < q.From || r.Date[:10] > q.To) {
		return library.Conflict
	}
	r.HN = &HNIdentity{Created: raw}
	return nil
}

func hnStory(r *Record, a obj) error {
	title, ok := a["title"].(string)
	if !ok || !feedPlain(title, 2048) {
		return library.Invalid
	}
	r.Title = strings.TrimSpace(html.UnescapeString(title))
	if !feedPlain(r.Title, 2048) {
		return library.Invalid
	}
	r.HN.Story = r.ID
	return nil
}

func hnTarget(r *Record, a obj, key string) {
	if link, ok := a[key].(string); ok && library.SafeLink(link) {
		r.External = link
		r.HN.TargetPath = key
	}
}

// Never project profile names, snippets, highlight markup or comment bodies.
func hnIndexed(q Query, a obj) (Record, error) {
	var r Record
	id, ok := a["objectID"].(string)
	if !ok || !number.MatchString(id) {
		return r, library.Invalid
	}
	if e := hnTime(&r, q, a["created_at_i"]); e != nil {
		return Record{}, e
	}
	if v, exists := a["created_at"]; exists {
		timestamp, e := time.Parse(time.RFC3339, str(v))
		if e != nil || timestamp.UTC().Format(time.RFC3339) != r.Date {
			return Record{}, library.Conflict
		}
	}
	r.ID, r.Link, r.Type, r.Status = id, hnLink(id), q.Tag, "unconfirmed"
	for _, flag := range []string{"deleted", "dead"} {
		if raw, present := a[flag]; present && raw != false {
			return Record{}, library.Denied
		}
	}
	switch q.Tag {
	case "story":
		if a["parent_id"] != nil || a["story_id"] != nil && hnPositive(a["story_id"]) != id {
			return Record{}, library.Conflict
		}
		if e := hnStory(&r, a); e != nil {
			return Record{}, e
		}
		hnTarget(&r, a, "url")
	case "comment":
		r.HN.Story = hnPositive(a["story_id"])
		if r.HN.Story == "" || r.HN.Story == id || q.ID != "" && r.HN.Story != q.ID {
			return Record{}, library.Conflict
		}
		if a["parent_id"] != nil {
			r.Parent = hnPositive(a["parent_id"])
			if r.Parent == "" || r.Parent == id {
				return Record{}, library.Conflict
			}
		}
		r.Title = "Comment " + id
		hnTarget(&r, a, "story_url")
	default:
		return Record{}, library.Invalid
	}
	if tags, exists := a["_tags"]; exists {
		found := false
		if len(arr(tags)) > 64 {
			return Record{}, library.Invalid
		}
		for _, v := range arr(tags) {
			s, ok := v.(string)
			if !ok {
				return Record{}, library.Invalid
			}
			switch {
			case s == q.Tag:
				found = true
			case s == "story" || s == "comment" || strings.HasPrefix(s, "story_") && s != "story_"+r.HN.Story:
				return Record{}, library.Conflict
			}
		}
		if !found {
			return Record{}, library.Conflict
		}
	}
	return r, nil
}

// Numeric JSON fields must remain integers. String and floating-point
// aliases could evade identity, count or date checks.
func hnNatural(v any) (int, bool) {
	if _, ok := v.(json.Number); !ok {
		return 0, false
	}
	return countValue(v)
}

func hnSearchPage(p *Page, q Query, m obj) error {
	page, ok := hnNatural(m["page"])
	n, valid := hnNatural(m["nbPages"])
	size := len(arr(m["hits"]))
	if !ok || !valid || page != q.Page || n > 1000000 || n == 0 && (size > 0 || page != 0) || n > 0 && page >= n || size > 25 {
		return library.Invalid
	}
	if raw, present := m["hitsPerPage"]; present {
		if limit, numeric := hnNatural(raw); !numeric || limit != 25 {
			return library.Conflict
		}
	}
	if raw, present := m["nbHits"]; present {
		total, numeric := hnNatural(raw)
		if !numeric || total < page*25+size || total == 0 && n > 1 {
			return library.Invalid
		}
		p.Total = &total
		if total > 0 && (total+24)/25 != n {
			p.Status, p.Warning = "partial", "index page count and reported total differ"
		}
	}
	if raw, present := m["exhaustiveNbHits"]; present {
		exact, ok := raw.(bool)
		if !ok {
			return library.Invalid
		}
		if !exact {
			p.Status, p.Warning = "partial", "approximate index count"
		}
	}
	if n > q.Page+1 {
		p.Next = strconv.Itoa(q.Page + 1)
	}
	if size == 0 && n > 0 {
		p.Status, p.Warning = "partial", "index page missing or empty"
	}
	return nil
}

func hnOfficial(q Query, v any) (Record, error) {
	if q.Op == "recent" {
		id := hnPositive(v)
		if id == "" {
			return Record{}, library.Invalid
		}
		return Record{ID: id}, nil
	}
	a := dict(v)
	id := hnPositive(a["id"])
	if id == "" || id != q.ID {
		return Record{}, library.Invalid
	}
	removed := false
	for _, field := range []string{"deleted", "dead"} {
		if flag, present := a[field]; present {
			value, ok := flag.(bool)
			if !ok {
				return Record{}, library.Invalid
			}
			removed = removed || value
		}
	}
	if removed {
		return Record{ID: id, Status: "deleted", Link: hnLink(id)}, nil
	}
	kind, ok := a["type"].(string)
	if !ok {
		return Record{}, library.Invalid
	}
	r := Record{ID: id, Link: hnLink(id), Type: kind, Status: "official pointer"}
	if err := hnTime(&r, q, a["time"]); err != nil {
		return Record{}, err
	}
	switch kind {
	case "story":
		if a["parent"] != nil {
			return Record{}, library.Conflict
		}
		if err := hnStory(&r, a); err != nil {
			return Record{}, err
		}
		hnTarget(&r, a, "url")
	case "comment":
		r.Parent = hnPositive(a["parent"])
		if r.Parent == "" || r.Parent == id {
			return Record{}, library.Conflict
		}
		r.Title = "Comment " + id
	case "poll", "pollopt", "job":
		return Record{ID: id, Status: "unsupported", Link: r.Link}, nil
	default:
		return Record{}, library.Invalid
	}
	if raw, exists := a["kids"]; exists {
		values := arr(raw)
		if values == nil || len(values) > 2000 {
			return Record{}, library.Invalid
		}
		seen := map[string]bool{id: true}
		if r.Parent != "" {
			seen[r.Parent] = true
		}
		for _, entry := range values {
			child := hnPositive(entry)
			if child == "" || seen[child] {
				return Record{}, library.Conflict
			}
			seen[child] = true
			r.Kids = append(r.Kids, child)
		}
	}
	return r, nil
}
