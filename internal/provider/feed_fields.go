// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Use a source-bound digest for comparing even the items that did not
// match. An editor may update the title without changing the feed ID.
func feedKey(t Template, id string) string {
	return library.Digest([]string{t.Query.Provider, t.Host, t.Path, id})
}

func feedReceipt(c *library.Coverage, t Template, items []Record) {
	for _, r := range items {
		c.FeedKeys = append(c.FeedKeys, feedKey(t, r.ID))
		// A connected run applies its own private question once, after parsing.
		if !t.connected && (r.Feed == nil || r.Feed.Match == "") {
			c.Skipped++
		}
	}
}
func keepFeed(m *library.Edition, t Template, r Record) {
	m.Work = feedWork(t, r.ID, r.Parent)
	m.Basis = "publication"
	if r.Feed.Forum != "" {
		m.Basis = "creation"
	}
	if r.Date == "" {
		m.Basis = "unknown"
	}
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = t.Host + " · authored feed example"
	m.Rights.Limits = "Synthetic entry only · no grant to a linked article, specification or media"
	if r.Feed.Forum != "" {
		m.Rights.Attribution = r.Feed.Forum + " · public discussion example · topic " + r.Feed.Topic
		m.Rights.Limits = "Synthetic identifiers only · no participant names or post text"
	}
	m.Note = "Latest " + r.Feed.Format + " sample · local " + r.Feed.Match + " match"
}

func feedFields(o *library.Observation, t Template, r Record, m library.Edition, firstSeen string) {
	f := r.Feed
	o.Basis = m.Basis
	publisherAssertions(o, t, f)
	o.Fields["updated"] = r.Updated
	o.Fields["first_seen"] = firstSeen
	o.Fields["feed_format"] = f.Format
	o.Fields["entry_key"] = f.Key
	o.Fields["feed_match"] = f.Match
	o.Fields["feed"] = t.Host + t.Path
	o.Fields["entry_hash"] = o.Digest
	o.Reason = "Local " + f.Match + " match · latest feed only"
	prefix := "channel/item/"
	link := prefix + "link"
	if f.Format == "Atom" {
		prefix = "feed/entry/"
		link = prefix + "link/@href"
	}
	for field, path := range map[string]string{
		"title": prefix + "title", "date": f.DatePath, "updated": f.UpdatePath, "language": f.LangPath,
		"link": link, "first_seen": "library/first-capture", "feed_format": "root", "entry_key": prefix + f.Key,
		"feed_match": prefix + f.Match, "feed": "request/feed", "entry_hash": "observation/sha256",
	} {
		val := o.Fields[field]
		a := library.Assertion{Raw: val, Normal: val, Origin: o.ID, Path: path, Transform: mapper(t.Query.Provider), Confidence: "parsed fixture"}
		if path == "" {
			a.Path = prefix + field
		}
		switch field {
		case "date":
			a.Raw = f.Published
		case "updated":
			a.Raw = f.Changed
		case "entry_key":
			a.Raw = r.ID
		case "feed_match", "first_seen", "feed", "entry_hash":
			a.Confidence = "local record"
		}
		if field == "feed_match" {
			a.Transform += " · local term check"
			a.Raw = ""
		}
		if strings.TrimSpace(val) == "" {
			a.Omission = "absent or outside permitted fields"
		}
		o.Assertions[field] = a
	}
	forumAssertions(o, t, f)
}
