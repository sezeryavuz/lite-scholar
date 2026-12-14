// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Drive each advertised route through the real admission, dispatch and
// projection path, with an in-memory final hop. No DNS or external service.
func TestConnectedOperations(t *testing.T) {
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	profiles, operations := 0, 0
	for _, src := range (*Connections)(nil).Capabilities(day) {
		if len(src.Operations) == 0 {
			continue
		}
		profiles++
		for _, op := range src.Operations {
			operations++
			t.Run(src.ID+"/"+op, func(t *testing.T) {
				names := src.ID
				if names == "pmc" {
					names += ",pmc_cloud"
				}
				e, q, _ := connectedFixture(t, names)
				if src.ID == "trt" {
					var err error
					q, err = e.Store.Save(library.Question{Original: "Temperature in cities", Query: "shade", Turkish: "gölge"})
					if err != nil {
						t.Fatal(err)
					}
				}
				if NeedsInput(src.ID) {
					e.Inputs[src.ID] = []byte("public@example.org")
				}
				s := fixtureTemplate(t, src.ID, op)
				route := s.Query
				if src.ID == "opencitations" {
					route.Terms = ""
				}
				if src.ID == "arxiv" && op == "search" {
					route.ID = ""
				}
				p := Plan{Question: q.ID, Mode: "connected", Pages: 1, Routes: []Query{route}}
				if s.Credits > 0 {
					p.Routes = append([]Query{{Provider: "openalex", Op: "resolve", ID: "W101"}}, p.Routes...)
				}
				if s.File {
					p.FileSHA = pmcFileApproval(s, false)
				}
				if op == "recent" {
					p.ContextItems = 2
				}
				count := 0
				e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
					count++
					if r.URL.Scheme != "https" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "never") {
						t.Fatal("request boundary")
					}
					if src.ID == "pubmed" {
						if r.Method != "POST" || r.ParseForm() != nil || r.Form.Get("email") != "public@example.org" {
							t.Fatal("form")
						}
						r.URL.RawQuery = r.Form.Encode()
					}
					if src.ID == "crossref_polite" && !strings.Contains(r.Header.Get("Agent"), "public@example.org") {
						t.Fatal("contact")
					}
					if src.ID == "pmc_id" && r.URL.Query().Get("email") != "public@example.org" {
						t.Fatal("public registration")
					}
					if src.ID == "opencitations" && strings.Contains(r.URL.Path, "-count/") {
						return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"count":"1"}]`))}, nil
					}
					return Fixture{}.RoundTrip(r)
				})
				run, err := e.Discover(t.Context(), p, q)
				if err != nil || count == 0 || len(run.Sources) == 0 {
					t.Fatal(err, count)
				}
				attempts := 0
				for _, c := range run.Sources {
					attempts += c.Attempts
					if op == "feed" && c.Skipped+len(run.Observations) != c.Observed {
						t.Error("feed selection counted twice", c.Skipped, c.Observed, len(run.Observations))
					}
					if c.Status != "ok" && c.Status != "empty" && c.Status != "partial" && !(op == "pdf" && c.Status == "denied" && strings.Contains(c.Reason, "contained reader")) {
						t.Errorf("%s %s %s %d", c.Operation, c.Status, c.Reason, c.HTTP)
					}
				}
				if src.ID == "opencitations" && (count != 2 || len(run.Observations) != 1) {
					t.Fatal("missing edge")
				}
				if len(run.Observations) == 0 && op != "recent" {
					t.Errorf("no permitted metadata for %s/%s", src.ID, op)
				}
				if attempts != count {
					t.Fatalf("receipts %d, requests %d", attempts, count)
				}
			})
		}
	}
	if profiles != 21 || operations != 45 {
		t.Fatal("reconcile connection inventory", profiles)
	}
	t.Log(profiles, operations)
}
