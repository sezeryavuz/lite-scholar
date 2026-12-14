// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A dated Technical Report link describes the document named by the
// announcement. Neither the headline nor the date proves current status.
var datedStandard = regexp.MustCompile(`^https://(www[.]w3[.]org|example[.]org)/TR/([0-9]{4})/(WD|CRD|CR|PR|REC|DNOTE|NOTE)-([a-zA-Z0-9][a-zA-Z0-9.-]{0,95})-([0-9]{8})/$`)

func standardPointer(raw string) (string, string, bool) {
	v := datedStandard.FindStringSubmatch(raw)
	if len(v) != 6 || !library.SafeLink(raw) || v[2] != v[5][:4] || strings.Contains(v[4], "..") {
		return "", "", false
	}
	if v[1] == "example.org" && v[4] != "shade-sensors" {
		return "", "", false
	}
	day, e := time.Parse("20060102", v[5])
	if e != nil || day.Year() < 1994 {
		return "", "", false
	}
	stage := map[string]string{"WD": "Working Draft", "CRD": "Candidate Recommendation Draft", "CR": "Candidate Recommendation Snapshot", "PR": "Proposed Recommendation", "REC": "Recommendation", "DNOTE": "Draft Note", "NOTE": "Note"}[v[3]]
	return stage, day.Format(time.DateOnly), stage != ""
}

func publisherFields(r *Record, f feedItem, t Template) error {
	info := r.Feed
	info.Role = map[string]string{
		"nasa":    "Agency release",
		"mit":     "Institutional research news",
		"trt":     "Science and technology news",
		"tubitak": "Journal entry",
		"w3c":     "Standards announcement",
	}[t.Query.Provider]
	switch t.Query.Provider {
	case "discourse_demo":
		return forumRecord(t, r)
	case "mit":
		for _, raw := range f.relations {
			doi := library.DOI(raw)
			if doi == "" || !productDOI.MatchString(doi) {
				continue
			}
			if info.Study != "" && info.Study != doi {
				return library.Conflict
			}
			info.Study, info.RawStudy = doi, raw
		}
	case "tubitak":
		r.Type = "article"
	case "w3c":
		for _, raw := range f.relatedLinks {
			stage, date, ok := standardPointer(raw)
			if !ok {
				continue
			}
			if info.Standard != "" && info.Standard != raw {
				return library.Conflict
			}
			info.Standard, info.Stage, info.StandardDate = raw, stage, date
		}
	}
	return nil
}

func publisherAssertions(o *library.Observation, t Template, f *FeedEntry) {
	add := func(key, value, raw, path string) {
		if value == "" {
			return
		}
		o.Fields[key] = value
		o.Assertions[key] = library.Assertion{Raw: raw, Normal: value, Path: path, Origin: o.ID, Transform: mapper(t.Query.Provider), Confidence: "reported pointer · unverified"}
	}
	add("publisher_role", f.Role, t.Query.Provider, "request/profile")
	add("mentioned_doi", f.Study, f.RawStudy, "channel/item/dc:relation")
	const path = "feed/entry/link[@rel=related]/@href"
	add("specification", f.Standard, f.Standard, path)
	add("reported_stage", f.Stage, f.Standard, path)
	add("specification_date", f.StandardDate, f.Standard, path)
}
