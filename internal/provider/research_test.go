// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/http"
	"strings"
	"testing"
)

func TestUnifiedDiscovery(t *testing.T) {
	e, _, clock := connectedFixture(t, "crossref,arxiv,datacite,pubmed,openalex")
	var starts int
	e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
		starts++
		switch r.Host {
		case "api.crossref.org":
			if r.URL.Query().Get("query.bibliographic") != "exoplanet atmospheres" {
				t.Fatal("terms")
			}
			return scholarlyReply(`{"status":"ok","message-type":"work-list","message":{"total-results":2,"items":[` + journalRow + "," + journalRow + `]}}`), nil
		case "export.arxiv.org":
			if r.URL.Query().Get("search_query") != "all:exoplanet AND all:atmospheres" {
				t.Fatal("translation")
			}
			return scholarlyReply(atomHead + atomItem + "</feed>"), nil
		case "api.datacite.org":
			v := scholarlyReply("")
			v.StatusCode = 429
			return v, nil
		default:
			t.Fatal("unexpected destination")
		}
		return nil, nil
	})
	sel, err := (Research{Query: "Exoplanet atmospheres? exoplanet", Requests: 3}).Select(e.Connections, clock.now(), nil)
	if err != nil || len(sel.Plan.Routes) != 3 || len(sel.Gaps) != 2 {
		t.Fatal(err, sel.Gaps)
	}
	q, err := e.Store.Save(sel.Question)
	if err != nil {
		t.Fatal(err)
	}
	sel.Plan.Question = q.ID
	e.Research = &sel
	r, err := e.Discover(t.Context(), sel.Plan, q)
	if err != nil || r.Complete || r.Status != "partial" || len(r.Hits) != 2 || len(r.Observations) != 3 || starts != 3 {
		t.Fatalf("mixed pages %v %d %d %d %+v", err, len(r.Hits), len(r.Observations), starts, r.Sources)
	}
	if r.Sources[len(r.Sources)-1].HTTP != 429 {
		t.Fatal("missing rate limit")
	}
	replay, err := e.Store.Run(r.ID)
	if err != nil || library.Digest(replay) != library.Digest(r) {
		t.Fatal("unstable replay")
	}
	sel.Limits.Attempts = 1
	sel.Limit = 1
	limited, err := e.Discover(t.Context(), sel.Plan, q)
	if err != nil || len(limited.Hits) != 1 || limited.Complete || starts > 4 {
		t.Fatal(err, starts)
	}
}

func TestResearchInputs(t *testing.T) {
	e, _, clock := connectedFixture(t, "arxiv,crossref,openalex,opencitations,pmc_id,pubmed")
	for _, input := range []string{"https://example.org/paper", "https://arxiv.org@invalid.example/abs/2601.00001", "https://doi.org/10.0000/sky?email=private", "https://arxiv.org/abs/2601.00001#notes", "https://pubmed.ncbi.nlm.nih.gov/13/?track", "doi:wrong", "pmid:bad", "---"} {
		if _, err := (Research{Query: input}).Select(e.Connections, clock.now(), nil); err == nil {
			t.Error("unsafe input", input)
		}
	}
	for input, want := range map[string]string{"https://arxiv.org/abs/2601.00001v2": "2601.00001v2", "https://pubmed.ncbi.nlm.nih.gov/123/": "123", "https://pmc.ncbi.nlm.nih.gov/articles/PMC100/": "PMC100", "https://doi.org/10.0000/SKY": "10.0000/sky"} {
		sel, err := (Research{Query: input}).Select(e.Connections, clock.now(), map[string]bool{"pmc_id": true, "pubmed": true})
		if err != nil || len(sel.Plan.Routes) == 0 {
			t.Fatal(err, input)
		}
		for _, r := range sel.Plan.Routes {
			if r.Terms != "" || r.ID != want || r.Op != "resolve" {
				t.Fatal(r)
			}
		}
	}
}

func TestUnifiedRoutes(t *testing.T) {
	ids := []string{"arxiv", "crossref", "crossref_polite", "pubmed", "openalex", "datacite", "openaire", "trdizin", "doaj", "hn_search", "github", "stack", "nasa", "mit", "trt", "w3c"}
	e, _, clock := connectedFixture(t, strings.Join(ids, ","))
	inputs := map[string]bool{"pubmed": true, "crossref_polite": true}
	for _, id := range ids {
		in := Research{Query: "cloud temperature", Sources: []string{id}}
		if id == "openalex" {
			in.BalanceDOI = "10.0000/sky"
		}
		s, err := in.Select(e.Connections, clock.now(), inputs)
		if err != nil || len(s.Gaps) > 0 || len(s.Plan.Routes) == 0 {
			t.Errorf("%s: %v, gaps %+v", id, err, s.Gaps)
			continue
		}
		if _, err = s.Plan.Templates(e.Connections, clock.now()); err != nil {
			t.Error(id, err)
		}
	}
	s, err := (Research{Query: "cloud temperature", BalanceDOI: "10.0000/sky"}).Select(e.Connections, clock.now(), inputs)
	if err != nil || len(s.Plan.Routes) != 12 || len(s.Gaps) == 0 || s.Gaps[0].Source != "crossref_polite" || !strings.Contains(s.Gaps[0].Reason, "duplicate request") {
		t.Fatal("automatic cap", err, s.Gaps)
	}
	if _, err = s.Plan.Templates(e.Connections, clock.now()); err != nil {
		t.Error("incompatible routes", err)
	}
}
