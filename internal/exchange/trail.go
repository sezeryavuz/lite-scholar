// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"encoding/hex"
	"encoding/json"
	"regexp"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Trail indexes the verified file. Keep questions, notes, reviewer aliases,
// quotations and full texts out of the index. The original evidence export
// remains necessary to replay a study.
type Trail struct {
	SourceDigest string    `json:"export_sha256"`
	Manifest     string    `json:"manifest"`
	Audience     string    `json:"audience"`
	Revision     int       `json:"revision"`
	Complete     bool      `json:"coverage_complete"`
	Editions     []Edition `json:"editions"`
	Links        []Link    `json:"links,omitempty"`
	Omissions    []string  `json:"omissions,omitempty"`
}
type Edition struct {
	Key         string `json:"citation_key"`
	ID          string `json:"edition"`
	Family      string `json:"work,omitempty"`
	Study       string `json:"study,omitempty"`
	Source      string `json:"source"`
	Alias       string `json:"source_id,omitempty"`
	Lane        string `json:"lane"`
	Digest      string `json:"sha256,omitempty"`
	Status      string `json:"status"`
	OmittedLink string `json:"omitted_link,omitempty"`
	Attribution string `json:"attribution,omitempty"`
}
type Link struct {
	Event       string   `json:"event"`
	Kind        string   `json:"kind"`
	Edition     string   `json:"edition"`
	Action      string   `json:"action,omitempty"`
	Target      string   `json:"target,omitempty"`
	Cites       []string `json:"cites,omitempty"`
	QuoteDigest string   `json:"quote_sha256,omitempty"`
}

var discussion = regexp.MustCompile(`^https://example\.org/hn/item\?id=[1-9][0-9]{0,15}$`)

func digest(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil
}
func (t *Trail) valid(rows []Citation) bool {
	if !digest(t.SourceDigest) || !digest(t.Manifest) || t.Audience != "local" && t.Audience != "share" || t.Revision < 0 || len(rows) != len(t.Editions) {
		return false
	}
	seen := map[string]bool{}
	for i, v := range t.Editions {
		if v.ID == "" || seen[v.ID] || v.Key != rows[i].citationKey() || v.Digest != "" && !digest(v.Digest) || v.Alias != "" && t.Audience == "share" {
			return false
		}
		if v.OmittedLink != "" && (v.Source != "fixture" || !discussion.MatchString(v.OmittedLink) || rows[i].URL != "" || rows[i].Type != "story" && rows[i].Type != "comment") {
			return false
		}
		seen[v.ID] = true
	}
	for _, v := range t.Links {
		if v.Event == "" || v.Edition != "" && !seen[v.Edition] || v.QuoteDigest != "" && !digest(v.QuoteDigest) {
			return false
		}
		switch v.Kind {
		case "relation", "evidence", "notice", "claim", "decision":
		default:
			return false
		}
	}
	return true
}

func Evidence(data []byte, trusted string) ([]json.RawMessage, *Trail, error) {
	if !digest(trusted) || !library.JSONWithin(data, 3_000_000) {
		return nil, nil, library.Invalid
	}
	if _, e := library.VerifyBytes(data, trusted); e != nil {
		return nil, nil, e
	}
	var b library.Bundle
	if library.Decode(data, &b) != nil {
		return nil, nil, library.Damaged
	}
	t := &Trail{SourceDigest: trusted, Manifest: b.Manifest, Audience: b.Request.Audience, Revision: b.Request.Revision, Omissions: b.Omissions}
	var records []json.RawMessage
	var run library.Run
	var events []library.Event
	var warnings map[string]string
	var public struct {
		Credits map[string]string `json:"credits"`
	}
	var local map[string]struct {
		Permission library.Rights `json:"permission"`
	}
	for name, dest := range map[string]any{"run": &run, "reviews": &events, "csl-json": &records, "warnings": &warnings, "provenance": &local, "disclosure": &public} {
		if json.Unmarshal(library.JSON(b.Payloads[name]), dest) != nil {
			return nil, nil, library.Damaged
		}
	}
	if len(records) != len(run.Hits) || len(records) > maxRows || len(records) == 0 || t.Audience == "share" && b.Payloads["disclosure"] == nil {
		return nil, nil, library.Invalid
	}
	if localTypes(records) != nil {
		return nil, nil, library.Damaged
	}
	t.Complete = run.Complete
	for i, h := range run.Hits {
		v := Edition{ID: h.Edition, Family: h.Family, Study: h.Study, Source: h.Source, Alias: h.Native, Lane: h.Lane, Digest: h.Hash, Status: warnings[h.Edition], Attribution: public.Credits[h.Edition]}
		if t.Audience == "local" {
			v.Attribution = local[h.Edition].Permission.Attribution
		}
		if h.Source == "fixture" && discussion.MatchString(h.Link) {
			var obj map[string]json.RawMessage
			var url string
			if json.Unmarshal(records[i], &obj) != nil || json.Unmarshal(obj["URL"], &url) != nil || url != h.Link {
				return nil, nil, library.Damaged
			}
			v.OmittedLink = h.Link
			delete(obj, "URL")
			records[i] = library.JSON(obj)
		}
		c, e := citation(records[i])
		if e != nil || c.Title != h.Title || c.URL != h.Link && v.OmittedLink == "" {
			return nil, nil, library.Damaged
		}
		v.Key = c.citationKey()
		t.Editions = append(t.Editions, v)
	}
	for _, e := range events {
		switch e.Kind {
		case "relation", "evidence", "notice", "claim", "decision":
			t.Links = append(t.Links, Link{e.ID, e.Kind, e.Edition, e.Action, e.Target, e.Evidence, e.QuoteHash})
		}
	}
	checked, e := inspect(records)
	if e != nil || !t.valid(checked) {
		return nil, nil, library.Damaged
	}
	return records, t, nil
}
