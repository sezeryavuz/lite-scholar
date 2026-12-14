// SPDX-License-Identifier: Apache-2.0
package validation

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type routeCase struct {
	ID        string
	Size      int `json:"page_size"`
	Providers []struct {
		Source, Origin, Host string
		Pages                [][]string
	}
	Roots []struct {
		ID, Source, Host, Lang, Title string
		Day                           int
	}
	Graph map[string]map[string][]string
}
type threadLabels struct {
	Include []string
	Reasons map[string]string
}

func replayData(t *testing.T) ([]routeCase, map[string]threadLabels) {
	t.Helper()
	var v []routeCase
	var gold map[string]threadLabels
	for _, check := range []struct {
		file, expected string
		target         any
	}{
		{"replay", "50b702833387669a41780fc88753abb34a1f15f758f089a04a3733c4a6018d00", &v},
		{"replay-labels", "fcf4668af059c591e209db25604280fff4df8db9fc5542c124623fc0cf3da0d6", &gold},
	} {
		b, err := os.ReadFile("../../testdata/bench/" + check.file + ".json")
		if err != nil || library.Hash(b) != check.expected || json.Unmarshal(b, check.target) != nil {
			t.Fatal(check.file, "changed")
		}
	}
	if len(v) != 6 || len(gold) != 12 {
		t.Fatal("supplement size")
	}
	return v, gold
}

type metrics map[string]*scores

func (m metrics) record(t *testing.T, q prompt, mode string, list []library.Hit, keys []string) {
	t.Helper()
	name := mode + "-" + strings.Split(q.ID, "-")[1]
	if m[name] == nil {
		m[name] = new(scores)
	}
	p, r := m[name].add(list, keys)
	traceRanking(t, q.ID, mode, list, p, r)
	if mode == "unfiltered-recent" || mode == "fusion" || mode == "discussions" || strings.HasPrefix(mode, "candidate-") {
		t.Logf("%s %s P@10 %d/10 R@20 %d/10", q.ID, mode, p, r)
	}
}

func (m metrics) check(t *testing.T) {
	t.Helper()
	var names []string
	for k := range m {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, name := range names {
		s := m[name]
		if s.Count != 6 || s.Denominator != 60 {
			t.Fatal("incomplete", name, s)
		}
		p, r := float64(s.P10)/60, float64(s.R20)/60
		t.Logf("%s P@10 %d/60 R@20 %d/60 minimum recall %.2f", name, s.P10, s.R20, s.Worst)
		if (strings.HasPrefix(name, "fusion-") || strings.HasPrefix(name, "candidate-fusion-")) && (p < .70 || r < .90 || s.Worst < .70) {
			t.Error("research threshold", name)
		}
		if (strings.HasPrefix(name, "discussions-") || strings.HasPrefix(name, "candidate-discussion-") || strings.HasPrefix(name, "unfiltered-recent-")) && (p < .60 || r < .80 || s.Worst < .70) {
			t.Error("discussion threshold", name)
		}
	}
}

func reviewed(q prompt) library.Question {
	req := library.Question{Original: q.Original, Mode: "ranked", Language: strings.Split(q.ID, "-")[1]}
	for i, lang := range []string{"en", "tr"} {
		req.Variants = append(req.Variants, library.Variant{Language: lang, Concepts: q.Variants[i]})
	}
	return req
}

func ranked(t *testing.T, st *library.Store, q prompt) []library.Hit {
	t.Helper()
	hits, e := st.Search(reviewed(q), 600)
	if e != nil {
		t.Fatal(e)
	}
	return hits
}

func topFamilies(hits []library.Hit) []library.Hit {
	var out []library.Hit
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.Family] {
			continue
		}
		seen[h.Family] = true
		out = append(out, h)
		if len(out) == 20 {
			break
		}
	}
	return out
}

