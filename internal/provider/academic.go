// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"slices"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// These selectors enumerate the entire synthetic input space. There is no
// path from a private question, title or ID to a provider parameter.
func (sc Scenario) academicScope() error {
	oa, cr := slices.Contains(sc.Sources, "openalex"), slices.Contains(sc.Sources, "crossref")
	if sc.Academic == "" {
		return nil
	}
	if !oa && !cr {
		return library.Invalid
	}
	switch sc.Academic {
	case "fields":
		return nil
	case "doi":
	case "location":
		if !oa || cr || sc.Cache || sc.Scheduled {
			return library.Invalid
		}
	case "notice":
		if !cr || oa || sc.Cache || sc.Scheduled {
			return library.Invalid
		}
	default:
		return library.Invalid
	}
	if sc.Extended || sc.Action != "" || sc.PageGap == "crossref" {
		return library.Invalid
	}
	return nil
}

func (sc Scenario) academicRoutes(id string) ([]Template, Query) {
	var routes []Template
	standard := Query{Provider: id, Op: "resolve", ID: "10.0000/plot-a"}
	if sc.Academic == "location" {
		standard.Op, standard.ID = "locate", "10.0000/preprint-a"
		return nil, standard
	}
	if sc.Academic == "notice" {
		standard.ID = "10.0000/notice"
		return nil, standard
	}
	if sc.Academic == "doi" {
		return nil, standard
	}
	q := Query{Provider: id, Op: "search", Terms: "shade canopy temperature", Language: "en", From: "2024-01-01", To: "2026-12-10"}
	if id == "openalex" {
		routes = append(routes, mustTemplate(Query{Provider: id, Op: "resolve", ID: "W100"}))
		q.Terms = `(shade OR shading OR "shade net") AND ("canopy temperature" OR "leaf temperature")`
		if sc.Academic == "fields" {
			q.Tag = "title_abstract"
		}
	} else {
		if sc.Base != "" && (!sc.Resume || sc.rechecks[id]) {
			routes = append(routes, mustTemplate(Query{Provider: id, Op: "notices", ID: "10.0000/plot-a"}))
		}
		if sc.Academic == "fields" {
			q.Tag = "title"
		}
	}
	return routes, q
}
