// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Only explicit public terms in Routes can leave the installation. The saved
// question (including notes, variants and local filters) stays in the store.
type Plan struct {
	Mode         string  `json:"mode"`
	Question     string  `json:"question"`
	Routes       []Query `json:"routes"`
	Pages        int     `json:"pages"`
	ContextItems int     `json:"context_items,omitempty"`
	Base         string  `json:"base,omitempty"`
	Resume       bool    `json:"resume,omitempty"`
	Probe        bool    `json:"probe,omitempty"`
	FileSHA      string  `json:"file_sha256,omitempty"`
}

var shaPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func edgeDOI(raw string) string {
	if !strings.ContainsAny(raw, " \t") {
		return raw
	}
	key := ""
	for _, field := range strings.Fields(raw) {
		if strings.HasPrefix(field, "doi:") {
			if key != "" || library.DOI(field) == "" {
				return ""
			}
			key = field
		}
	}
	return key
}

func (p Plan) Identity() string {
	p.Base, p.Resume = "", false
	return library.Digest(p)
}

func (p Plan) Templates(c *Connections, now time.Time) ([]Template, error) {
	if p.Question == "" || p.Pages < 1 || p.Pages > 4 || p.ContextItems < 0 || p.ContextItems > 15 || p.Resume && p.Base == "" || p.Probe && (p.Base != "" || p.Pages != 1 || p.ContextItems != 0 || p.FileSHA != "") {
		return nil, library.Invalid
	}
	if p.Mode == "practice" {
		if len(p.Routes) != 0 || p.Pages != 1 || p.ContextItems != 0 || p.Probe || p.FileSHA != "" {
			return nil, library.Invalid
		}
		return []Template{mustTemplate(Query{Provider: "crossref", Op: "search", Terms: "shade canopy temperature"}), mustTemplate(Query{Provider: "datacite", Op: "search", Terms: "shade canopy temperature"})}, nil
	}
	if p.Mode != "connected" || len(p.Routes) < 1 || len(p.Routes) > 12 {
		return nil, library.Invalid
	}
	var out []Template
	seen := map[string]bool{}
	files, contexts := 0, 0
	add := func(q Query) error {
		if !c.Allows(q.Provider, q.Op, now) {
			return library.Denied
		}
		t, e := Translate(q)
		if e != nil || seen[t.URL()] {
			return library.Invalid
		}
		seen[t.URL()] = true
		out = append(out, t)
		return nil
	}
	for _, q := range p.Routes {
		if q.Cursor != "" || q.Page != 0 || len(q.Tag) > 256 || len(q.Language) > 16 || len(q.RecordLanguage) > 16 || len(q.DataVersion) > 128 {
			return nil, library.Invalid
		}
		if q.Provider == "hn_official" {
			contexts++
			if q.Op == "recent" && !p.Probe && p.ContextItems == 0 {
				return nil, library.Invalid
			}
		}
		if q.Provider == "opencitations" {
			if q.Tag != "" || q.Terms != "" || q.Language != "" || q.From != "" || q.To != "" {
				return nil, library.Invalid
			}
			first := q
			first.Tag = "count"
			if err := add(first); err != nil {
				return nil, err
			}
			if p.Probe {
				continue
			}
		}
		if q.Op == "pdf" || q.Op == "jats" {
			files++
			if !shaPattern.MatchString(p.FileSHA) || p.Resume || len(p.Routes) != 1 || p.Pages != 1 {
				return nil, library.Invalid
			}
			if err := add(Query{Provider: "pmc_cloud", Op: "locate", ID: q.ID}); err != nil {
				return nil, err
			}
		}
		if err := add(q); err != nil {
			return nil, err
		}
	}
	if p.ContextItems != 0 && contexts != 1 || files == 0 && p.FileSHA != "" || p.Probe && len(out) != 1 {
		return nil, library.Invalid
	}
	return out, nil
}

type Execution struct {
	Research    *Selection
	Automatic   bool
	Connections *Connections
	Store       *library.Store
	Ledger      *policy.Ledger
	Actor       string
	Inputs      map[string][]byte
	Wait        func(context.Context, time.Duration) error
	// The application coordinator rechecks the initiating principal under its
	// lock before every dispatch, consumption of a response and snapshot write.
	Guard    func(func() error) error
	Progress func()
}

