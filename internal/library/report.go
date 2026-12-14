package library

import (
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/document"
)

// Reporting is descriptive. The search strategy and observation details
// remain private unless policy expressly permits a separate disclosure.
func searchReport(r Run, q Question, events []Event, revision int, local bool) map[string]any {
	totals := map[string]int{}
	pages := map[string]int{}
	attempts := 0
	sampled := map[string]bool{}
	for _, entry := range r.Sources {
		if entry.Source == "local" && entry.Operation == "attachment" {
			continue
		}
		totals[entry.Source] += entry.Observed
		pages[entry.Source]++
		attempts += entry.Attempts
		if entry.Operation == "feed" || entry.Clock == "sample" {
			sampled[entry.Source] = true
		}
	}
	families := map[string]bool{}
	studies := map[string]bool{}
	manual := 0
	for _, h := range r.Hits {
		if h.SelectedFile {
			manual++
			continue
		}
		families[h.Lane+"/"+h.Family] = true
		if h.Study != "" && h.Lane == "research" {
			studies[h.Study] = true
		}
	}
	decisions := map[string]string{}
	prior := map[string]bool{}
	for _, e := range events {
		if e.Prior != "" {
			prior[e.Prior] = true
		}
	}
	for _, e := range events {
		if prior[e.ID] || e.Blind || e.Kind != "decision" && e.Kind != "adjudication" {
			continue
		}
		decisions[e.Edition+"/"+e.Stage] = e.Action
	}
	counts := map[string]int{}
	for _, action := range decisions {
		counts[action]++
	}
	report := map[string]any{
		"schema":                                 "search-report/1",
		"execution":                              r.Mode,
		"started":                                r.Created,
		"review_revision":                        revision,
		"strategy_review":                        "pending",
		"browsing":                               "none",
		"registry_search":                        "none",
		"contacts":                               "none",
		"citation_search":                        "none",
		"simultaneous_search":                    "none",
		"published_filters":                      "none declared",
		"adaptation":                             "authored local strategy",
		"databases":                              r.Sources,
		"raw_counts":                             totals,
		"route_segments":                         pages,
		"sample_or_feed":                         sampled,
		"attempts":                               attempts,
		"observations":                           len(r.Observations),
		"editions":                               len(r.Hits),
		"families_at_retrieval":                  len(families),
		"linked_study_units_at_retrieval":        len(studies),
		"screening_actions_by_edition_and_stage": counts,
		"deduplication":                          "source + edition + material fingerprint/1 · one vote per route and family",
		"ranking":                                r.Recipe,
		"tie_break":                              "within lane by descending score then family and edition ID",
		"update":                                 "new immutable snapshot on a new grant or local run",
		"complete_for_selected_routes":           r.Complete,
		"limitations":                            "Counts describe the permitted snapshot. Gaps, sampling and unreviewed study dependencies limit interpretation.",
	}
	if r.Mode == "local" {
		report["tie_break"] = "ascending BM25 then edition ID, or edition ID for literal and identifier modes"
	}
	if r.Mode == "attachment" {
		report["tie_break"] = "retained order followed by unranked local file selections"
		report["selected_local_files"] = manual
		report["editions_at_retrieval"] = len(r.Hits) - manual
	}
	if r.Mode == "example" {
		report["tie_break"] = "authored order"
	}
	if local {
		report["query_revision"] = q.Revision
		report["exact_strategy_payload"] = "strategy"
		report["applied_limits"] = map[string]any{"from": q.From, "to": q.To, "language": q.Language, "rules": q.Protocol}
		if q.Filters != nil {
			report["filters"] = q.Filters
		}
		report["windows"] = r.Windows
		if r.Graph != nil {
			report["citation_search"] = r.Graph
		}
		if r.Context != nil {
			report["discussion_context"] = r.Context.Mode
		}
	} else {
		report["strategy_review"] = "private details withheld"
		report["adaptation"] = "omitted"
		report["citation_search"] = "omitted"
		report["observations"] = "individual records omitted"
		report["screening_actions_by_edition_and_stage"] = "omitted"
	}
	return report
}

