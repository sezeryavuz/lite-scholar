// SPDX-License-Identifier: Apache-2.0
package server

import "github.com/sezeryavuz/lite-scholar/internal/library"

// A finding cites saved evidence IDs. It cannot supply its own quotation,
// source digest, author, timestamp or verification status.
type claimRequest struct {
	Run        string   `json:"run"`
	Edition    string   `json:"edition,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Prior      string   `json:"prior,omitempty"`
	Form       string   `json:"form,omitempty"`
	Claim      string   `json:"claim"`
	Stance     string   `json:"stance"`
	Reason     string   `json:"reason"`
	Conditions string   `json:"conditions,omitempty"`
	Methods    string   `json:"methods,omitempty"`
	Note       string   `json:"note,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
}

func (s *Server) saveClaim(p *Principal, b []byte) (int, M) {
	var v claimRequest
	if library.Decode(b, &v) != nil || v.Kind != "" && v.Kind != "claim" {
		return errResult(library.Invalid)
	}
	ev, e := s.Store.Record(library.Event{Run: v.Run, Edition: v.Edition, Kind: "claim", Reviewer: p.Actor, Prior: v.Prior, Form: v.Form, Claim: v.Claim,
		Stance: v.Stance, Reason: v.Reason, Conditions: v.Conditions, Methods: v.Methods, Note: v.Note, Evidence: v.Evidence})
	if e != nil {
		return errResult(e)
	}
	return 201, M{"id": ev.ID, "revision": s.Store.Revision()}
}

func describeClaim(model M) {
	model["additionalProperties"] = false
	model["required"] = []string{"run", "claim", "stance", "reason"}
	p := model["properties"].(M)
	p["kind"].(M)["const"] = "claim"
	p["form"].(M)["enum"] = []string{"interpretation", "paraphrase"}
	p["stance"].(M)["enum"] = []string{"supports", "challenges", "mixed", "unresolved", "unsupported", "abstract only", "discussion"}
	p["conditions"].(M)["description"] = "Original population, setting, measurement and timing limits. At most 512 UTF-8 bytes."
	p["methods"].(M)["description"] = "Reviewer observation about the method. At most 2048 UTF-8 bytes. No independent approval is implied."
	p["note"].(M)["description"] = "Private reviewer note. Omitted from cited summaries and shareable exports."
	p["evidence"].(M)["uniqueItems"] = true
	for _, key := range []string{"run", "claim", "reason", "edition", "prior"} {
		p[key].(M)["minLength"] = 1
	}
	cited := M{"required": []string{"edition", "evidence"}, "properties": M{"evidence": M{"minItems": 1}}}
	model["allOf"] = []M{
		{"if": M{"properties": M{"stance": M{"enum": []string{"supports", "challenges", "mixed"}}}}, "then": cited},
		{"if": M{"required": []string{"form"}, "properties": M{"form": M{"const": "paraphrase"}}}, "then": cited},
		{"if": M{"required": []string{"evidence"}, "properties": M{"evidence": M{"minItems": 1}}}, "then": M{"required": []string{"edition"}}},
		{"if": M{"properties": M{"stance": M{"enum": []string{"abstract only", "discussion"}}}}, "then": M{"required": []string{"edition"}}},
		{"if": M{"properties": M{"stance": M{"const": "abstract only"}}}, "then": M{"properties": M{"evidence": M{"maxItems": 0}}}},
	}
}
