// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Research describes intent, never a destination or a provider expression.
// The original wording stays local. Only the normalized terms or identifier
// and the optional balance-check DOI can enter a reviewed route.
type Research struct {
	Query      string   `json:"query"`
	Local      bool     `json:"local,omitempty"`
	Sources    []string `json:"sources,omitempty"`
	Domain     string   `json:"domain,omitempty"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Language   string   `json:"language,omitempty"`
	Pages      int      `json:"pages,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Requests   int      `json:"requests,omitempty"`
	Bytes      int      `json:"bytes,omitempty"`
	Seconds    int      `json:"seconds,omitempty"`
	Citations  bool     `json:"citations,omitempty"`
	BalanceDOI string   `json:"balance_doi,omitempty"`
	Base       string   `json:"base,omitempty"`
	Resume     bool     `json:"resume,omitempty"`
	Confirm    string   `json:"confirm,omitempty"`
}

type Selection struct {
	Question       library.Question
	Plan           Plan
	Gaps           []library.Coverage
	Limits         policy.Limits
	Seconds, Limit int
	Identifier     string
}

// Reject URLs outside known identifier spaces. Do not resolve redirects,
// parse arbitrary hosts, or turn a rejected URL into a full-text query.
func target(raw string) (kind, id string, err error) {
	raw = strings.TrimSpace(raw)
	if doi := library.DOI(raw); doi != "" {
		return "doi", doi, nil
	}
	if strings.HasPrefix(strings.ToLower(raw), "doi:") || strings.HasPrefix(raw, "10.") && strings.Contains(raw, "/") {
		return "", "", library.Invalid
	}
	if strings.Contains(raw, "://") {
		u, e := url.Parse(raw)
		if e != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, "#%") {
			return "", "", library.Invalid
		}
		path := strings.TrimSuffix(u.Path, "/")
		switch u.Host {
		case "arxiv.org":
			if strings.HasPrefix(path, "/abs/") {
				raw = strings.TrimPrefix(path, "/abs/")
			} else if strings.HasPrefix(path, "/pdf/") {
				raw = strings.TrimSuffix(strings.TrimPrefix(path, "/pdf/"), ".pdf")
			} else {
				return "", "", library.Invalid
			}
			if _, _, ok := preprintID(raw); ok {
				return "arxiv", raw, nil
			}
		case "pubmed.ncbi.nlm.nih.gov":
			if value := strings.TrimPrefix(path, "/"); number.MatchString(value) {
				return "pubmed", value, nil
			}
		case "pmc.ncbi.nlm.nih.gov":
			if value := strings.TrimPrefix(path, "/articles/"); pmcBase.MatchString(value) || pmcID.MatchString(value) {
				return "pmc_id", value, nil
			}
		case "openalex.org":
			if value := strings.TrimPrefix(path, "/"); work.MatchString(value) {
				return "openalex", value, nil
			}
		}
		return "", "", library.Invalid
	}
	if strings.HasPrefix(strings.ToLower(raw), "arxiv:") {
		raw = strings.TrimSpace(raw[6:])
		if _, _, ok := preprintID(raw); !ok {
			return "", "", library.Invalid
		}
		return "arxiv", raw, nil
	}
	if strings.HasPrefix(strings.ToLower(raw), "pmid:") {
		raw = strings.TrimSpace(raw[5:])
		if !number.MatchString(raw) {
			return "", "", library.Invalid
		}
		return "pubmed", raw, nil
	}
	if pmcBase.MatchString(raw) || pmcID.MatchString(raw) {
		return "pmc_id", raw, nil
	}
	if arxivID.MatchString(raw) {
		return "arxiv", raw, nil
	}
	return "", "", nil
}

var topicOrder = []string{"arxiv", "crossref", "crossref_polite", "pubmed", "openalex", "datacite", "openaire", "trdizin", "pmc_id", "opencitations", "doaj", "hn_search", "github", "stack", "nasa", "mit", "w3c", "trt"}

