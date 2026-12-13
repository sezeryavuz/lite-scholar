// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestNoProbeEcho(t *testing.T) {
	for _, source := range []string{"openalex", "crossref_polite"} {
		for _, code := range []int{200, 301, 401, 429, 503, 0} {
			t.Run(fmt.Sprintf("%s-%d", source, code), func(t *testing.T) {
				b, _, g := harness(t)
				tm := fixtureTemplate(t, source, "resolve")
				g = grant(tm, g)
				g.Probe = true
				g.Manual = false
				g.ReviewedContact = source == "crossref_polite"
				marker := "fixture-" + library.ID("private")
				header, value := "Authorization", "Bearer "+marker
				if g.ReviewedContact {
					header, value = "Agent", marker+"@example.invalid"
				}
				b.Authorize = func(_ Grant, _ Template, r *http.Request) bool {
					if r != nil {
						r.Header.Set(header, value)
					}
					return true
				}
				var seen *http.Request
				n := 0
				b.Transport = round(func(r *http.Request) (*http.Response, error) {
					seen = r
					n++
					if len(r.Header) != 1 || r.Header.Get(header) != value || strings.Contains(r.URL.String(), marker) || r.URL.String() != tm.URL() {
						t.Error("unreviewed field")
					}
					if code == 0 {
						return nil, errors.New(marker)
					}
					res, e := (Fixture{}).RoundTrip(r)
					if e != nil {
						return nil, e
					}
					res.StatusCode = code
					res.Header.Set("Location", "https://example.invalid/?field="+marker)
					res.Header.Set("ETag", marker)
					res.Header.Set("Retry-After", marker)
					body := `{"message":"` + marker + `"}`
					if code == 200 {
						if source == "openalex" {
							body = `{"id":"https://openalex.org/` + tm.Query.ID + `","display_name":"` + marker + `","publication_date":"2025-10-15"}`
						} else {
							body = `{"status":"ok","message":{"DOI":"` + tm.Query.ID + `","title":["` + marker + `"]}}`
						}
					}
					res.Body.Close()
					res.Body = io.NopCloser(strings.NewReader(body))
					res.ContentLength = int64(len(body))
					return res, nil
				})
				v := b.Call(t.Context(), g, tm)
				status, e := b.Ledger.Status()
				if n != 1 || e != nil || status.Used.Attempts != 1 || status.Used.Auto != 1 || v.Coverage.Attempts != 1 || seen == nil || len(seen.Header) != 0 {
					t.Fatal("unexpected debit or retained header")
				}
				if (code == 200) != (v.Coverage.Status == "ok") || len(v.Page.Items) != 0 || v.Coverage.Validator != "" || v.Coverage.Request != "" {
					t.Fatal("unexpected probe outcome", v.Coverage.Status)
				}
				if bytes.Contains(library.JSON([]any{v, status}), []byte(marker)) {
					t.Fatal("private echo in coverage")
				}
			})
		}
	}
}
func TestFinalDestinationGate(t *testing.T) {
	cases := map[string]func(*http.Request){
		"origin":         func(r *http.Request) { r.URL.Host = "wrong.invalid" },
		"host":           func(r *http.Request) { r.Host = "wrong.invalid" },
		"scheme":         func(r *http.Request) { r.URL.Scheme = "http" },
		"method":         func(r *http.Request) { r.Method = "POST" },
		"body":           func(r *http.Request) { r.Body = http.NoBody },
		"path":           func(r *http.Request) { r.URL.Path += "/extra" },
		"query":          func(r *http.Request) { r.URL.RawQuery = "contact=fixture" },
		"header":         func(r *http.Request) { r.Header.Set("Proxy-Authorization", "fixture") },
		"cookie":         func(r *http.Request) { r.Header.Set("Cookie", "fixture") },
		"duplicate":      func(r *http.Request) { r.Header.Add("Authorization", "Bearer fixture-other") },
		"contact":        func(r *http.Request) { r.Header.Set("Agent", "fixture") },
		"length":         func(r *http.Request) { r.ContentLength = 1 },
		"get-body":       func(r *http.Request) { r.GetBody = func() (io.ReadCloser, error) { return http.NoBody, nil } },
		"short":          func(r *http.Request) { r.Header.Set("Authorization", "Bearer fixture-") },
		"oversize":       func(r *http.Request) { r.Header.Set("Authorization", "Bearer fixture-"+strings.Repeat("x", 93)) },
		"newline":        func(r *http.Request) { r.Header.Set("Authorization", "Bearer fixture-new\nline") },
		"scheme absent":  func(r *http.Request) { r.Header.Set("Authorization", "fixture-12345678") },
		"wrong scheme":   func(r *http.Request) { r.Header.Set("Authorization", "Basic fixture-12345678") },
		"scheme only":    func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") },
		"mixed case":     func(r *http.Request) { r.Header.Set("Authorization", "bEarEr fixture-12345678") },
		"double space":   func(r *http.Request) { r.Header.Set("Authorization", "Bearer  fixture-12345678") },
		"tab":            func(r *http.Request) { r.Header.Set("Authorization", "Bearer\tfixture-12345678") },
		"missing marker": func(r *http.Request) { r.Header.Set("Authorization", "Bearer 12345678") },
		"non ASCII":      func(r *http.Request) { r.Header.Set("Authorization", "Bearer fixture-1234567ı") },
		"trailer":        func(r *http.Request) { r.Trailer = http.Header{"X-Test": []string{"fixture"}} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b, _, g := harness(t)
			tm := fixtureTemplate(t, "openalex", "resolve")
			g = grant(tm, g)
			g.Manual = false
			g.Probe = true
			b.Authorize = func(_ Grant, _ Template, r *http.Request) bool {
				if r != nil {
					r.Header.Set("Authorization", "Bearer fixture-"+library.ID("fake"))
					mutate(r)
				}
				return true
			}
			b.Transport = round(func(*http.Request) (*http.Response, error) {
				t.Error("unexpected transport")
				return nil, errors.New("blocked")
			})
			v := b.Call(t.Context(), g, tm)
			if v.Coverage.Status != "denied" || v.Coverage.Attempts != 0 {
				t.Fatal("unapproved target")
			}
		})
	}
}
