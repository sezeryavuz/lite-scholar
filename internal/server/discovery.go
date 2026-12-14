// SPDX-License-Identifier: Apache-2.0
package server

import (
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

// A progress view belongs to one session and one reviewed request. It is
// not a persisted result or a bearer capability.
type arrival struct {
	source, operation, status, reason string
	page, attempts, observed          int
	ids                               []string
}
type discoveryView struct {
	digest string
	active bool
	local  []string
	pages  []arrival
}

func (v *discoveryView) record(c library.Coverage, ids []string) {
	v.pages = append(v.pages, arrival{source: c.Source, operation: c.Operation, page: c.Page, attempts: c.Attempts, status: c.Status, reason: c.Reason, observed: c.Observed, ids: slices.Clone(ids)})
}

func (s *Server) arrivals(p *Principal) M {
	view := p.discovery
	if view == nil || !view.active && (p.plan != view.digest || !s.Store.Now().Before(p.planTTL)) {
		return M{"state": "idle"}
	}
	entries := func(ids []string) []M {
		items := []M{}
		for _, id := range ids {
			m, e := s.Store.Edition(id)
			if e == nil && m.Rights.Index {
				items = append(items, M{"edition": id, "title": m.Title, "language": m.Language, "lane": m.Lane(), "date": m.Date})
				if len(items) == 5 {
					break
				}
			}
		}
		return items
	}
	state := "preview"
	if view.active {
		state = "provisional"
	}
	pages := []M{}
	for _, a := range view.pages {
		pages = append(pages, M{"source": a.source, "operation": a.operation, "page": a.page, "attempts": a.attempts, "state": a.status, "reason": a.reason, "observed": a.observed, "items": entries(a.ids)})
	}
	return M{"state": state, "digest": view.digest, "local": entries(view.local), "pages": pages}
}

// Quote every operation against the same ledger snapshot. Route windows
// cannot be added together. The approved pool limits are shared.
func (s *Server) reviewDiscovery(p *Principal, sc provider.Scenario, plan []provider.Template, scope string, sim library.Question, preserved int) (int, M) {
	requests := make([]policy.Request, 0, len(plan))
	var first, files, units int
	for _, t := range plan {
		requests = append(requests, t.Admission(provider.Grant{Limits: policy.Default(), Manual: true, File: t.File}))
		if t.File {
			files++
		} else {
			first++
		}
		units += t.Credits
	}
	status, windows, e := s.Ledger.Quote(requests)
	if e != nil {
		return errResult(e)
	}
	file := sc.CopyPreview(plan)
	if file != nil && file.Action != "transfer" {
		files = 0
		for i, route := range plan {
			if !route.File {
				continue
			}
			why := "local recheck only"
			if file.Action == "withhold" {
				why = "file withheld"
			}
			windows[i] = policy.Forecast{Pool: "file", Stop: why}
		}
	}
	digest := disclosureDigest(p, sc, plan, scope, status)
	local, e := s.Store.Search(sim, 5)
	if e != nil {
		return errResult(e)
	}
	view := &discoveryView{digest: digest}
	for _, h := range local {
		view.local = append(view.local, h.Edition)
	}
	p.plan = digest
	p.planTTL = s.Store.Now().Add(5 * time.Minute)
	p.discovery = view
	maxCalls := min(status.Limits.Attempts, status.Remaining.Daily)
	maxBytes := min(status.Limits.Bytes, status.Remaining.DailyBytes)
	budget := M{"initial_metadata": first, "initial_units": units, "confirmed_files": files,
		"run_attempts": maxCalls, "run_bytes": maxBytes, "file_limit": min(status.Limits.FileBytes, status.FileBytes),
		"file_slots": status.Remaining.Downloads, "daily_attempts": status.Remaining.Daily, "daily_bytes": status.Remaining.DailyBytes,
		"included_units": status.Remaining.Credits, "reset": status.Reset, "metadata_seconds": 60, "confirmation_seconds": 60}
	response := M{"digest": digest, "templates": plan, "page_limit": sc.Depth(), "older": sc.Older(), "preserved_pages": preserved, "windows": windows, "budget": budget, "external_requests": 0, "simulation": true, "payable_usd": 0}
	if file != nil {
		response["file_review"] = file
	}
	return 200, response
}

func disclosureDigest(p *Principal, sc provider.Scenario, plan []provider.Template, scope string, v policy.Status) string {
	// Bind the selected operation rules without including volatile counters.
	// Capacity is rechecked on every new lease.
	rules := map[string][2]policy.Rule{}
	for _, id := range sc.Sources {
		rules[id] = [2]policy.Rule{v.Operator.Routes[id], v.Preferences[id]}
	}
	return library.Digest([]any{p.Library, p.Actor, sc, plan, sc.CopyPreview(plan), scope, v.Limits, rules})
}

// A preview may compare an existing edition's title, creators and warnings.
// Never copy them into the idempotency journal. A retry can rederive the
// exact view for the same request while it is still visible and unchanged.
func (s *Server) replayCopy(p *Principal, b []byte, proof any) (*provider.CopyReview, error) {
	expected, ok := proof.(string)
	if !ok || p.Role != "owner" || p.CSRF == "" {
		return nil, library.Denied
	}
	var in simulation
	if library.Decode(b, &in) != nil || in.Confirm != "" {
		return nil, library.Invalid
	}
	sc, err := in.Scenario.ForRecovery(s.Store)
	if err != nil {
		return nil, err
	}
	routes, _, err := sc.Pending()
	if err != nil {
		return nil, err
	}
	file := sc.CopyPreview(routes)
	if file == nil || library.Digest(file) != expected || provider.ScopeDigest(sc.Sources, s.Store.Now()) == "" {
		return nil, library.Denied
	}
	return file, nil
}