func TestIndependentDiscussion(t *testing.T) {
	cases, keys := replayData(t)
	d, _ := load(t)
	st := db(t)
	var inputs []library.Input
	hosts := map[string]string{}
	for _, topic := range cases {
		if len(topic.Roots) != 20 {
			t.Fatal(topic.ID)
		}
		for _, r := range topic.Roots {
			if hosts[r.Source] != "" && hosts[r.Source] != r.Host {
				t.Fatal("host conflict")
			}
			hosts[r.Source] = r.Host
			inputs = append(inputs, library.Input{Meta: library.Edition{
				ID: r.ID, Native: r.ID, Work: r.ID, Title: r.Title, Kind: "story", Source: r.Source,
				Language: r.Lang, Date: fmt.Sprintf("2026-12-%02d", r.Day), Rights: library.ExampleRights(),
			}})
		}
	}
	editions, err := st.Import(inputs)
	if err != nil {
		t.Fatal(err)
	}
	results := metrics{}
	for _, q := range d.Questions {
		if q.Split != "evaluation" {
			continue
		}
		g := keys[q.ID]
		if len(g.Include) != 10 || len(g.Reasons) != 20 {
			t.Fatal(q.ID)
		}
		// Stress the discussion scores with two explicit date orders. A
		// newest-first feed is not a relevance-ordered discussion provider.
		pool := map[string][]library.Hit{}
		chronology := map[string][]library.Hit{}
		for _, m := range editions {
			pool[m.Source] = append(pool[m.Source], library.HitFor(m, "unfiltered date stress", "", st.Now()))
			if !strings.HasPrefix(m.ID, "D"+strings.Split(q.ID, "-")[0]+"-") {
				continue
			}
			h := library.HitFor(m, "dated root", "", st.Now())
			chronology[m.Source] = append(chronology[m.Source], h)
		}
		if len(chronology) != 2 {
			t.Fatal("source coverage")
		}
		for _, order := range []string{"newest", "oldest"} {
			for _, seq := range chronology {
				slices.SortFunc(seq, func(a, b library.Hit) int {
					if a.Date == b.Date {
						return strings.Compare(a.Edition, b.Edition)
					}
					if order == "newest" {
						return strings.Compare(b.Date, a.Date)
					}
					return strings.Compare(a.Date, b.Date)
				})
			}
			fused := replayCandidates(t, st, q, chronology)
			if len(fused) != 20 {
				t.Fatal("lost dated roots")
			}
			results.record(t, q, "candidate-discussion-"+order, fused, g.Include)
		}
		for _, seq := range pool {
			slices.SortFunc(seq, func(a, b library.Hit) int {
				if a.Date == b.Date {
					return strings.Compare(a.Edition, b.Edition)
				}
				return strings.Compare(b.Date, a.Date)
			})
		}
		all := replayCandidates(t, st, q, pool)
		if len(all) != 120 {
			t.Fatal("incomplete unfiltered pool")
		}
		results.record(t, q, "unfiltered-recent", all, g.Include)
		local := ranked(t, st, q)
		routes := map[string][]library.Hit{"local": local}
		for _, h := range local {
			routes[h.Source] = append(routes[h.Source], h)
		}
		fused := library.Fuse(routes)
		if library.Digest(fused) != library.Digest(library.Fuse(routes)) {
			t.Fatal("tie instability")
		}
		results.record(t, q, "discussions", fused, g.Include)
		results.record(t, q, "discussion-bm25", local, g.Include)
		for _, name := range []string{"community", "forum"} {
			results.record(t, q, name, routes[name], g.Include)
		}
		sources, languages := map[string]bool{}, map[string]bool{}
		for _, h := range topFamilies(fused) {
			if slices.Contains(g.Include, h.Family) {
				sources[hosts[h.Source]] = true
				languages[h.Language] = true
				if h.Lane != "discussion" || h.Study != "" {
					t.Fatal("root became research")
				}
			}
		}
		if len(sources) != 2 || len(languages) != 2 {
			t.Error("missing roots across sources or languages", q.ID)
		}
	}
	results.check(t)
}