func (b Bundle) control() map[string]any {
	return map[string]any{"request": b.Request, "schema": b.Schema, "serializer": "UTF-8 sorted keys LF/1", "omissions": b.Omissions}
}

// VerifyBytes uses a trusted whole-file digest when supplied. Reading a file
// on its own checks internal consistency only. The returned summary contains
// no titles, queries, identifiers or text.
func VerifyBytes(data []byte, expected string) (map[string]any, error) {
	if len(data) == 0 || len(data) > 64*MiB || expected != "" && Hash(data) != expected {
		return nil, Damaged
	}
	var b Bundle
	if Decode(data, &b) != nil || !Verify(b, b.Manifest) || Hash(Canonical(b)) != Hash(data) {
		return nil, Damaged
	}
	var run Run
	var events []Event
	if json.Unmarshal(JSON(b.Payloads["run"]), &run) != nil || json.Unmarshal(JSON(b.Payloads["reviews"]), &events) != nil || run.ID != b.Request.Run {
		return nil, Damaged
	}
	hits := map[string]Hit{}
	for _, h := range run.Hits {
		if h.Edition == "" || hits[h.Edition].Edition != "" {
			return nil, Damaged
		}
		hits[h.Edition] = h
	}
	declared := 0
	for _, o := range b.Omissions {
		if o == omittedQuote {
			declared++
		}
	}
	local := b.Request.Audience == "local"
	if _, present := b.Payloads["disclosure"]; present && (local || !checkHandoff(b, run, events)) {
		return nil, Damaged
	}
	var provenance map[string]struct {
		Hash       string  `json:"sha256"`
		Permission *Rights `json:"permission"`
	}
	if local && declared > 0 && json.Unmarshal(JSON(b.Payloads["provenance"]), &provenance) != nil {
		return nil, Damaged
	}
	quotes := 0
	checked := map[string]Event{}
	for _, v := range events {
		if !regionLinks(v, func(id string) (Event, bool) { prior, ok := checked[id]; return prior, ok }) {
			return nil, Damaged
		}
		if v.Kind != "evidence" {
			continue
		}
		if v.ID == "" || checked[v.ID].ID != "" {
			return nil, Damaged
		}
		checked[v.ID] = v
		if !coherentLocator(v.Locator, v.Quote) || v.Hash == "" || hits[v.Edition].Hash != v.Hash {
			return nil, Damaged
		}
		if v.Quote == "" && !v.Confirm {
			h, err := hex.DecodeString(v.QuoteHash)
			l := v.Locator
			entry := provenance[v.Edition]
			if declared == 0 || err != nil || len(h) != 32 ||
				Digest(*l) != Digest(omittedLocator(*l)) || v.Note != "" || v.Scope != "" ||
				local && (entry.Hash != v.Hash || entry.Permission == nil || entry.Permission.Quote) {
				return nil, Damaged
			}
			declared--
			continue
		}
		if !v.Confirm || v.Quote == "" || Hash([]byte(v.Quote)) != v.QuoteHash || strings.Contains(v.Quote, "\f") {
			return nil, Damaged
		}
		if v.Locator.Reading != nil && (b.Request.Audience != "local" || !reflect.DeepEqual(v.Locator.Reading, document.ReadingMap([]byte(v.Quote)))) {
			return nil, Damaged
		}
		quotes++
	}
	if declared != 0 {
		return nil, Damaged
	}
	return map[string]any{"sha256": Hash(data), "manifest": b.Manifest, "payloads": len(b.Payloads), "matched_external_digest": expected != "", "edition_count": len(hits), "quote_digests": quotes, "coverage_complete": run.Complete, "review_revision": b.Request.Revision, "audience": b.Request.Audience}, nil
}
