// SPDX-License-Identifier: CC0-1.0
// Authored synthetic example. All records and review aliases are fictional.
package library

import "time"

const (
	Text    = "Results\nShade reduced noon canopy temperature by 2 C in plot A."
	Earlier = "Results\nShade reduced noon canopy temperature by 3 C in plot A."
	Capture = "2026-12-10T12:00:00Z"
	Before  = "2026-12-03T12:00:00Z"
)

func ExampleRights() Rights {
	return Rights{Basis: "CC0-1.0", Reviewer: "example", Reviewed: "2026-12-10", Evidence: "synthetic fixture", Attribution: "A. Example", Discover: true, Retrieve: true, Retain: true, Index: true, Display: true, Lab: true, Quote: true, Redistribute: true, Host: true}
}
func (s *Store) Example() (Run, error) {
	if r, e := s.Run("s1"); e == nil {
		return r, nil
	}
	var n int
	if e := s.DB.QueryRow("select count(*) from edition").Scan(&n); e != nil || n > 0 {
		return Run{}, Conflict
	}
	q, e := s.Save(Question{ID: "q1", Revision: 3, Created: Before, Original: "Does shade reduce noon canopy temperature in outdoor plots, and what measurement problems do practitioners report?", Turkish: "Gölgeleme açık tarla koşullarında öğle saatlerinde bitki örtüsü sıcaklığını düşürüyor mu?", Query: "shade canopy temperature", Language: "en", Mode: "any", From: "2024-01-01", To: "2026-12-10", Sources: []string{"crossref", "openalex", "repository", "datacite", "hn_search", "hn_official", "institutional feed"}, Protocol: map[string]string{"include": "comparative outdoor measurements", "exclude": "greenhouse simulations", "basis": "publication date · discussion by creation time", "review": "synthetic, pending independent review"}})
	if e != nil {
		return Run{}, e
	}
	item := func(id, work, title, kind, date, path, native string) Edition {
		return Edition{ID: id, Work: work, Title: title, Kind: kind, Date: date, Basis: "publication", Language: "en", Native: native, Source: "fixture", Link: "https://example.org/" + path, Rights: ExampleRights(), Retrieved: Capture}
	}
	old := item("e1", "wA", "Shade trial in plot A · original", "preprint", "2026-12-01", "preprints/a/v1", "a-v1")
	old.Version = "1"
	old.Retrieved = "2026-12-01T12:00:00Z"
	old.Study = "trial-A"
	c := item("ec", "wC", "Canopy temperature under shade", "article", "2026-11-01", "papers/c", "c")
	c.Note = "Awaiting text · file rights unknown"
	c.Retrieved = Before
	g := item("eg", "wG", "Greenhouse shade simulation", "article", "2026-10-01", "papers/g", "g")
	g.Retrieved = Before
	eds, e := s.Import([]Input{{Meta: old, Text: []byte(Earlier)}, {Meta: c}, {Meta: g}})
	if e != nil {
		return Run{}, e
	}
	asHits := func(items []Edition, at string) []Hit {
		t, _ := time.Parse(time.RFC3339, at)
		var h []Hit
		for _, m := range items {
			h = append(h, HitFor(m, "synthetic route", "", t))
		}
		return h
	}
	_, e = s.Freeze(q, Run{ID: "s0", Created: Before, Mode: "example", Hits: asHits(eds, Before), Sources: []Coverage{{Source: "openalex", Status: "ok", Observed: 3}}})
	if e != nil {
		return Run{}, e
	}
	j := item("ej", "wA", "Shade trial in plot A", "article", "2026-12-09", "papers/j7", "j7")
	j.Version = "journal"
	j.Study = "trial-A"
	j.Note = "Journal wording unchecked"
	a := item("e2", "wA", "Shade trial in plot A, revision", "preprint", "2026-12-01", "preprints/a/v2", "a-v2")
	a.Version = "2"
	a.Supersedes = "e1"
	a.Study = "trial-A"
	a.Note = "A. Example · 2026 · ed. 2 · Results ¶1"
	b := item("eb", "wB", "Shade and noon canopy temperature in plot B", "article", "2025-05-21", "papers/b", "b")
	b.Abstract = "No noon difference was observed in plot B. Sample size and variability were not reported."
	b.Note = "Contrary · abstract only · independence uncertain"
	d := item("d2", "wD", "Noon sensor readings", "dataset", "2026-12-08", "data/d7/v2", "d7.2")
	d.Version = "2"
	d.Note = "Concept d7 · file rights unknown"
	f := item("n7", "n7", "Field team reports cooling", "news", "2026-12-10", "news/n7", "guid:n7")
	f.Note = "Example Institute · secondary report"
	h := item("h7", "h7", "Story 701 · measurement discussion", "story", "2026-12-10T09:00:00Z", "hn/item?id=701", "701")
	h.Basis = "creation"
	reply := item("m702", "h7", "Reply 702 · parent 701", "comment", "2026-12-10T09:15:00Z", "hn/item?id=702", "702")
	reply.Basis = "creation"
	more, e := s.Import([]Input{{Meta: j}, {Meta: a, Text: []byte(Text)}, {Meta: d}, {Meta: f}, {Meta: h}, {Meta: reply}, {Meta: b}, {Meta: a, Text: []byte(Text)}})
	if e != nil {
		return Run{}, e
	}
	var obs []Observation
	for i, m := range append(more, c, g) {
		provider := []string{"crossref", "repository", "datacite", "feed", "hn_search", "hn_official", "crossref", "repository", "crossref", "crossref"}[i]
		o := Observation{ID: "o" + string(JSON(i+1)), Edition: m.ID, Provider: provider, Adapter: "synthetic/1", Native: m.Native, Variant: "en1", Rank: []int{1, 2, 1, 3, 3, 0, 2, 3, 3, 4}[i], Captured: Capture, Fields: map[string]string{"title": m.Title, "link": m.Link, "date": m.Date, "basis": m.Basis, "language": "en", "payload": "authored envelope omitted"}}
		if i == 5 {
			o.Reason = "child lookup"
		}
		if i == 1 {
			o.Updated = "2026-12-10"
		}
		obs = append(obs, o)
	}
	if _, e = s.Record(Event{ID: "sup1", Kind: "notice", Edition: "e1", Action: "superseded", At: Capture, Reviewer: "r1", Reporter: "fixture repository"}); e != nil {
		return Run{}, e
	}
	old.Status = "superseded"
	old.Hash = Hash([]byte(Earlier))
	hits := asHits([]Edition{more[1], more[6], j, old, c, g, d, h, reply, f}, Capture)
	run, e := s.Freeze(q, Run{ID: "s1", Created: Capture, Base: "s0", Mode: "example", Hits: hits, Observations: obs, Sources: []Coverage{
		{Source: "openalex", Status: "throttled", Reason: "429 · retry after 120 s", Attempts: 1, From: Before, To: Capture, Checkpoint: "unchanged"},
		{Source: "crossref", Status: "ok", Observed: 4, Attempts: 1, Request: "query.bibliographic=shade canopy temperature"},
		{Source: "repository", Status: "ok", Observed: 2, Attempts: 1}, {Source: "datacite", Status: "ok", Observed: 1, Attempts: 1},
		{Source: "hn_search", Status: "ok", Observed: 1, Attempts: 1}, {Source: "hn_official", Status: "ok", Observed: 1, Attempts: 1},
		{Source: "institutional feed", Status: "ok", Observed: 1, Attempts: 1}}})
	if e != nil {
		return run, e
	}
	p, e := s.Passage("e2", "Results", -1, 0)
	if e != nil {
		return run, e
	}
	events := []Event{
		{ID: "ev1", Edition: "e2", Kind: "evidence", Quote: p.Quote, Hash: p.Hash, QuoteHash: p.QuoteHash, Locator: &p.Locator, Confirm: true, Scope: "plot A"},
		{ID: "c1", Kind: "claim", Edition: "e2", Claim: "In plot A the revised report describes a 2 C lower noon canopy temperature under shade.", Reason: "Scope limited to this plot. Magnitude elsewhere uncertain.", Stance: "supports", Evidence: []string{"ev1"}},
		{ID: "c2", Kind: "claim", Edition: "eb", Claim: "Plot B reported no noon difference.", Reason: "Contrary result. Methods require review.", Stance: "abstract only"},
		{ID: "c3", Kind: "claim", Edition: "m702", Claim: "Could sensor shielding bias the measurement?", Reason: "Practitioner concern in the context of story 701.", Stance: "discussion"},
		{ID: "c4", Kind: "claim", Claim: "Shade always increases crop yield", Stance: "unsupported", Reason: "Temperature is a different outcome."},
		{ID: "dec1", Kind: "decision", Edition: "eg", Rule: "3", Stage: "title", Action: "exclude", Reason: "wrong setting"},
		{ID: "dec2", Kind: "decision", Edition: "ec", Rule: "3", Stage: "title", Action: "awaiting text", Reason: "permission unknown"},
	}
	for i, v := range [][3]string{{"e2", "supersedes", "e1"}, {"e2", "preprint_of", "ej"}, {"d2", "supplements", "e2"}, {"n7", "reports_on", "ej"}, {"h7", "reports_on", "n7"}, {"m702", "replies_to", "h7"}, {"ej", "same_study", "e2"}} {
		events = append(events, Event{ID: "rel" + string(JSON(i)), Kind: "relation", Edition: v[0], Action: v[1], Target: v[2], Reason: "authored fixture"})
	}
	for _, v := range events {
		v.At = Capture
		v.Reviewer = "r1"
		v.Run = "s1"
		if _, e = s.Record(v); e != nil {
			return run, e
		}
	}
	return run, nil
}
