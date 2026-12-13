// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var (
	pmcBase      = regexp.MustCompile(`^PMC[1-9][0-9]{0,11}$`)
	manuscriptID = regexp.MustCompile(`^NIHMS[1-9][0-9]{0,11}$`)
	arxivID      = regexp.MustCompile(`^([0-9]{2}(?:0[1-9]|1[012])[.][0-9]{4,5})(v[1-9][0-9]{0,7})?$`)
)

// The ID service returns a list of versions. Order is not proof that any
// particular entry was requested or is current. Do not infer file rights here.
func pmcVersion(q Query, a obj) (Record, error) {
	root := str(a["pmcid"])
	r := Record{ID: root, DOI: str(a["doi"])}
	requested := q.ID
	if doi := library.DOI(q.ID); doi != "" {
		requested = doi
	}
	if !pmcBase.MatchString(root) || a["errmsg"] != nil || a["error"] != nil {
		return r, library.Invalid
	}
	if echo := str(a["requested-id"]); echo != "" && echo != requested && (library.DOI(echo) == "" || library.DOI(echo) != requested) {
		return r, library.Conflict
	}
	specific := pmcID.MatchString(requested)
	byMID := manuscriptID.MatchString(requested)
	switch {
	case specific:
		if !strings.HasPrefix(requested, root+".") {
			return r, library.Conflict
		}
	case byMID:
		// A manuscript identifier is specific to a version.
	case pmcBase.MatchString(requested):
		if requested != root {
			return r, library.Conflict
		}
	case number.MatchString(requested):
		if requested != str(a["pmid"]) {
			return r, library.Conflict
		}
	case library.DOI(requested) != "":
		if requested != library.DOI(r.DOI) {
			return r, library.Conflict
		}
	default:
		return r, library.Invalid
	}
	seen := map[string]bool{}
	current := 0
	for _, raw := range arr(a["versions"]) {
		item := dict(raw)
		version := str(item["pmcid"])
		if seen[version] || !pmcID.MatchString(version) || !strings.HasPrefix(version, root+".") {
			return r, library.Conflict
		}
		seen[version] = true
		var active bool
		switch item["current"] {
		case true, "true":
			current++
			active = true
		case false, "false", nil:
		default:
			return r, library.Invalid
		}
		if specific && version != requested || byMID && str(item["mid"]) != requested || !specific && !byMID && !active {
			continue
		}
		if r.Version != "" {
			return r, library.Conflict
		}
		if doi := str(item["doi"]); doi != "" {
			if library.DOI(doi) == "" || library.DOI(requested) != "" && library.DOI(doi) != requested {
				return r, library.Conflict
			}
			r.DOI = doi
		}
		r.Version = version
		r.Manuscript = str(item["mid"]) != ""
	}
	if current > 1 {
		return r, library.Conflict
	}
	return r, nil
}

func matchArxiv(id, requested string) bool {
	suffix, ok := strings.CutPrefix(id, "https://arxiv.org/abs/")
	if !ok {
		suffix, ok = strings.CutPrefix(id, "http://arxiv.org/abs/")
	}
	if !ok {
		return false
	}
	base, _, valid := preprintID(suffix)
	return valid && (requested == "" || suffix == requested || base == requested)
}

func checkWorkIDs(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	a := arr(v)
	if a == nil {
		return nil, library.Invalid
	}
	if len(a) > 10000 {
		return nil, library.Invalid
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(a))
	for _, item := range a {
		id := strings.TrimPrefix(str(item), "https://openalex.org/")
		if !work.MatchString(id) || seen[id] {
			return nil, library.Invalid
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func validateIdentity(q Query, r Record) error {
	switch q.Provider {
	case "openalex":
		switch q.Op {
		case "incoming":
			if !slices.Contains(r.References, q.ID) {
				return library.Conflict
			}
		case "search":
		default:
			if work.MatchString(q.ID) && q.ID != r.ID || library.DOI(q.ID) != "" && library.DOI(q.ID) != library.DOI(r.DOI) && !r.Work.hasDOI(library.DOI(q.ID)) {
				return library.Conflict
			}
		}
	case "crossref", "crossref_polite", "datacite", "unpaywall":
		if q.Op != "search" && library.DOI(r.ID) != library.DOI(q.ID) {
			return library.Conflict
		}
		if q.Provider == "datacite" && (library.DOI(r.ID) == "" || library.DOI(r.DOI) != library.DOI(r.ID)) {
			return library.Conflict
		}
	case "openml", "zenodo":
		if q.Op == "resolve" && q.ID != r.ID {
			return library.Conflict
		}
	case "opencitations":
		if len(r.Related) != 1 {
			return library.Invalid
		}
		citing, cited := library.DOI(r.Parent), library.DOI(r.Related[0])
		if citing == "" || cited == "" || q.Op == "incoming" && cited != library.DOI(q.ID) || q.Op == "outgoing" && citing != library.DOI(q.ID) {
			return library.Conflict
		}
	}
	return nil
}
