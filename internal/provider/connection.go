// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A profile is opt-in at process start and an operation needs a separate
// reviewed plan. This list is independent of the parser and fixture registry.
type Connections struct {
	enabled map[string]bool
	wire    http.RoundTripper
}
type Capability struct {
	ID         string   `json:"id"`
	Operations []string `json:"operations"`
	Configured bool     `json:"configured"`
	Reason     string   `json:"reason"`
	Input      string   `json:"input"`
	Checked    string   `json:"checked"`
	Expires    string   `json:"expires"`
	Verified   bool     `json:"live_verified"`
}

func capability(p Profile, now time.Time) Capability {
	c := Capability{ID: p.ID, Checked: "2026-12-14", Expires: p.Expires, Reason: p.Condition, Input: "none", Operations: []string{}}
	if scholarly(p.ID) {
		c.Checked = "2026-12-15"
	}
	switch p.ID {
	case "crossref", "openalex", "arxiv", "hn_search", "hn_official", "datacite", "openaire", "github", "stack", "nasa", "mit", "trt", "w3c", "doaj", "trdizin", "pmc", "pmc_cloud":
	case "pubmed", "pmc_id":
		c.Input = "registered public tool contact"
	case "crossref_polite":
		c.Input = "owner contact in Agent header"
	case "opencitations":
		c.Input = "optional OpenCitations access token in Authorization header"
	case "tubitak", "zenodo":
		return c
	case "europepmc", "openml", "unpaywall":
		c.Reason = "unverified service limits or reuse terms"
		return c
	case "discourse_demo", "oai_demo":
		c.Reason = "synthetic host only"
		return c
	default:
		return c
	}
	if day := now.UTC().Format(time.DateOnly); day < c.Checked || day >= c.Expires {
		c.Reason = "outside policy review window"
		return c
	}
	c.Operations = slices.Clone(p.Ops)
	c.Reason = "operator has not enabled this source"
	return c
}

func (c *Connections) Capabilities(now time.Time) []Capability {
	var list []Capability
	for _, p := range Profiles() {
		d := capability(p, now)
		if c != nil && c.enabled[p.ID] && len(d.Operations) > 0 {
			d.Configured = true
			d.Reason = "explicit preview, permission and confirmation required"
		}
		list = append(list, d)
	}
	return list
}

func Connect(names string, now time.Time) (*Connections, error) {
	c := &Connections{enabled: map[string]bool{}}
	if names == "" {
		return c, nil
	}
	hosts := map[string]bool{}
	for _, name := range strings.Split(names, ",") {
		p, ok := Lookup(name)
		if !ok || c.enabled[name] || len(capability(p, now).Operations) == 0 {
			return nil, library.Denied
		}
		c.enabled[name] = true
		hosts[p.Host] = true
	}
	c.wire = &http.Transport{
		Proxy: nil, DisableKeepAlives: true, DisableCompression: true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(addr)
			if e != nil || !hosts[host] || port != "443" || network != "tcp" {
				return nil, library.Denied
			}
			addresses, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
			if e != nil {
				return nil, e
			}
			if len(addresses) == 0 {
				return nil, library.Denied
			}
			for _, ip := range addresses {
				if !routable(ip) {
					return nil, library.Denied
				}
			}
			// Dial a checked literal. TLS still verifies the original DNS name.
			// The transport has no connection reuse or implicit redirect handler.
			dial := net.Dialer{Timeout: 4 * time.Second}
			// Do not silently attempt a second address after a failed dial.
			selected := addresses[0]
			for _, ip := range addresses {
				if ip.Is4() {
					selected = ip
					break
				}
			}
			return dial.DialContext(ctx, "tcp", net.JoinHostPort(selected.String(), port))
		},
	}
	return c, nil
}

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func routable(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && ip.As16()[0]>>5 != 1 {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var contactPattern = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}@[A-Za-z0-9.-]{1,125}\.[A-Za-z]{2,32}$`)
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_./+=-]{12,192}$`)

func (c *Connections) Enabled() bool { return c != nil && len(c.enabled) > 0 }
func NeedsInput(id string) bool {
	switch id {
	case "pubmed", "pmc_id", "crossref_polite":
		return true
	}
	return false
}

func ValidInput(id string, value []byte) bool {
	switch id {
	case "pubmed", "pmc_id", "crossref_polite":
		return contactPattern.Match(value) && !bytes.Contains(value, []byte(".."))
	case "opencitations":
		return tokenPattern.Match(value)
	}
	return false
}
func (c *Connections) Allows(id, op string, now time.Time) bool {
	if c == nil || !c.enabled[id] {
		return false
	}
	p, ok := Lookup(id)
	return ok && slices.Contains(capability(p, now).Operations, op)
}

// Only an admitted broker request reaches the wire. No cookie jar, URL
// input, caller-selected headers, redirects or fallback to a default client.
type dispatch struct {
	c     *Connections
	t     Template
	input []byte
	now   func() time.Time
}

func (d dispatch) RoundTrip(r *http.Request) (*http.Response, error) {
	t := d.t
	q := t.Query
	if r.Context().Err() != nil || !d.c.Allows(q.Provider, q.Op, d.now()) || r.URL.String() != t.URL() || r.Method != "GET" || r.Host != t.Host || d.c.wire == nil {
		return nil, library.Denied
	}
	req := r.Clone(r.Context())
	req.Header.Set("User-Agent", "LiteScholar/1.1 (https://github.com/sezeryavuz/lite-scholar)")
	req.Header.Set("Accept-Encoding", "gzip")
	if q.Provider == "arxiv" {
		req.Header.Set("Accept", "application/atom+xml")
	}
	switch q.Provider {
	case "crossref_polite", "opencitations", "pubmed", "pmc_id":
		if q.Provider == "opencitations" && len(d.input) == 0 {
			break
		}
		if !ValidInput(q.Provider, d.input) {
			return nil, library.Denied
		}
		switch q.Provider {
		case "crossref_polite":
			req.Header.Set("Agent", "LiteScholar/1.1 (mailto:"+string(d.input)+")")
		case "opencitations":
			req.Header.Set("Authorization", string(d.input))
		case "pubmed":
			form := req.URL.Query()
			form.Set("email", string(d.input))
			req.URL.RawQuery = ""
			msg, e := http.NewRequestWithContext(r.Context(), "POST", req.URL.String(), strings.NewReader(form.Encode()))
			if e != nil {
				return nil, library.Invalid
			}
			msg.Header = req.Header
			msg.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req = msg
		case "pmc_id":
			// ID Converter requires a public, registered application address.
			// It is not a provider key. Never put it in a template or receipt.
			req.URL.RawQuery += "&email=" + url.QueryEscape(string(d.input))
		}
	default:
		if len(d.input) != 0 {
			return nil, library.Denied
		}
	}
	res, e := d.c.wire.RoundTrip(req)
	if e != nil {
		if res != nil && res.Body != nil {
			res.Body.Close()
		}
		return nil, transportFailure(e)
	}
	if res != nil {
		res.Request = nil
	}
	return res, nil
}

// Reject reflected values after decompression, including escaped JSON.
// The broker still accounts for the response and any throttling.
func (d dispatch) reflects(b []byte, page Page) bool {
	if len(d.input) == 0 {
		return false
	}
	enc := []byte(url.QueryEscape(string(d.input)))
	projected, _ := json.Marshal(page)
	for _, v := range [][]byte{d.input, enc} {
		if d.t.Query.Provider == "opencitations" && bytes.Contains(b, v) || bytes.Contains(projected, v) {
			return true
		}
	}
	return false
}
