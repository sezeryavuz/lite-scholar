// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"errors"
	"slices"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func registryAction(name string) string {
	switch strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(name, "_", "-"), " ", "-")) {
	case "retraction":
		return "retracted"
	case "correction", "corrigendum", "erratum":
		return "corrected"
	case "expression-of-concern":
		return "concern"
	case "reinstatement":
		return "reinstated"
	}
	return ""
}

func (x *simulationState) checkNotices(t Template, records []Record) error {
	q := t.Query
	groups := map[string][]library.DepositChange{}
	gaps := map[string]bool{}
	for _, r := range records {
		if r.Crossref == nil {
			return library.Invalid
		}
		d := r.Crossref
		if (q.Op == "notices" || q.Op == "resolve") && len(d.Notices) == 0 {
			groups[r.ID] = append(groups[r.ID], library.DepositChange{Relation: "lookup", Action: "no notice found", Reporter: "unspecified"})
		}
		for _, u := range d.Notices {
			action := registryAction(u.Type)
			if action == "" || u.Date != "" && u.Date > x.store.Time() {
				gaps[u.Affected] = true
				continue
			}
			groups[u.Affected] = append(groups[u.Affected], library.DepositChange{Relation: u.Direction, Action: action, Occurred: u.Date, Notice: u.Notice, Reporter: u.Source})
		}
	}
	return x.applyNotices(q.Provider, groups, gaps, false)
}

// A search may bring in a previously unavailable target after the
// notice pass. Reconcile once against this run's imports, without a
// second request or an inferred match to a sibling edition.
func (x *simulationState) finishNotices() error {
	for _, source := range []string{"crossref", "crossref_polite"} {
		if groups := x.pendingNotices[source]; len(groups) > 0 {
			if err := x.applyNotices(source, groups, map[string]bool{}, true); err != nil {
				return err
			}
		}
	}
	x.pendingNotices = nil
	return nil
}

func (x *simulationState) applyNotices(source string, groups map[string][]library.DepositChange, gaps map[string]bool, final bool) error {
	var keys []string
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if len(keys) > 128 {
		return library.Capacity
	}
	for _, doi := range keys {
		matched, e := x.store.CheckDeposit(source, doi, groups[doi])
		if e != nil && !errors.Is(e, library.Conflict) && !errors.Is(e, library.Invalid) && !errors.Is(e, library.Denied) {
			return e
		}
		if !matched && e == nil && !final {
			if x.pendingNotices == nil {
				x.pendingNotices = map[string]map[string][]library.DepositChange{}
			}
			if x.pendingNotices[source] == nil {
				x.pendingNotices[source] = map[string][]library.DepositChange{}
			}
			waiting := x.pendingNotices[source]
			if len(waiting) >= 128 && waiting[doi] == nil || len(waiting[doi])+len(groups[doi]) > 128 {
				return library.Capacity
			}
			waiting[doi] = append(waiting[doi], groups[doi]...)
			continue
		}
		if e != nil || !matched {
			gaps[doi] = true
		}
	}
	if len(gaps) > 0 {
		var ids []string
		for k := range gaps {
			ids = append(ids, k)
		}
		slices.Sort(ids)
		x.run.Sources = append(x.run.Sources, library.Coverage{Source: source, Operation: "notice review", Status: "partial", Selection: ids, Skipped: len(ids), Checkpoint: "unchanged", Reason: "notice type, chronology or exact target requires review"})
	}
	return nil
}
