// SPDX-License-Identifier: Apache-2.0
package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Brief assembles only the reviewer's original statements and confirmed
// passages. It does not infer support, extract facts or run a model.
type Brief struct {
	Schema     string         `json:"schema,omitempty"`
	Run        string         `json:"run,omitempty"`
	Revision   int            `json:"revision"`
	Method     string         `json:"method,omitempty"`
	Coverage   string         `json:"coverage,omitempty"`
	Outcome    string         `json:"outcome,omitempty"`
	Statements []Statement    `json:"statements,omitempty"`
	Pending    []PendingClaim `json:"pending,omitempty"`
	Stop       string         `json:"stop,omitempty"`
	Digest     string         `json:"digest,omitempty"`
}

type Statement struct {
	Conditions string    `json:"conditions,omitempty"`
	Rationale  string    `json:"rationale,omitempty"`
	Methods    string    `json:"methods,omitempty"`
	Claim      string    `json:"claim_id,omitempty"`
	Form       string    `json:"form,omitempty"`
	Text       string    `json:"text,omitempty"`
	Stance     string    `json:"stance,omitempty"`
	Citations  []Binding `json:"citations,omitempty"`
}
type Binding struct {
	Evidence  string  `json:"evidence_id,omitempty"`
	Scope     string  `json:"scope,omitempty"`
	Edition   string  `json:"edition,omitempty"`
	Version   string  `json:"version,omitempty"`
	Source    string  `json:"source,omitempty"`
	Lane      string  `json:"lane,omitempty"`
	Locator   Locator `json:"locator"`
	Hash      string  `json:"sha256,omitempty"`
	Original  string  `json:"original_sha256,omitempty"`
	Quote     string  `json:"quote,omitempty"`
	QuoteHash string  `json:"quote_sha256,omitempty"`
	Warning   string  `json:"warning,omitempty"`
}

type PendingClaim struct {
	Claim   string `json:"claim_id,omitempty"`
	Edition string `json:"edition,omitempty"`
	Stance  string `json:"stance,omitempty"`
}

const briefLimit = 48 << 10

func (v Brief) finish(stop string) Brief {
	if stop != "" {
		v.Stop = stop
		v.Outcome = "insufficient evidence"
		// Do not silently omit a dissenting line and present the rest.
		v.Statements = nil
		v.Pending = nil
	}
	v.Digest = Digest(v)
	return v
}

// Only active events in one frozen run can contribute. Bounding the number
// and bytes before following citations avoids reading an unbounded history.
func (s *Store) briefEvents(ctx context.Context, id string, revision int) ([]Event, map[string]bool, error) {
	rows, e := s.DB.QueryContext(ctx, `select id,kind,edition,length(content),case when length(content)<=65536 then content else X'' end from event
 where seq<=? and kind in ('claim','evidence') and json_extract(cast(content as text),'$.run')=? order by seq limit 129`, revision, id)
	if e != nil {
		return nil, nil, Damaged
	}
	defer rows.Close()
	seen := map[string]Event{}
	prior := map[string]bool{}
	var records []Event
	size := 0
	for rows.Next() {
		var raw []byte
		var ev Event
		var key, kind, edition string
		var n int
		if rows.Scan(&key, &kind, &edition, &n, &raw) != nil {
			return nil, nil, Damaged
		}
		if len(records) >= 128 || n > 64<<10 || size+n > MiB {
			return nil, nil, Capacity
		}
		size += n
		if json.Unmarshal(raw, &ev) != nil || ev.ID != key || ev.Kind != kind || ev.Edition != edition || ev.Run != id {
			return nil, nil, Damaged
		}
		if ev.Prior != "" {
			old, ok := seen[ev.Prior]
			if !ok || old.Kind != ev.Kind || old.Edition != ev.Edition || old.Reviewer != ev.Reviewer {
				return nil, nil, Damaged
			}
			prior[ev.Prior] = true
		}
		seen[key] = ev
		records = append(records, ev)
	}
	if rows.Err() != nil {
		return nil, nil, Damaged
	}
	return records, prior, nil
}

func (s *Store) binding(ev Event, now time.Time) (Binding, error) {
	var b Binding
	if ev.Kind != "evidence" || ev.Reviewer == "" || ev.Locator == nil || len(ev.Regions) > 0 || len(ev.Quote) > 2048 || len(ev.Scope) > 256 || strings.TrimSpace(ev.Scope) == "" {
		return b, Invalid
	}
	m, e := s.Edition(ev.Edition)
	if e != nil || !m.Rights.Quote || !m.Rights.Allows(now) || m.Lane() != "research" && m.Lane() != "data" {
		return b, Denied
	}
	status := m.Warning(now)
	if status != "unchecked" && !strings.HasPrefix(status, "no notice found as of ") {
		return b, Conflict
	}
	if e = s.CheckQuote(ev); e != nil {
		return b, e
	}
	return Binding{Evidence: ev.ID, Scope: ev.Scope, Edition: m.ID, Version: m.Version, Source: m.Source, Lane: m.Lane(),
		Locator: *ev.Locator, Hash: ev.Hash, Original: ev.Original, Quote: ev.Quote, QuoteHash: ev.QuoteHash, Warning: status}, nil
}

