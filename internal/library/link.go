// SPDX-License-Identifier: Apache-2.0
package library

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validEditionLink(m Edition) bool {
	if m.Link == "" || SafeLink(m.Link) {
		return true
	}
	permalink := m.Source == "fixture" && m.Link == "https://example.org/hn/item?id="+m.Native || (m.Source == "hn_search" || m.Source == "hn_official") && m.Link == "https://news.ycombinator.com/item?id="+m.Native
	if !permalink || m.Kind != "comment" && m.Kind != "story" || len(m.Native) == 0 || len(m.Native) > 16 || m.Native[0] == '0' {
		return false
	}
	for _, n := range m.Native {
		if n < '0' || n > '9' {
			return false
		}
	}
	return true
}

// SafeLink checks a display value only. It cannot resolve a host, authorize
// a connection, establish ownership or prove that following a link is safe.
func SafeLink(s string) bool {
	if len(s) > 2048 || !strings.HasPrefix(s, "https://") || strings.ContainsAny(s, "\\?#") || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return false
	}
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || u.Opaque != "" || !displayHost(u.Host) {
		return false
	}
	if !utf8.ValidString(u.Path) || strings.ContainsAny(u.Path, "\\?#%") || strings.HasPrefix(u.Path, "//") {
		return false
	}
	for _, c := range u.Path {
		if unicode.IsControl(c) || unicode.In(c, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

// ASCII DNS names only. A final alphabetic label rules out IPv4, unusual
// numeric address notations and IPv6. Keep international titles and paths.
func displayHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			return false
		}
	}
	parts := strings.Split(strings.ToLower(host), ".")
	if len(parts) < 2 {
		return false
	}
	for _, label := range parts {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' || strings.HasPrefix(label, "xn--") {
			return false
		}
	}
	last := parts[len(parts)-1]
	if len(last) < 2 {
		return false
	}
	for _, r := range last {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	switch last {
	case "localhost", "local", "internal", "lan", "home", "arpa", "onion", "test", "invalid", "intranet":
		return false
	}
	return true
}
