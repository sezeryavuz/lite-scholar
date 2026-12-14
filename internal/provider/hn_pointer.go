// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func hnSource(p string) bool { return p == "hn_official" || p == "hn_search" }

// Only the three titles authored for the walkthrough may become persistent
// labels. Match a recent story against the transient record before this step.
func hnPointer(item Record) (Record, error) {
	if item.HN == nil || !number.MatchString(item.ID) || item.Link != hnLink(item.ID) {
		return Record{}, library.Invalid
	}
	title := "Story " + item.ID
	if v, ok := map[string]string{"701": "Shade canopy field readings", "801": "Shade and weather", "803": "Shade canopy at night"}[item.ID]; ok && item.Title == v {
		title = v
	}
	if item.Type == "comment" {
		title = "Comment " + item.ID
	} else if item.Type != "story" {
		return Record{}, library.Invalid
	}
	// Create a fresh projection so extending another connector cannot copy a
	// snippet, author, identifier or license into an HN observation.
	r := Record{ID: item.ID, Title: title, Date: item.Date, Type: item.Type, Link: item.Link, Parent: item.Parent, Kids: slices.Clone(item.Kids), Status: item.Status, HN: copyValue(item.HN)}
	if library.SafeLink(item.External) {
		r.External = item.External
	}
	return r, nil
}

func keepHN(m *library.Edition, r Record) {
	root := r.HN.Story
	if root == "" {
		root = "item:" + r.ID
	}
	m.Work = "hn:" + root
	m.Basis = "creation"
	m.Link = "https://example.org/hn/" + r.ID
	m.Note = "Simulated Hacker News pointer · creation time only"
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = "Hacker News · synthetic pointer"
	m.Rights.Limits = "No post text, reuse permission or publication-time inference. The permalink illustrates the format only."
}

func hnFields(o *library.Observation, q Query, r Record) {
	o.Rights = q.Provider + "/synthetic-pointer"
	o.Fields["story_id"] = r.HN.Story
	o.Fields["item_id"] = r.ID
	o.Fields["item_url"] = r.Link
	o.Fields["ranked_children"] = strings.Join(r.Kids, ",")
	if q.Provider == "hn_official" {
		o.Rank = 0
		o.Reason = "Official item lookup · no search rank"
	} else {
		o.Reason = "Index relevance"
		if q.Op == "newest" {
			o.Reason = "Newest first · creation time"
		}
	}
}

func hnAssertion(a *library.Assertion, key string, q Query, r Record) {
	base, id, stamp, parent := "", "id", "time", "parent"
	if q.Provider == "hn_search" {
		base, id, stamp, parent = "/hits", "objectID", "created_at_i", "parent_id"
	}
	field := map[string]string{"date": stamp, "parent": parent, "item_id": id, "item_url": id, "link": id, "ranked_children": "kids", "title": "title", "external": r.HN.TargetPath}[key]
	switch key {
	case "date":
		a.Raw = r.HN.Created
		a.Transform += " · Unix seconds to UTC"
	case "story_id":
		if r.Type == "story" {
			field = id
		} else if q.Provider == "hn_search" {
			field = "story_id"
		}
	case "title":
		if r.Title == "Comment "+r.ID || r.Title == "Story "+r.ID {
			field = id
			a.Raw = r.ID
			a.Transform += " · pointer label"
		}
	case "link", "item_url":
		a.Raw = r.ID
		a.Transform += " · inert format"
	case "status":
		a.Path = "local/source-check"
		a.Confidence = "local classification"
		return
	}
	if field != "" {
		a.Path = base + "/" + field
	}
}

func hnDerived(o *library.Observation, key, value, path, source string) {
	o.Fields[key] = value
	o.Assertions[key] = library.Assertion{Raw: value, Normal: value, Path: path, Origin: source, Transform: mapper(o.Provider) + " · pointer comparison", Confidence: "synthetic identity only"}
}

func hnChain(item library.Observation, byID map[string]library.Observation) (root string, conflict bool) {
	for depth := 0; depth <= 4; depth++ {
		if item.Kind == "story" {
			return item.Native, false
		}
		parent, ok := byID[item.Fields["parent"]]
		if !ok {
			return "", false
		}
		if !slices.Contains(strings.Split(parent.Fields["ranked_children"], ","), item.Native) || parent.Fields["date"] > item.Fields["date"] {
			return "", true
		}
		item = parent
	}
	return "", false
}

func hnConflict(a, b library.Observation, root string) bool {
	return a.Kind != b.Kind || a.Fields["date"] != b.Fields["date"] || a.Fields["parent"] != "" && a.Fields["parent"] != b.Fields["parent"] ||
		root != "" && a.Fields["story_id"] != "" && a.Fields["story_id"] != root ||
		a.Fields["external"] != "" && b.Fields["external"] != "" && a.Fields["external"] != b.Fields["external"]
}

