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