func topic(raw string) string {
	// Deduplicate Unicode words. Never interpret source operators or send
	// punctuation, surrounding notes, or fields from a stored document.
	tokens := strings.FieldsFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
	var out []string
	seen := map[string]bool{}
	for _, s := range tokens {
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return strings.Join(out, " ")
}

func (x Research) Select(c *Connections, now time.Time, inputs map[string]bool) (Selection, error) {
	bad := Selection{}
	if x.Pages == 0 {
		x.Pages = 1
	}
	if x.Requests == 0 {
		x.Requests = 48
	}
	if x.Bytes == 0 {
		x.Bytes = 12 << 20
	}
	if x.Seconds == 0 {
		x.Seconds = 60
	}
	if x.Limit == 0 {
		x.Limit = 100
	}
	if x.Pages < 1 || x.Pages > 4 || x.Requests < 1 || x.Requests > 48 || x.Bytes < 1 || x.Bytes > 12<<20 || x.Seconds < 5 || x.Seconds > 60 || x.Limit < 1 || x.Limit > 600 || len(x.Sources) > 43 || len(x.Query) > 512 || x.Resume && x.Base == "" || !slices.Contains([]string{"", "academic", "developments", "all"}, x.Domain) || x.Local && (len(x.Sources) > 0 || x.BalanceDOI != "" || x.Citations) {
		return bad, library.Invalid
	}
	if x.BalanceDOI != "" && library.DOI(x.BalanceDOI) == "" {
		return bad, library.Invalid
	}
	kind, id, e := target(x.Query)
	if e != nil || x.Citations && kind != "doi" || kind != "" && x.BalanceDOI != "" {
		return bad, library.Invalid
	}
	terms := topic(x.Query)
	if id != "" {
		terms = id
	}
	f := library.Filters{Language: strings.ToLower(x.Language)}
	if x.Domain == "academic" {
		f.Focus = "research"
	} else if x.Domain == "developments" {
		f.Focus = x.Domain
	}
	if x.Kind != "" {
		f.Kinds = []string{x.Kind}
	}
	if x.From != "" || x.To != "" {
		f.DateBasis = "publication"
		f.Undated = "exclude"
	}
	q := library.Question{Original: x.Query, Query: terms, From: x.From, To: x.To, Mode: "ranked", Filters: &f}
	if _, e = q.Expression(); e != nil || terms == "" || x.From != "" && !library.Date(x.From) || x.To != "" && !library.Date(x.To) {
		return bad, library.Invalid
	}
	sel := Selection{Question: q, Plan: Plan{Mode: "connected", Question: "pending", Pages: x.Pages, Base: x.Base, Resume: x.Resume}, Seconds: x.Seconds, Limit: x.Limit, Limits: policy.Default(), Identifier: id}
	sel.Limits.Attempts = x.Requests
	sel.Limits.Bytes = x.Bytes
	if x.Local {
		return sel, nil
	}
	requested := map[string]bool{}
	for _, src := range x.Sources {
		if _, ok := Lookup(src); !ok || requested[src] {
			return bad, library.Invalid
		}
		requested[src] = true
	}
	gap := func(src, status, why string) {
		sel.Gaps = append(sel.Gaps, library.Coverage{Source: src, Status: status, Reason: why})
	}
	// Profiles can share an endpoint. Prefer the earlier, less
	// disclosing route, and name the omitted profile in coverage.
	destinations := map[string]string{}
	add := func(r Query) {
		if !c.Allows(r.Provider, r.Op, now) {
			gap(r.Provider, "unavailable", "not enabled or review expired")
			return
		}
		if NeedsInput(r.Provider) && !inputs[r.Provider] {
			gap(r.Provider, "authentication_required", "owner contact required")
			return
		}
		t, err := Translate(r)
		if err != nil {
			gap(r.Provider, "unsupported", "terms or identifier unsupported")
			return
		}
		if prior := destinations[t.URL()]; prior != "" {
			gap(r.Provider, "partial", "duplicate request omitted in favor of "+prior)
			return
		}
		if len(sel.Plan.Routes) >= 12 {
			gap(r.Provider, "partial", "source limit reached")
			return
		}
		destinations[t.URL()] = r.Provider
		sel.Plan.Routes = append(sel.Plan.Routes, r)
	}
	for _, src := range topicOrder {
		if len(requested) > 0 && !requested[src] || len(requested) == 0 && (c == nil || !c.enabled[src]) {
			continue
		}
		r := Query{Provider: src, Op: "search", Terms: terms}
		if kind != "" {
			r.Terms = ""
			r.Op = "resolve"
			r.ID = id
			if kind == "doi" {
				switch src {
				case "openalex":
					r.Tag = "citation"
				case "crossref", "crossref_polite", "openaire", "datacite", "trdizin", "pmc_id":
				case "opencitations":
					if x.Citations {
						r.Op = "incoming"
						add(r)
						r.Op = "outgoing"
						add(r)
					} else if requested[src] {
						gap(src, "unsupported", "enable citation expansion for a DOI")
					}
					continue
				default:
					if requested[src] {
						gap(src, "unsupported", "DOI lookup unavailable")
					}
					continue
				}
			} else if src != kind {
				if requested[src] {
					gap(src, "unsupported", "identifier belongs to another service")
				}
				continue
			}
			add(r)
			continue
		}
		contextual := slices.Contains([]string{"hn_search", "stack", "github", "nasa", "mit", "trt", "w3c"}, src)
		if x.Domain == "academic" && contextual || x.Domain == "developments" && !contextual {
			if requested[src] {
				gap(src, "unsupported", "outside selected domain")
			}
			continue
		}
		switch src {
		case "arxiv", "crossref", "crossref_polite":
			r.Tag = "topic"
		case "openalex":
			if x.BalanceDOI == "" {
				gap(src, "unavailable", "supply a public DOI to check included search balance")
				continue
			}
			add(Query{Provider: src, Op: "resolve", ID: library.DOI(x.BalanceDOI), Tag: "citation"})
			r.Tag = "topic"
		case "pubmed", "trdizin", "datacite", "openaire", "stack":
		case "github":
			r.Op = "repositories"
			r.Terms = strings.ReplaceAll(terms, " ", "-")
		case "hn_search":
			r.Tag = "story"
		case "doaj":
			r.Op = "pages"
			r.Clock = "datestamp"
			r.From = now.UTC().AddDate(0, 0, -7).Format(time.DateOnly)
			r.To = now.UTC().Format(time.DateOnly)
		case "nasa", "mit", "trt", "w3c":
			r.Op = "feed"
			r.Terms = ""
		default:
			if requested[src] {
				gap(src, "unsupported", "identifier required")
			}
			continue
		}
		add(r)
	}
	for _, src := range x.Sources {
		if !slices.Contains(topicOrder, src) {
			gap(src, "unsupported", "no supported automatic route")
		}
	}
	if x.Citations && !slices.ContainsFunc(sel.Plan.Routes, func(r Query) bool { return r.Provider == "opencitations" }) && !requested["opencitations"] {
		gap("opencitations", "unavailable", "no authorized citation route")
	}
	if kind != "" && len(sel.Plan.Routes) == 0 && len(sel.Gaps) == 0 {
		gap("resolution", "unavailable", "no compatible identifier source enabled")
	}
	return sel, nil
}

func linkIdentity(h *library.Hit, m library.Edition) {
	// A reported journal DOI is not the identity of a preprint.
	if doi := library.DOI(m.DOI); doi != "" && m.Source != "arxiv" && m.Kind != "preprint" && m.AttachedTo == "" {
		h.Family = "doi:" + doi
	}
}

func (s Selection) Local(st *library.Store, q library.Question) ([]library.Hit, library.Coverage, error) {
	if s.Identifier != "" {
		q.Mode = "identifier"
		q.Query = s.Identifier
		if kind, _, _ := target(q.Original); kind != "" && kind != "doi" {
			q.Query = kind + ":" + q.Query
		}
	}
	hits, e := st.Search(q, 601)
	c := library.Coverage{Source: "local", Status: "ok"}
	out := []library.Hit{}
	for _, h := range hits {
		m, err := st.Edition(h.Edition)
		if err != nil {
			return nil, c, err
		}
		if m.Training() {
			continue
		}
		linkIdentity(&h, m)
		out = append(out, h)
	}
	c.Observed = len(out)
	if len(out) == 0 {
		c.Status = "empty"
	}
	if len(hits) > 600 {
		out = out[:min(600, len(out))]
		c.Status = "truncated"
		c.Reason = "600 local candidates inspected"
	}
	return out, c, e
}

func (s Selection) Trim(r *library.Run) {
	if len(r.Hits) > s.Limit {
		r.Sources = append(r.Sources, library.Coverage{Source: "ranking", Status: "partial", Reason: "result limit reached", Skipped: len(r.Hits) - s.Limit})
		r.Hits = r.Hits[:s.Limit]
		ids := map[string]bool{}
		for _, h := range r.Hits {
			ids[h.Edition] = true
		}
		r.Observations = slices.DeleteFunc(r.Observations, func(o library.Observation) bool { return !ids[o.Edition] })
	}
}