// Confirmation applies only to an identity and its checked path. In
// particular it cannot authenticate wording, availability or study results.
func (x *simulationState) reconcileHN() {
	list := x.lists["hn_search"]
	if len(list) == 0 {
		return
	}
	byID := map[string]library.Observation{}
	hidden := map[string]bool{}
	conflicts := map[string]bool{}
	if x.run.Context != nil {
		for _, id := range x.run.Context.Removed {
			hidden[id] = true
		}
	}
	for _, id := range x.hnRemoved {
		hidden[id] = true
	}
	for _, o := range x.run.Observations {
		if o.Provider != "hn_official" || o.Fields["item_id"] != o.Native {
			continue
		}
		if old, ok := byID[o.Native]; ok && hnConflict(old, o, "") {
			conflicts[o.Native] = true
		}
		byID[o.Native] = o
	}
	roots := map[string]string{}
	for id, item := range byID {
		root, bad := hnChain(item, byID)
		if bad {
			conflicts[id] = true
		}
		roots[id] = root
	}
	for _, o := range x.run.Observations {
		if o.Provider == "hn_search" {
			if official, ok := byID[o.Native]; ok && hnConflict(o, official, roots[o.Native]) {
				conflicts[o.Native] = true
			}
		}
	}
	labels := map[string]string{}
	for i := range x.run.Observations {
		o := &x.run.Observations[i]
		if !hnSource(o.Provider) || o.Fields["item_id"] == "" || hidden[o.Native] {
			continue
		}
		for _, k := range []string{"identity", "official_check", "story_id"} {
			if strings.HasPrefix(o.Assertions[k].Path, "local/") {
				delete(o.Fields, k)
				delete(o.Assertions, k)
			}
		}
		official, ok := byID[o.Native]
		root := roots[o.Native]
		status, origin := "Index only · official identity unconfirmed", o.ID
		if ok {
			origin = official.ID
			status = "Official item only · path to story unconfirmed"
			if root != "" && !conflicts[root] && !conflicts[o.Native] && !hidden[root] {
				status = "Official identity and path checked"
				if o.Provider == "hn_search" {
					status = "Index and official identity agree"
				}
				if o.Fields["story_id"] == "" {
					hnDerived(o, "story_id", root, "local/checked-ancestors", byID[root].ID)
				}
			}
			hnDerived(o, "official_check", official.Captured, "local/official-observation", official.ID)
		}
		if conflicts[o.Native] || conflicts[root] || hidden[root] || hidden[o.Fields["story_id"]] || hidden[o.Fields["parent"]] {
			status = "Identity or parent conflict · recheck required"
			root = ""
		}
		if root != "" {
			labels[o.Edition] = "hn:" + root
		}
		hnDerived(o, "identity", status, "local/item-comparison", origin)
	}
	if len(conflicts) > 0 {
		var ids []string
		for id := range conflicts {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		x.run.Sources = append(x.run.Sources, library.Coverage{Source: "hn_official", Operation: "identity", Status: "partial", Reason: "item or parent conflict · no identity confirmation", Selection: ids, Skipped: len(ids)})
	}
	x.hnFamilies = labels
	x.lists["hn_search"] = slices.DeleteFunc(list, func(h library.Hit) bool { return hidden[h.Native] })
}

// An empty comparison never certifies a complete index. This signal is
// limited to the same approved query and comparable creation days.
func hnLag(run library.Run, fresh []Record) string {
	for _, c := range run.Sources {
		if c.Source != "hn_search" || c.Status != "ok" && c.Status != "empty" || c.From == "" || c.To == "" {
			continue
		}
		u, err := url.Parse(c.Request)
		if err != nil || u.Query().Get("tags") != "story" || u.Query().Get("query") != "shade canopy" {
			continue
		}
		var missed []string
		compared := 0
		for _, r := range fresh {
			if r.Type != "story" || !strings.Contains(strings.ToLower(r.Title), "shade canopy") || len(r.Date) < 10 || r.Date[:10] < c.From || r.Date[:10] > c.To {
				continue
			}
			compared++
			if !slices.ContainsFunc(run.Observations, func(o library.Observation) bool {
				return o.Provider == "hn_search" && o.Native == r.ID && o.Fields["date"] == r.Date
			}) {
				missed = append(missed, r.ID)
			}
		}
		if len(missed) > 0 {
			return "possible index lag or ranking gap · absent from reviewed pages " + strings.Join(missed, ", ")
		}
		if compared > 0 {
			return strconv.Itoa(compared) + " sampled matches in index · lag unknown"
		}
	}
	return "index lag unknown"
}

func (x *simulationState) hnPrevious(prev library.Run, t Template) {
	if t.Query.Provider != "hn_official" || t.Query.Op != "item" {
		return
	}
	key := library.Digest(t)
	for _, o := range prev.Observations {
		if o.Provider != "hn_official" || o.Route != key || o.Native != t.Query.ID || o.Fields["item_url"] != hnLink(o.Native) || o.Fields["item_id"] != o.Native || strings.Contains(o.Fields["identity"], "conflict") {
			continue
		}
		m, e := x.store.Edition(o.Edition)
		if e != nil || m.Native != o.Native || m.Source != o.Provider || m.Status == "deleted" || m.Status == "changed" {
			continue
		}
		if x.hnLast == nil {
			x.hnLast = map[string]library.Observation{}
		}
		x.hnLast[key] = o
	}
}
func (x *simulationState) hnOutage(c *library.Coverage, t Template) {
	if c.Status == "ok" || c.Status == "empty" {
		return
	}
	c.Reason = strings.TrimPrefix(c.Reason+" · official identity unconfirmed", " · ")
	if c.HTTP != 429 && c.HTTP < 500 {
		return
	}
	o, ok := x.hnLast[library.Digest(t)]
	if !ok {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, o.Captured)
	age := x.now().Sub(at)
	if err != nil || age < 0 {
		return
	}
	m, e := x.store.Edition(o.Edition)
	if e != nil || m.Status == "deleted" || m.Status == "changed" {
		return
	}
	c.Reason += " · last permitted pointer " + hnLink(o.Native) + " from " + o.Captured + " · age " + age.Truncate(time.Second).String()
}