func (e Execution) Discover(ctx context.Context, p Plan, q library.Question) (library.Run, error) {
	st := e.Store
	now := st.Now
	routes, err := p.Templates(e.Connections, now())
	if err != nil || p.Question != q.ID || e.Actor == "" || e.Guard == nil {
		return library.Run{}, library.Denied
	}
	start := now()
	x := simulationState{store: st, now: now, lists: map[string][]library.Hit{}, originals: map[string]library.Edition{}, run: library.Run{ID: library.ID("run"), Mode: p.Mode, Base: p.Base, Created: st.Time(), DiscoveryDigest: p.Identity()}}
	if p.Mode == "connected" && !p.Probe {
		x.run.DiscoveryPlan = library.JSON(p)
	}
	var thread *library.ThreadState
	prior := map[string]library.Coverage{}
	if p.Base != "" {
		err = e.Guard(func() error {
			old, err := st.Run(p.Base)
			if err != nil || old.DiscoveryDigest != p.Identity() || old.Question != q.ID || old.Mode != p.Mode || old.Lineage != library.Digest(q) {
				return library.Conflict
			}
			if p.Resume {
				for _, a := range old.Sources {
					if a.Status == "ok" || a.Status == "empty" || a.Checkpoint == "next_page" && a.Next != "" {
						if a.Checkpoint == "next_page" {
							a.Status = "ok"
							a.Reason = ""
						}
						a.Attempts, a.Bytes, a.Credits, a.Receipts = 0, 0, 0, nil
						if a.Next != "" {
							until, err := time.Parse(time.RFC3339, a.NextExpiry)
							if err != nil || !now().Before(until) {
								return library.Conflict
							}
						}
						a.Preserved = true
						prior[a.Fingerprint] = a
					}
				}
				if old.Context != nil && p.ContextItems > 0 {
					thread = old.Context
					for _, o := range old.Observations {
						if o.Provider == "hn_official" {
							prior[o.Route] = library.Coverage{Preserved: true}
						}
					}
				}
				x.restore(old, prior)
			}
			return nil
		})
		if err != nil {
			return x.run, err
		}
	}
	if e.Research != nil {
		x.selection = e.Research
		x.run.Sources = append(x.run.Sources, e.Research.Gaps...)
		if err = e.Guard(func() error {
			hits, c, err := e.Research.Local(st, q)
			if err != nil {
				return err
			}
			x.lists["library"] = hits
			x.run.Sources = append(x.run.Sources, c)
			return nil
		}); err != nil {
			return x.run, err
		}
	}
	ctx = WithCallerCheck(ctx, func() bool { return e.Guard(nil) == nil })
	available := -1
	var location Record
	balance := false
	seen := map[string]bool{}
	pages := map[Query]int{}
	for len(routes) > 0 {
		t := routes[0]
		routes = routes[1:]
		key := library.Digest(t)
		a := t.Query
		if ctx.Err() != nil {
			return x.run, ctx.Err()
		}
		if seen[t.URL()] {
			continue
		}
		seen[t.URL()] = true
		addGap := func(reason string) {
			x.run.Sources = append(x.run.Sources, library.Coverage{Source: a.Provider, Operation: a.Op, Status: "partial", Reason: reason, Fingerprint: key, Checkpoint: "unchanged"})
		}
		if t.File && !allowedLocation(t, location) {
			addGap("missing current CC0 edition or validator")
			continue
		}
		if a.Provider == "opencitations" && a.Tag == "" && (available < 0 || available > 50) {
			addGap("missing count or more than 50 edges")
			continue
		}
		if p.Mode == "connected" && t.Credits > 0 && !balance {
			addGap("confirm an anonymous OpenAlex identifier lookup first to verify included balance")
			continue
		}
		g := Grant{Actor: e.Actor, Library: st.Library, Project: st.Library, Run: x.run.ID, Generation: "anonymous", Plan: key, Start: start, Expiry: start.Add(time.Minute), Limits: policy.Default(), Manual: !e.Automatic, File: t.File, Probe: p.Probe, Rights: "personal metadata/1"}
		if e.Research != nil {
			g.Limits = e.Research.Limits
			g.Expiry = start.Add(time.Duration(e.Research.Seconds) * time.Second)
		}
		if p.Mode == "practice" && a.Provider == "datacite" {
			addGap("practice · simulated source outage")
			continue
		}
		var transport http.RoundTripper = Fixture{}
		if p.Mode == "connected" {
			if t.File {
				g.approvedObject = a.ID
				g.expectedHash = p.FileSHA
			}
			input := e.Inputs[a.Provider]
			if len(input) > 0 || a.Provider == "openalex" && t.Credits == 0 {
				g.Generation = x.run.ID
			}
			transport = dispatch{e.Connections, t, input, now}
		} else {
			g.Generation = "practice"
		}
		b := Broker{Ledger: e.Ledger, Now: now, Wait: e.Wait, Transport: transport, Authorize: func(g Grant, t Template, r *http.Request) bool {
			return g.Plan == key && (p.Mode == "practice" || e.Connections.Allows(t.Query.Provider, t.Query.Op, now()))
		}}
		if a.Provider == "hn_official" && p.ContextItems > 0 {
			if err := e.contextItems(ctx, &x, &b, g, t, thread, p.ContextItems, q); err != nil {
				return x.run, err
			}
			continue
		}
		var resp Response
		initial := a
		initial.Page, initial.Cursor = 0, ""
		old, keep := prior[key]
		// An earlier balance, count or file check never grants new authority.
		if keep && (a.Provider == "opencitations" && a.Tag == "count" || a.Provider == "openalex" && t.Credits == 0) {
			keep = false
		}
		if keep {
			resp.Coverage = old
			resp.Page.Next = old.Next
		} else {
			pages[initial]++
			resp = b.Call(ctx, g, t)
			if e.Progress != nil {
				e.Progress()
			}
		}
		cov := &resp.Coverage
		cov.Fingerprint = key
		cov.Route = a.Provider + "/" + a.Op
		cov.Clock = a.Clock
		if p.Probe {
			x.run.Sources = append(x.run.Sources, *cov)
			continue
		}
		if a.Provider == "openalex" && !keep {
			balance = resp.HasBalance && (cov.Status == "ok" || cov.Status == "empty" || len(resp.Page.Items) > 0)
		}
		if a.Provider == "opencitations" {
			if a.Tag == "count" {
				available = -1
				if cov.Status == "ok" && resp.Page.Total != nil {
					available = *resp.Page.Total
				}
			} else if !keep && len(resp.Page.Items) != available {
				cov.Status = "partial"
				cov.Reason = "citation count changed or incomplete"
			}
		}
		if a.Provider == "pmc_cloud" && a.Op == "locate" && cov.Status == "ok" && len(resp.Page.Items) == 1 {
			location = resp.Page.Items[0]
		}
		if !keep && t.File && cov.Status == "ok" {
			if err := prepareCopy(ctx, t, location, &resp); err != nil {
				cov.Status = "denied"
				cov.Reason = "edition, digest, license or contained reader check failed"
				resp.Page = Page{}
			}
		}
		next := []Template{}
		selection := a.Provider == "pubmed" && a.Op == "search"
		if selection {
			if keep {
				resp.Page.Translation = cov.Translated
				resp.Page.Status = cov.Status
				for _, id := range cov.Selection {
					resp.Page.Items = append(resp.Page.Items, Record{ID: id})
				}
			}
			if len(resp.Page.Items) > 0 {
				if summary, err := PubMedSummary(t, resp.Page); err == nil {
					next = append(next, summary)
				} else {
					cov.Status = "partial"
					cov.Reason = "summary selection unavailable"
				}
			}
		}
		// An account balance probe must never appear as a topical hit.
		balanceOnly := e.Research != nil && e.Research.Identifier == "" && a.Provider == "openalex" && a.Op == "resolve"
		if !keep && !selection && !balanceOnly && a.Op != "recent" && len(resp.Page.Items) > 0 {
			err = e.Guard(func() error { return x.keepPublic(q, t, &resp) })
			if err != nil {
				if err != library.Invalid && err != library.Denied && err != library.Capacity {
					return x.run, err
				}
				cov.Status = "partial"
				cov.Reason = "record, permission or storage limit"
			}
		}
		if resp.Page.Next != "" {
			follow, err := Follow(t, resp.Page.Next)
			if err != nil || seen[follow.URL()] {
				cov.Status = "partial"
				cov.Reason = "absolute page cap or invalid continuation"
			} else if pages[initial] >= p.Pages {
				if cov.Status == "ok" {
					cov.Status = "partial"
					cov.Checkpoint = "next_page"
					cov.Reason = "page allowance reached · preview continuation"
				}
			} else {
				next = append(next, follow)
			}
		}
		if cov.Status == "ok" || cov.Status == "empty" {
			cov.Checkpoint = "saved"
		}
		x.run.Sources = append(x.run.Sources, *cov)
		routes = append(next, routes...)
	}
	if p.Probe {
		return x.run, nil
	}
	err = e.Guard(func() error { var err error; x.run, err = x.rank(q, p.Mode+" "); return err })
	return x.run, err
}
