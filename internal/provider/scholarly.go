// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func scholarly(id string) bool {
	switch id {
	case "crossref", "crossref_polite", "openalex", "arxiv":
		return true
	}
	return false
}

// Compare distinct literal words in the approved route against one title.
// This cue never changes provider position, coverage or study grouping.
func titleTerms(q Query, title string) string {
	tokens := func(s string) map[string]bool {
		if q.Language == "tr" {
			s = strings.ToLowerSpecial(unicode.TurkishCase, s)
		} else {
			s = strings.ToLower(s)
		}
		words := map[string]bool{}
		for _, word := range strings.FieldsFunc(s, func(c rune) bool {
			return !unicode.IsLetter(c) && !unicode.IsNumber(c) && !unicode.IsMark(c)
		}) {
			words[word] = true
		}
		return words
	}
	query, observed := tokens(q.Terms), tokens(title)
	if len(query) == 0 {
		return ""
	}
	found := 0
	for word := range query {
		if observed[word] {
			found++
		}
	}
	return strconv.Itoa(found) + "/" + strconv.Itoa(len(query))
}

// The stage and path are adapter constants and bounded array positions only.
// Never format errors, field names or values obtained from the network.
type scholarlyIssue struct {
	stage, path string
	cause       error
	rejected    int
	total       *int
}

func (s *scholarlyIssue) Unwrap() error { return s.cause }
func (s *scholarlyIssue) Error() string {
	reason := "malformed"
	switch {
	case errors.Is(s.cause, library.Missing):
		reason = "missing"
	case errors.Is(s.cause, library.Conflict):
		reason = "inconsistent"
	case errors.Is(s.cause, library.Denied):
		reason = "policy refused"
	}
	return s.stage + " · " + reason + " · " + s.path
}
func issue(stage, path string, err error) *scholarlyIssue {
	if nested, ok := err.(*scholarlyIssue); ok {
		return &scholarlyIssue{stage: stage, path: path + nested.path, cause: nested.cause}
	}
	return &scholarlyIssue{stage: stage, path: path, cause: err}
}
func fieldFault(key string, err error) error { return issue("record", "/"+key, err) }
func badField(key string, v any) error {
	if v == nil {
		return fieldFault(key, library.Missing)
	}
	return fieldFault(key, library.Invalid)
}

type wireIssue string

func (w wireIssue) Error() string { return string(w) }
func transportFailure(e error) wireIssue {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var hdr tls.RecordHeaderError
	var op *net.OpError
	var timeout net.Error
	switch {
	case errors.Is(e, library.Denied):
		return "connection policy refused"
	case errors.As(e, &dns):
		return "DNS resolution failed"
	case errors.As(e, &cert) || errors.As(e, &hdr):
		return "TLS verification or handshake failed"
	case errors.Is(e, context.Canceled):
		return "cancelled"
	case errors.Is(e, context.DeadlineExceeded) || errors.As(e, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.As(e, &op):
		return "connection failed"
	default:
		return "transport failure"
	}
}

func scholarlyReason(t Template, err error) string {
	if errors.Is(err, library.Denied) {
		return "policy · disclosure or rights check refused"
	}
	if v, ok := err.(*scholarlyIssue); ok {
		return v.Error()
	}
	if t.Query.Provider == "arxiv" {
		return "decode · invalid Atom XML or unsafe structure"
	}
	return "decode · invalid JSON, size or page structure"
}

// Only after validating the envelope may a search skip a single bad record.
// Failed pages and singletons have no usable cursor or partial payload.
type selectionErrors struct{ first *scholarlyIssue }

func (s *selectionErrors) reject(t Template, p *Page, i int, e error) error {
	q := t.Query
	path := "/message"
	if q.Provider == "openalex" {
		path = ""
	}
	if q.Op == "search" {
		switch q.Provider {
		case "openalex":
			path = "/results"
		case "arxiv":
			path = "/feed/entry"
		default:
			path = "/message/items"
		}
		path += "/" + strconv.Itoa(i)
	}
	if path == "" {
		if x, ok := e.(*scholarlyIssue); !ok || x.path == "" {
			path = "/work"
		}
	}
	fault := issue("record", path, e)
	if !t.connected || q.Op != "search" || errors.Is(e, library.Denied) {
		fault.rejected = 1
		fault.total = p.Total
		return fault
	}
	if s.first == nil {
		s.first = fault
	}
	p.Omitted++
	p.Status = "partial"
	p.Warning = s.first.Error() + " · rejected records omitted"
	return nil
}
func (s *selectionErrors) finish(p Page) (Page, error) {
	if s.first != nil && len(p.Items) == 0 {
		s.first.rejected = p.Omitted
		s.first.total = p.Total
		return Page{}, s.first
	}
	return p, nil
}

func workSelection(t Template, p Page, rows []any) (Page, error) {
	q := t.Query
	if p.Total != nil && len(rows) > 0 && *p.Total < q.Page*pageSize(q)+len(rows) {
		path := "/message/total-results"
		if q.Provider == "openalex" {
			path = "/meta/count"
		}
		return Page{}, issue("envelope", path, library.Conflict)
	}
	var issues selectionErrors
	for i, v := range rows {
		if i >= pageSize(q) {
			p.Status, p.Warning = "truncated", "page limit"
			break
		}
		a := dict(v)
		var r Record
		var e error
		switch {
		case a == nil:
			e = library.Invalid
		case q.Provider == "openalex":
			r, e = openalexRecord(q, a)
		default:
			r, e = crossrefRecord(q, a)
		}
		if e == nil {
			if err := validateIdentity(q, r); err != nil {
				e = fieldFault("identifier", err)
			}
		}
		if e == nil && q.Tag == "citation" && library.DOI(r.DOI) != library.DOI(q.ID) {
			e = fieldFault("doi", library.Conflict)
		}
		if e == nil && t.connected && r.Title == "" && (q.Op == "search" || q.Tag == "citation") {
			e = fieldFault("title", library.Missing)
		}
		if e == nil && (q.Tag == "topic" || q.Tag == "citation") {
			switch {
			case r.Date == "":
				e = fieldFault("publication", library.Missing)
			case a["type"] == nil:
				e = fieldFault("type", library.Missing)
			case r.Crossref != nil && r.Crossref.Kind != "journal-article":
				e = fieldFault("type", library.Conflict)
			}
		}
		if e == nil {
			if err := checkRow(t, &r); err != nil {
				e = fieldFault("identity-or-date", err)
			}
		}
		if e != nil {
			if fail := issues.reject(t, &p, i, e); fail != nil {
				return Page{}, fail
			}
			continue
		}
		if r.Work != nil && r.Work.LocationCount > len(r.Work.Locations) && p.Warning == "" {
			p.Status, p.Warning = "partial", "reported locations exceed selected copies"
		}
		if p.Omitted > 0 {
			r.PagePosition = i + 1
		}
		p.Items = append(p.Items, r)
	}
	return issues.finish(p)
}
