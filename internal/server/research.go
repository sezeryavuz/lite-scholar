// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

// Only the owner can create a grant. Each exact request is spent once.
// Store the approved destinations, ceilings and a digest of the intent in
// the session. No credential, expression, file grant or provider key passes.
type approvedResearch struct {
	rules   string
	query   string
	options provider.Research
}

func (s *Server) approveResearch(in []provider.Research, p *Principal, owner *Principal) bool {
	if len(in) == 0 {
		return !p.allows("research:public")
	}
	if !p.satisfies("research:public and discovery:run") || p.allowedPlan != "" || len(in) > 8 || s.MetadataOnly {
		return false
	}
	p.approved = map[string]approvedResearch{}
	for _, r := range in {
		if r.Query == "" || r.Confirm != "" || r.Base != "" || r.Local || len(r.Sources) == 0 || r.Requests < 1 || r.Bytes < 1 || r.Seconds < 5 {
			return false
		}
		for _, v := range owner.inputs {
			if bytes.Contains(library.JSON(r), v.value) {
				return false
			}
		}
		sel, e := r.Select(s.Connections, s.Store.Now(), nil)
		if e != nil || len(sel.Gaps) > 0 || len(sel.Plan.Routes) == 0 {
			return false
		}
		for _, a := range sel.Plan.Routes {
			if provider.NeedsInput(a.Provider) || len(owner.inputs[a.Provider].value) > 0 {
				return false
			}
		}
		rules, e := s.searchPolicy(sel)
		if e != nil {
			return false
		}
		id := library.Digest(r)
		if _, ok := p.approved[id]; ok {
			return false
		}
		query := library.Digest(r.Query)
		r.Query = ""
		p.approved[id] = approvedResearch{rules, query, r}
	}
	return true
}

func (s *Server) searchPolicy(sel provider.Selection) (string, error) {
	routes, e := sel.Plan.Templates(s.Connections, s.Store.Now())
	if e != nil {
		return "", e
	}
	st, e := s.Ledger.Status()
	if e != nil {
		return "", e
	}
	return library.Digest([]any{routes, st.Operator, st.Preferences, st.Limits, s.Store.Profile, s.generation, sel.Gaps, sel.Limits, sel.Seconds}), nil
}

func (s *Server) research(p *Principal, b []byte) (int, M) {
	var in provider.Research
	if library.Decode(b, &in) != nil {
		return errResult(library.Invalid)
	}
	now := s.Store.Now()
	p.expireInputs(now)
	values := map[string]bool{}
	for id, v := range p.inputs {
		if bytes.Contains(b, v.value) || bytes.Contains(library.JSON(in), v.value) {
			return errResult(library.Denied)
		}
		values[id] = true
	}
	confirm := in.Confirm
	in.Confirm = ""
	id := library.Digest(in)
	public := p.Role == "owner"
	if p.Role != "owner" {
		// A bare question may select one exact authorization. Never fill
		// in defaults on a partial override or guess between grants.
		if id == library.Digest(provider.Research{Query: in.Query}) {
			query := library.Digest(in.Query)
			found := false
			for key, a := range p.approved {
				if a.query != query {
					continue
				}
				if found {
					return 403, M{"error": M{"code": "ambiguous_research_grant"}}
				}
				found = true
				question := in.Query
				in = a.options
				in.Query = question
				id = key
			}
		}
		if _, ok := p.approved[id]; ok && !in.Local {
			public = true
		} else if len(in.Sources) > 0 || in.Citations || in.BalanceDOI != "" || !in.Local && p.allows("research:public") {
			return 403, M{"error": M{"code": "public_query_not_granted"}}
		}
	}
	if !public || s.MetadataOnly {
		if s.MetadataOnly && (len(in.Sources) > 0 || in.Citations || in.BalanceDOI != "") {
			return 403, M{"error": M{"code": "metadata_only"}}
		}
		in.Local = true
	}
	sel, err := in.Select(s.Connections, now, values)
	if err != nil {
		return 422, M{"error": M{"code": "check_terms_identifier_and_limits"}}
	}
	q := sel.Question
	plan := sel.Plan
	request := in
	request.Base = ""
	request.Resume = false
	q.Protocol = map[string]string{"research": string(library.JSON(request))}
	if in.Base != "" {
		base, err := s.Store.Run(in.Base)
		if err != nil {
			return errResult(err)
		}
		old, err := s.Store.Question(base.Question)
		if err != nil || old.Protocol["research"] != q.Protocol["research"] {
			return errResult(library.Conflict)
		}
		q = old
		plan.Question = q.ID
		if len(plan.Routes) > 0 && base.DiscoveryDigest != plan.Identity() || len(plan.Routes) == 0 && (base.Mode != "local" || in.Resume) {
			return errResult(library.Conflict)
		}
	}
	labels := []string{}
	if len(plan.Routes) > 0 {
		rules, e := s.searchPolicy(sel)
		if e != nil {
			return 503, M{"error": M{"code": "accounting_or_policy_unavailable"}}
		}
		var recipients []string
		for _, route := range plan.Routes {
			if !slices.Contains(recipients, route.Provider) {
				recipients = append(recipients, route.Provider)
			}
			if values[route.Provider] && !slices.Contains(labels, route.Provider) {
				labels = append(labels, route.Provider)
			}
		}
		if p.Role == "owner" {
			if confirm == "" {
				digest := library.Digest([]any{library.ID("review"), id, rules, p.Actor, p.Library})
				p.disclosure = disclosure{digest, rules, id, now.Add(5 * time.Minute)}
				return 200, M{"state": "review", "confirm": digest, "expires": p.disclosure.until, "terms": q.Query, "providers": recipients, "inputs": labels, "requests": sel.Limits.Attempts, "bytes": sel.Limits.Bytes, "seconds": sel.Seconds, "gaps": sel.Gaps, "routes": plan.Routes, "payable_usd": 0}
			}
			d := p.disclosure
			if confirm != d.digest || id != d.request || rules != d.policy || !now.Before(d.until) {
				return 409, M{"error": M{"code": "preview_changed_or_expired"}}
			}
		} else if confirm != "" || p.approved[id].rules != rules || len(labels) != 0 {
			return errResult(library.Denied)
		}
		if s.running != nil || s.stopping {
			return 409, M{"error": M{"code": "discovery_busy"}}
		}
	} else if confirm != "" || p.Role != "owner" && public {
		return errResult(library.Conflict)
	}
	if q.ID == "" {
		q, err = s.Store.Save(q)
		if err != nil {
			return errResult(err)
		}
	}
	plan.Question = q.ID
	if len(plan.Routes) == 0 {
		hits, c, e := sel.Local(s.Store, q)
		if e != nil {
			return errResult(e)
		}
		r := library.Run{Mode: "local", Base: in.Base, Hits: hits, Sources: append([]library.Coverage{c}, sel.Gaps...)}
		sel.Trim(&r)
		r, e = s.Store.Freeze(q, r)
		if e != nil {
			return errResult(e)
		}
		return 200, M{"state": "complete", "run": r.ID, "question": q.ID, "total": len(r.Hits), "coverage_complete": r.Complete, "sources": r.Sources}
	}
	code, out := s.beginDiscovery(p, plan, q, labels, &sel)
	if code == 202 {
		delete(p.approved, id)
		out["question"] = q.ID
	}
	return code, out
}
