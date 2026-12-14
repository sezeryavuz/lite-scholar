// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A single owner-authored index entry for a link. This input has no field
// for a remote headline, body, media attachment, network query or abstract.
type Announcement struct {
	Source    string `json:"source"`
	URL       string `json:"url"`
	Label     string `json:"label"`
	Language  string `json:"language"`
	Published string `json:"published,omitempty"`
	Start     string `json:"event_start,omitempty"`
	End       string `json:"event_end,omitempty"`
	Report    string `json:"report_doi,omitempty"`
	Basis     string `json:"basis"`
	Until     string `json:"until,omitempty"`
	Permit    bool   `json:"permit_link"`
	Own       bool   `json:"own_annotations"`
	Index     bool   `json:"index"`
}

func ManualAnnouncement(id string) bool { return id == "neurips" || id == "research_blog" }

var (
	postSlug  = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)+$")
	reportKey = regexp.MustCompile("(?i)^10[.][0-9]{4,9}/[a-z0-9][a-z0-9.()_-]{0,159}$")
)

func validPost(p Profile, link string) bool {
	if !library.SafeLink(link) || len(link) > 512 || !strings.HasSuffix(link, "/") {
		return false
	}
	relative, ok := strings.CutPrefix(link, "https://"+p.Host+p.Path)
	if !ok {
		return false
	}
	tail := strings.TrimSuffix(relative, "/")
	switch p.ID {
	case "neurips":
		if len(tail) < 12 || tail[10] != '/' {
			return false
		}
		day, err := time.Parse("2006/01/02", tail[:10])
		if err != nil || day.Year() < 2000 {
			return false
		}
		tail = tail[11:]
	case "research_blog":
	default:
		return false
	}
	return len(tail) <= 200 && postSlug.MatchString(tail)
}

func localText(s string) bool {
	return len(s) > 0 && len(s) <= 256 && strings.TrimSpace(s) == s && utf8.ValidString(s) && !strings.ContainsAny(s, "<>") && !strings.Contains(s, "://") && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) }) < 0
}
func postDay(s string) bool {
	if s == "" {
		return true
	}
	d, e := time.Parse(time.DateOnly, s)
	return e == nil && d.Year() > 0
}

// PrepareAnnouncement is deliberately separate from Translate and Parse.
// Only an explicitly supplied pointer and the owner's own annotations
// enter storage. There is no network operation for these two profiles.
func PrepareAnnouncement(x Announcement, actor string, now time.Time) (library.Input, error) {
	var empty library.Input
	p, ok := Lookup(x.Source)
	if !ok || !ManualAnnouncement(x.Source) || p.Retention != "link" || !x.Permit || !x.Own || !x.Index || actor == "" {
		return empty, library.Denied
	}
	d, e := Describe(x.Source, now)
	if e != nil || len(d.Operations) != 1 || d.Operations[0].State != "manual" {
		return empty, library.Denied
	}
	if !validPost(p, x.URL) || !localText(x.Label) || !localText(x.Basis) || x.Language != "en" && x.Language != "tr" && x.Language != "und" {
		return empty, library.Invalid
	}
	if !postDay(x.Published) || !postDay(x.Start) || !postDay(x.End) || x.End != "" && (x.Start == "" || x.End < x.Start) || x.Published > now.UTC().Format(time.DateOnly) {
		return empty, library.Invalid
	}
	// The linked article is only a lead. Never put its DOI in the post's DOI
	// field, a study identity, a notice target or a retrieval instruction.
	if x.Report != "" && (!reportKey.MatchString(x.Report) || library.DOI(x.Report) == "") {
		return empty, library.Invalid
	}
	credit := map[string]string{"neurips": "NeurIPS Blog", "research_blog": "Google Research Blog"}[x.Source]
	rights := library.Rights{Reviewer: actor, Reviewed: now.UTC().Format(time.RFC3339), Basis: x.Basis, Attribution: credit, Until: x.Until, Retain: true, Display: true, Index: true, Limits: "Private local link and owner annotations only"}
	if !rights.Allows(now) {
		return empty, library.Denied
	}
	key := library.Digest([]string{"announcement/1", p.ID, x.URL})
	m := library.Edition{Title: x.Label, Source: p.ID, Native: key, Work: "post-" + key, Kind: "news", Language: x.Language, Date: x.Published, Basis: "publication", Link: x.URL, Version: "manual link", Rights: rights, Note: "Owner annotation · post contents, dates and reported paper unverified", Announcement: &library.PostDates{Start: x.Start, End: x.End, Report: x.Report, Policy: d.Fingerprint}}
	return library.Input{Meta: m}, nil
}
