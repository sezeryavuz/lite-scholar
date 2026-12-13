// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Treat a continuation strictly as an opaque value for the already approved
// route. Neither a link returned by a source nor a field in it is a target.
func safeToken(s string) bool {
	if s == "" || len(s) > 2048 || strings.Contains(s, "://") || strings.HasPrefix(s, "//") {
		return false
	}
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_+-.=:*/,~%", c) {
			continue
		}
		return false
	}
	return true
}

func countValue(v any) (int, bool) {
	raw := str(v)
	n, e := strconv.ParseUint(raw, 10, 53)
	return int(n), e == nil && strconv.FormatUint(n, 10) == raw
}

func expectedCount(m obj, k string, want int) bool {
	v, exists := m[k]
	if !exists {
		return true
	}
	n, ok := countValue(v)
	return ok && n == want
}

func numbered(p *Page, q Query, value any) error {
	n, ok := countValue(value)
	if !ok {
		return library.Invalid
	}
	p.Total = &n
	if n > (q.Page+1)*pageSize(q) {
		p.Next = strconv.Itoa(q.Page + 1)
	}
	return nil
}

func pageDetails(p *Page, q Query, m obj, size int) error {
	if q.Op == "resolve" || q.Op == "locate" {
		return nil
	}
	next := strconv.Itoa(q.Page + 1)
	full := size == pageSize(q)
	switch q.Provider {
	case "datacite":
		meta := dict(m["meta"])
		if !expectedCount(meta, "page", q.Page+1) {
			return library.Conflict
		}
		if value, exists := meta["total"]; exists {
			if e := numbered(p, q, value); e != nil {
				return e
			}
		}
		if raw, exists := meta["totalPages"]; exists {
			n, ok := countValue(raw)
			if !ok {
				return library.Invalid
			}
			if n > q.Page+1 {
				p.Next = next
			}
			if n <= q.Page+1 && p.Next != "" {
				return library.Conflict
			}
		}
		raw := dict(m["links"])["next"]
		if q.Cursor != "" {
			p.Next = ""
			if raw != nil {
				cursor, e := dataCiteCursor(q, str(raw))
				if e != nil {
					return e
				}
				p.Next = cursor
			}
			if p.Total != nil && (*p.Total > (q.Page+1)*pageSize(q)) != (p.Next != "") {
				p.Status, p.Warning = "partial", "paging references disagree"
			}
		} else if raw != nil {
			// A URL cannot change a numbered query. Rebuild a fresh page.
			if p.Total != nil && p.Next == "" {
				p.Status, p.Warning = "partial", "paging references disagree"
			}
			p.Next = next
		}
		if p.Total == nil {
			p.Status, p.Warning = "partial", "missing page metadata"
		}
	case "zenodo":
		hits := dict(m["hits"])
		if raw, exists := hits["total"]; exists {
			if item := dict(raw); item != nil {
				if item["relation"] != "eq" {
					p.Status, p.Warning = "partial", "inexact result count"
					return nil
				}
				raw = item["value"]
			}
			if e := numbered(p, q, raw); e != nil {
				return e
			}
			if dict(m["links"])["next"] != nil && p.Next == "" {
				p.Status, p.Warning = "partial", "paging references disagree"
			}
			return nil
		}
		p.Status, p.Warning = "partial", "missing page metadata"
		if full || dict(m["links"])["next"] != nil {
			p.Next = next
		}
	case "trdizin":
		if !expectedCount(m, "page", q.Page+1) {
			return library.Conflict
		}
		if raw, exists := m["total"]; exists {
			return numbered(p, q, raw)
		}
		if full {
			p.Next = next
		}
	case "europepmc":
		if p.Next != "" && !safeToken(p.Next) {
			return library.Invalid
		}
		if raw, exists := m["hitCount"]; exists {
			n, ok := countValue(raw)
			if !ok {
				return library.Invalid
			}
			p.Total = &n
			seen := q.Page*pageSize(q) + size
			if n < seen {
				return library.Conflict
			}
			if n == seen {
				if p.Next != "" && p.Next != q.Cursor && !(q.Page == 0 && p.Next == "*") {
					p.Status, p.Warning = "partial", "unexpected cursor beyond reported total"
				}
				p.Next = ""
			} else if p.Next == "*" || p.Next == "" || p.Next == q.Cursor {
				p.Status, p.Warning = "partial", "missing or repeated cursor"
			}
		} else {
			p.Status, p.Warning = "partial", "missing Europe PMC hit count"
		}
	case "openaire":
		h := dict(m["header"])
		if !expectedCount(h, "page", q.Page+1) || !expectedCount(h, "pageSize", pageSize(q)) {
			return library.Conflict
		}
		if h == nil || h["page"] == nil || h["pageSize"] == nil {
			return library.Invalid
		}
		return numbered(p, q, h["numFound"])
	case "openml":
		if full {
			p.Next = next
		}
	case "stack":
		more, ok := m["has_more"].(bool)
		if !ok || m["error_id"] != nil {
			return library.Invalid
		}
		if more {
			p.Next = next
		}
	case "github":
		if q.Op == "releases" {
			if full {
				p.Next = next
			}
			return nil
		}
		incomplete, ok := m["incomplete_results"].(bool)
		if !ok {
			return library.Invalid
		}
		if err := numbered(p, q, m["total_count"]); err != nil {
			return err
		}
		if incomplete {
			p.Status, p.Warning = "partial", "provider returned incomplete results"
		}
	}
	return nil
}
