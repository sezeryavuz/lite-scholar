// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// LocationReview is limited to one authorized operation. It is never an
// edition, a permission, a download target, a persistent receipt or a cache.
type LocationReview struct {
	Status    string         `json:"status"`
	Updated   string         `json:"reported_update,omitempty"`
	Locations []LocationFact `json:"copies"`
}
type LocationFact struct {
	Host      string `json:"host_type"`
	Version   string `json:"version"`
	License   string `json:"license"`
	PDF       bool   `json:"pdf_reported"`
	Preferred bool   `json:"preferred"`
}

func locationFact(m obj) (LocationFact, string, error) {
	var f LocationFact
	f.Host = str(m["host_type"])
	f.Version = str(m["version"])
	if !slices.Contains([]string{"publisher", "repository"}, f.Host) ||
		!slices.Contains([]string{"submittedVersion", "acceptedVersion", "publishedVersion"}, f.Version) {
		return f, "", library.Invalid
	}
	// Never pass through free text, credentials, address components or
	// private query strings. No destination in this object is followed.
	license, ok := m["license"].(string)
	if !ok && m["license"] != nil {
		return f, "", library.Invalid
	}
	switch v := strings.ToLower(license); v {
	case "cc0", "cc-by", "cc-by-nc", "cc-by-nd", "cc-by-nc-nd", "cc-by-nc-sa", "cc-by-sa", "public-domain":
		f.License = v
	case "":
		f.License = "unknown"
	default:
		f.License = "unverified"
	}
	var links []string
	for _, field := range []string{"url_for_landing_page", "url_for_pdf"} {
		raw := m[field]
		if raw == nil {
			continue
		}
		u, ok := raw.(string)
		if !ok || !library.SafeLink(u) {
			return f, "", library.Invalid
		}
		links = append(links, field, u)
		if field == "url_for_pdf" {
			f.PDF = true
		}
	}
	if len(links) == 0 {
		return f, "", library.Invalid
	}
	return f, library.Digest(links), nil
}

func locationPage(q Query, m obj) (Page, error) {
	doi := library.DOI(str(m["doi"]))
	if q.Op != "locate" || doi == "" || doi != library.DOI(q.ID) || m["error"] != nil {
		return Page{}, library.Conflict
	}
	all := arr(m["oa_locations"])
	available, ok := m["is_oa"].(bool)
	status := str(m["oa_status"])
	if !ok || all == nil || available != (len(all) > 0) || len(all) > 64 || available != (m["best_oa_location"] != nil) ||
		!slices.Contains([]string{"gold", "hybrid", "green", "bronze", "closed"}, status) || available == (status == "closed") {
		return Page{}, library.Invalid
	}
	result := LocationReview{Status: status, Locations: []LocationFact{}}
	if raw := m["updated"]; raw != nil {
		value, ok := raw.(string)
		if !ok || len(value) > 40 {
			return Page{}, library.Invalid
		}
		// Preserve an absent time zone as absent. Do not use a deprecated
		// per-location timestamp or infer a publication date from it.
		if _, e := time.Parse(time.RFC3339Nano, value); e != nil {
			if _, e = time.Parse("2006-01-02T15:04:05", value); e != nil {
				return Page{}, library.Invalid
			}
		}
		result.Updated = value
	}
	if available {
		best := dict(m["best_oa_location"])
		top, key, e := locationFact(best)
		if e != nil || best["is_best"] != nil && best["is_best"] != true {
			return Page{}, library.Invalid
		}
		seen := map[string]bool{}
		for _, v := range all {
			row := dict(v)
			f, id, e := locationFact(row)
			if e != nil || seen[id] || id == key && f != top {
				return Page{}, library.Conflict
			}
			seen[id] = true
			f.Preferred = id == key
			if row["is_best"] != nil && row["is_best"] != f.Preferred {
				return Page{}, library.Conflict
			}
			result.Locations = append(result.Locations, f)
		}
		if !seen[key] {
			return Page{}, library.Conflict
		}
	}
	return Page{Items: []Record{{ID: doi, Type: "location"}}, Locations: &result}, nil
}

// OnLocations receives only constrained enums and a timestamp. The value
// must be released with the first reply even if an operation is retried.
func (sc Scenario) OnLocations(show func(LocationReview)) Scenario {
	sc.locations = show
	return sc
}