// CompileBrief requires the current review revision. A saved old draft is
// never a reason to bypass more recent corrections or withdrawn rights.
func (s *Store) CompileBrief(ctx context.Context, id string, revision int) (Brief, error) {
	var v Brief
	if s.Profile.Version != "local/1" {
		return v, Denied
	}
	if revision != s.Revision() {
		return v, Conflict
	}
	run, e := s.Run(id)
	if e != nil {
		return v, e
	}
	v = Brief{Schema: "brief/1", Run: id, Revision: revision, Method: "reviewer statements with inspected passages", Outcome: "insufficient evidence", Coverage: run.Status}
	for _, c := range run.Sources {
		if c.Source == "rights" && c.Status == "denied" {
			return v.finish("access changed"), nil
		}
	}
	if run.Status == "failed" {
		return v.finish("no successful coverage"), nil
	}
	visible := map[string]bool{}
	for _, h := range run.Hits {
		visible[h.Edition] = true
	}
	records, prior, e := s.briefEvents(ctx, id, revision)
	if e == Capacity {
		return v.finish("review context limit"), nil
	}
	if e != nil {
		return Brief{}, e
	}
	evidence := map[string]Event{}
	for _, ev := range records {
		if ev.Kind == "evidence" && !prior[ev.ID] {
			evidence[ev.ID] = ev
		}
	}
	support, dissent := false, false
	quotes, bindings := 0, 0
	for _, claim := range records {
		if claim.Kind != "claim" || prior[claim.ID] {
			continue
		}
		if ctx.Err() != nil {
			return Brief{}, Conflict
		}
		if claim.Edition != "" && !visible[claim.Edition] {
			return v.finish("edition unavailable"), nil
		}
		if len(v.Pending)+len(v.Statements) >= 12 {
			return v.finish("review context limit"), nil
		}
		var m Edition
		if claim.Edition != "" {
			m, e = s.Edition(claim.Edition)
			if e != nil {
				return v.finish("edition unavailable"), nil
			}
		}
		if !claimContext(claim, m) {
			return v.finish("claim needs review"), nil
		}
		switch claim.Stance {
		case "supports":
			support = true
		case "challenges":
			dissent = true
		case "mixed":
			support, dissent = true, true
		case "discussion", "abstract only", "unresolved", "unsupported":
			v.Pending = append(v.Pending, PendingClaim{claim.ID, claim.Edition, claim.Stance})
			continue
		default:
			return Brief{}, Damaged
		}
		if !one(claim.Form, "", "paraphrase", "interpretation") || claim.Reviewer == "" || len(claim.Evidence) == 0 || len(claim.Claim) > 1024 || strings.TrimSpace(claim.Claim) == "" {
			return v.finish("missing or oversized claim"), nil
		}
		line := Statement{Claim: claim.ID, Text: claim.Claim, Form: claim.Form, Stance: claim.Stance,
			Conditions: claim.Conditions, Rationale: claim.Reason, Methods: claim.Methods}
		if line.Form == "" {
			line.Form = "interpretation"
		}
		used := map[string]bool{}
		for _, ref := range claim.Evidence {
			ev, ok := evidence[ref]
			if !ok || used[ref] || ev.Edition != claim.Edition || ev.Run != id {
				return v.finish("citation unavailable or revised"), nil
			}
			used[ref] = true
			bindings++
			quotes += len(ev.Quote)
			if bindings > 24 || quotes > 8192 {
				return v.finish("citation context limit"), nil
			}
			if ctx.Err() != nil {
				return Brief{}, Conflict
			}
			b, e := s.binding(ev, s.Now())
			if e != nil {
				return v.finish("citation needs review"), nil
			}
			line.Citations = append(line.Citations, b)
		}
		v.Statements = append(v.Statements, line)
	}
	switch {
	case support && dissent:
		v.Outcome = "conflicting evidence"
	case support:
		v.Outcome = "support recorded"
	case dissent:
		v.Outcome = "counterevidence recorded"
	}
	if s.Revision() != revision || ctx.Err() != nil {
		return Brief{}, Conflict
	}
	now := s.Now()
	for _, line := range v.Statements {
		for _, c := range line.Citations {
			m, err := s.Edition(c.Edition)
			if err != nil || !m.Rights.Quote || !m.Rights.Allows(now) || m.Warning(now) != c.Warning || c.Hash != m.Hash || c.Original != m.Original {
				return Brief{}, Conflict
			}
		}
	}
	if len(JSON(v)) > briefLimit-100 {
		return v.finish("output limit"), nil
	}
	return v.finish(""), nil
}