func TestFrozenProviderRanks(t *testing.T) {
	cases, _ := replayData(t)
	d, keys := load(t)
	st := db(t)
	var inputs []library.Input
	for i, f := range d.Watch {
		if i%60 >= 40 {
			continue
		}
		inputs = append(inputs, library.Input{Meta: library.Edition{
			ID: f.ID, Work: f.Family, Native: f.ID, Study: f.Study, Title: f.Title, Abstract: f.Abstract, Kind: "article",
			Date: f.Date, Version: f.Edition, Language: f.Lang, Source: "fixture", Rights: library.ExampleRights(),
		}})
	}
	eds, err := st.Import(inputs)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	docs := map[string]library.Hit{}
	for _, m := range eds {
		docs[m.Work] = library.HitFor(m, "authored page", "", clock())
	}
	if len(docs) != 240 {
		t.Fatal("missing held-out input")
	}
	results := metrics{}
	for _, c := range cases {
		if len(c.Providers) != 4 || c.Size != 6 {
			t.Fatal("route shape")
		}
		for _, q := range d.Questions {
			if q.Split != "evaluation" || strings.Split(q.ID, "-")[0] != c.ID {
				continue
			}
			g := keys[q.ID].Research
			votes := map[string][]library.Hit{}
			host := map[string]string{}
			first := map[string]string{}
			var union []library.Hit
			served := map[string]map[string]bool{}
			for _, r := range c.Providers {
				var hits []library.Hit
				served[r.Source] = map[string]bool{}
				for _, page := range r.Pages {
					if len(page) == 0 || len(page) > c.Size {
						t.Error("bad page size")
					}
					for _, id := range page {
						h, ok := docs[id]
						if !ok {
							t.Fatal("identity mismatch", id)
						}
						hits = append(hits, h)
						if first[id] == "" {
							first[id] = r.Source
							union = append(union, h)
						}
						served[r.Source][id] = true
					}
				}
				results.record(t, q, r.Source, hits, g)
				if host[r.Origin] == "" {
					votes[r.Origin] = hits
					host[r.Origin] = r.Host
				} else if host[r.Origin] != r.Host || library.Digest(votes[r.Origin]) != library.Digest(hits) {
					t.Fatal("mirror identity drift")
				}
			}
			for _, r := range c.Providers {
				absolute, added, unique := 0, 0, 0
				for _, family := range g {
					if !served[r.Source][family] {
						continue
					}
					absolute++
					if first[family] == r.Source {
						added++
					}
					found := false
					for other, set := range served {
						if r.Source != other && set[family] {
							found = true
						}
					}
					if !found {
						unique++
					}
				}
				want := map[string][3]int{"broad": {8, 8, 0}, "mirror": {8, 0, 0}, "regional": {5, 1, 1}, "specialist": {5, 1, 1}}
				if [3]int{absolute, added, unique} != want[r.Source] {
					t.Fatal("marginal coverage", q.ID, r.Source, absolute, added, unique)
				}
				if q.ID == "1-en" {
					t.Logf("%s absolute %d order gain %d leave-one-out %d pages %d gain/10 %.1f", r.Source, absolute, added, unique, len(r.Pages), 10*float64(added)/float64(len(r.Pages)))
				}
			}
			liveRecipe := replayCandidates(t, st, q, votes)
			results.record(t, q, "candidate-fusion", liveRecipe, g)
			var inside []library.Hit
			for _, h := range ranked(t, st, q) {
				if first[h.Family] != "" {
					inside = append(inside, h)
				}
			}
			results.record(t, q, "union", union, g)
			results.record(t, q, "provider-only", library.Fuse(votes), g)
			votes["local"] = inside
			fused := library.Fuse(votes)
			results.record(t, q, "fusion", fused, g)
			if library.Digest(fused) != library.Digest(library.Fuse(votes)) {
				t.Fatal("fusion drift")
			}
			langs, origins, studies := map[string]bool{}, map[string]bool{}, map[string]bool{}
			for _, h := range topFamilies(fused) {
				if _, ok := h.Votes["mirror"]; ok {
					t.Fatal("mirror voted twice")
				}
				if !slices.Contains(g, h.Family) {
					continue
				}
				for route := range h.Votes {
					if route != "local" {
						origins[host[route]] = true
					}
				}
				langs[h.Language] = true
				studies[h.Study] = true
			}
			if len(langs) != 2 || len(origins) != 3 || len(studies) != 10 || studies[""] {
				t.Error("coverage or diversity loss", q.ID)
			}
			var seeds []string
			for _, h := range votes["broad"][:3] {
				seeds = append(seeds, h.Family)
			}
			graph, e := library.Expand(seeds, 1, nil, 20, clock, func(id, direction string) ([]string, error) { return c.Graph[id][direction], nil })
			if e != nil || graph.Requests != 9 || len(graph.Frontier) > 0 {
				t.Fatal(e, graph)
			}
			// Preserve all broad results first. The extra pool is recall-only
			// at this stage. The graph never demotes an unseen newcomer.
			extended := slices.Clone(votes["broad"])
			for _, id := range graph.Nodes {
				extended = append(extended, docs[id])
			}
			results.record(t, q, "broad-graph", extended, g)
		}
	}
	results.check(t)
}

// Use the same isolated field scorer and rank accumulator as the simulator.
// The supplied lists contain only observations. No labels are consulted.
func replayCandidates(t *testing.T, st *library.Store, q prompt, lists map[string][]library.Hit) []library.Hit {
	t.Helper()
	ids := []string{}
	candidates := map[string]library.Hit{}
	var rows []library.RankedHit
	for route, list := range lists {
		for i, h := range list {
			if _, ok := candidates[h.Edition]; !ok {
				ids = append(ids, h.Edition)
			}
			candidates[h.Edition] = h
			rows = append(rows, library.RankedHit{Hit: h, Route: route, Rank: i + 1})
		}
	}
	matches, err := st.CandidateMatches(reviewed(q), ids)
	if err != nil || len(matches) != len(ids) {
		t.Fatal(err, len(matches), len(ids))
	}
	for id, h := range candidates {
		rows = append(rows, library.RankedHit{Hit: h, Route: "local", Rank: matches[id].Rank})
	}
	fused := library.FuseRanked(rows)
	slices.Reverse(rows)
	if library.Digest(fused) != library.Digest(library.FuseRanked(rows)) {
		t.Fatal("order-sensitive replay")
	}
	return fused
}
