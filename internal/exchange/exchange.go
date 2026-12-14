// SPDX-License-Identifier: Apache-2.0

// Package exchange reads a bounded data-only subset of bibliography formats.
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	maxBytes  = 64 * library.MiB
	maxRows   = 10000
	maxField  = 8 * library.MiB
	maxFields = 4096
)

type Person struct {
	Given   string `json:"given,omitempty"`
	Family  string `json:"family,omitempty"`
	Literal string `json:"literal,omitempty"`
}
type Issued struct {
	Parts [][]int `json:"date-parts,omitempty"`
	Raw   string  `json:"raw,omitempty"`
}
type Citation struct {
	ID        string   `json:"id,omitempty"`
	Key       string   `json:"citation-key,omitempty"`
	Type      string   `json:"type,omitempty"`
	Title     string   `json:"title,omitempty"`
	Author    []Person `json:"author,omitempty"`
	Issued    Issued   `json:"issued,omitzero"`
	DOI       string   `json:"DOI,omitempty"`
	URL       string   `json:"URL,omitempty"`
	Version   string   `json:"version,omitempty"`
	Language  string   `json:"language,omitempty"`
	Container string   `json:"container-title,omitempty"`
	Volume    string   `json:"volume,omitempty"`
	Issue     string   `json:"issue,omitempty"`
	Page      string   `json:"page,omitempty"`
	Publisher string   `json:"publisher,omitempty"`
	Abstract  string   `json:"abstract,omitempty"`
	Extra     []Field  `json:"lite-scholar-fields,omitempty"`
}

func (c Citation) citationKey() string {
	if c.Key != "" {
		return c.Key
	}
	return c.ID
}

type Field struct {
	Format string `json:"format"`
	Name   string `json:"name"`
	Value  string `json:"value"`
}
type Sidecar struct {
	Version  string            `json:"version"`
	Format   string            `json:"format,omitempty"`
	File     string            `json:"sha256"`
	Records  []json.RawMessage `json:"records"`
	Losses   []string          `json:"losses,omitempty"`
	Evidence *Trail            `json:"evidence,omitempty"`
	Checksum string            `json:"metadata_sha256,omitempty"`
}

var key = regexp.MustCompile(`^[\pL\pN\pM:_./+-]{1,200}$`)

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// A JSON decoder can silently replace an unmatched UTF-16 escape. A
// replacement would change a title or a name even in a lossless round trip.
func wellFormedJSON(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		i++
		if i >= len(b) {
			return false
		}
		if b[i] != 'u' {
			continue
		}
		if i+4 >= len(b) {
			return false
		}
		x, err := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
		if err != nil || x == 0 {
			return false
		}
		i += 4
		if x >= 0xdc00 && x <= 0xdfff {
			return false
		}
		if x < 0xd800 || x > 0xdbff {
			continue
		}
		if i+6 >= len(b) || b[i+1] != '\\' || b[i+2] != 'u' {
			return false
		}
		y, err := strconv.ParseUint(string(b[i+3:i+7]), 16, 16)
		if err != nil || y < 0xdc00 || y > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}

// Bound object overhead in addition to the byte limit. Count separators
// outside strings before building a potentially large tree.
func structured(b []byte, limit int) bool {
	quoted := false
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			quoted = !quoted
		case '\\':
			if quoted {
				i++
			}
		case '[', '{', ',', ':':
			if !quoted {
				limit--
				if limit < 0 {
					return false
				}
			}
		}
	}
	return !quoted
}

func csl(data []byte) ([]json.RawMessage, error) {
	if !structured(data, 2_000_000) {
		return nil, library.Invalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if tok, e := d.Token(); e != nil || tok != json.Delim('[') {
		return nil, library.Invalid
	}
	var out []json.RawMessage
	for d.More() {
		var raw json.RawMessage
		if len(out) == maxRows || d.Decode(&raw) != nil || len(raw) > maxField {
			return nil, library.Invalid
		}
		out = append(out, raw)
	}
	if tok, e := d.Token(); e != nil || tok != json.Delim(']') {
		return nil, library.Invalid
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, library.Invalid
	}
	return out, nil
}

func plain(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return (unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r') || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) < 0
}

func date(c Citation) string {
	if len(c.Issued.Parts) == 0 {
		return c.Issued.Raw
	}
	var out []string
	for i, n := range c.Issued.Parts[0] {
		if i == 0 {
			out = append(out, strconv.Itoa(n))
		} else {
			out = append(out, fmt.Sprintf("%02d", n))
		}
	}
	return strings.Join(out, "-")
}

func validDate(s string) bool {
	return (len(s) == 4 || len(s) == 7 || len(s) == 10) && library.Date(s)
}

func citation(raw json.RawMessage) (Citation, error) {
	var c Citation
	var fields map[string]json.RawMessage
	if len(raw) > maxField || !structured(raw, maxFields*16) || !wellFormedJSON(raw) || library.Decode(raw, &fields) != nil || fields == nil || len(fields) > maxFields {
		return c, library.Invalid
	}
	// Numeric citation keys and edition numbers use decimal strings in
	// the text formats. Retain the JSON type and spelling in Records.
	for _, name := range []string{"id", "version", "volume", "issue", "page"} {
		if b := fields[name]; len(b) > 0 && b[0] >= '0' && b[0] <= '9' {
			for _, ch := range b {
				if ch < '0' || ch > '9' {
					return c, library.Invalid
				}
			}
			fields[name] = library.JSON(string(b))
		}
	}
	// Some citation tools serialize calendar components as strings.
	if issued := fields["issued"]; len(issued) > 0 {
		var parts properties
		if json.Unmarshal(issued, &parts) != nil {
			return c, library.Invalid
		}
		if p := parts["date-parts"]; len(p) > 0 {
			var dates [][]json.RawMessage
			if json.Unmarshal(p, &dates) != nil || len(dates) < 1 || len(dates) > 2 {
				return c, library.Invalid
			}
			for _, values := range dates {
				if len(values) < 1 || len(values) > 3 {
					return c, library.Invalid
				}
				for i, v := range values {
					if v[0] != '"' {
						continue
					}
					var s string
					if json.Unmarshal(v, &s) != nil || len(s) > 4 {
						return c, library.Invalid
					}
					n, err := strconv.ParseUint(s, 10, 16)
					if err != nil {
						return c, library.Invalid
					}
					values[i] = library.JSON(n)
				}
			}
			parts["date-parts"] = library.JSON(dates)
			fields["issued"] = library.JSON(parts)
		}
	}
	if json.Unmarshal(library.JSON(fields), &c) != nil {
		return c, library.Invalid
	}
	if c.ID == "" {
		c.ID = c.Key
		if c.ID == "" {
			c.ID = "ls-" + library.Digest(raw)
		}
	}
	if !key.MatchString(c.citationKey()) || len(c.ID) > 1024 || !plain(c.ID) || strings.TrimSpace(c.Title) == "" || len(c.Title) > 4096 || len(c.Abstract) > library.MiB ||
		c.URL != "" && !library.SafeLink(c.URL) || c.DOI != "" && library.DOI(c.DOI) == "" ||
		len(c.Author) > maxFields || len(c.Extra) > maxFields || len(c.Issued.Parts) > 2 {
		return c, library.Invalid
	}
	for _, s := range []string{c.Title, c.Type, c.Version, c.Language, c.Container, c.Volume, c.Issue, c.Page, c.Publisher, c.DOI, c.Issued.Raw} {
		if !plain(s) {
			return c, library.Invalid
		}
	}
	for _, p := range c.Author {
		if (strings.TrimSpace(p.Literal) == "") == (strings.TrimSpace(p.Family) == "") || p.Literal != "" && (p.Family != "" || p.Given != "") ||
			!plain(p.Given) || !plain(p.Family) || !plain(p.Literal) {
			return c, library.Invalid
		}
	}
	for _, parts := range c.Issued.Parts {
		if len(parts) < 1 || len(parts) > 3 || parts[0] < 1000 || !validDate(date(Citation{Issued: Issued{Parts: [][]int{parts}}})) {
			return c, library.Invalid
		}
	}
	return c, nil
}

func inspect(rows []json.RawMessage) ([]Citation, error) {
	if len(rows) == 0 || len(rows) > maxRows {
		return nil, library.Invalid
	}
	seen := make(map[string]bool, len(rows))
	keys := make(map[string]bool, len(rows))
	out := make([]Citation, len(rows))
	total := 0
	for i, raw := range rows {
		total += len(raw) + 1
		if total > maxBytes {
			return nil, library.Invalid
		}
		c, err := citation(raw)
		if err != nil || seen[c.ID] || keys[c.citationKey()] {
			return nil, library.Invalid
		}
		seen[c.ID] = true
		keys[c.citationKey()] = true
		out[i] = c
	}
	return out, nil
}

func Decode(format string, data []byte, side *Sidecar) ([]json.RawMessage, error) {
	if len(data) == 0 || len(data) > maxBytes || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, library.Invalid
	}
	if side != nil {
		if side.File != library.Hash(data) {
			return nil, library.Conflict
		}
		var restored []byte
		var expected Sidecar
		var err error
		switch side.Version {
		case "bibliography/1":
			if _, err = inspect(side.Records); err == nil {
				restored, expected, err = legacyEncode(format, side.Records)
			}
		case "bibliography/2":
			restored, expected, err = EncodeWithTrail(format, side.Records, side.Evidence)
		default:
			return nil, library.Conflict
		}
		if err != nil || !bytes.Equal(data, restored) || !slices.Equal(expected.Losses, side.Losses) || library.Digest(expected) != library.Digest(side) {
			return nil, library.Conflict
		}
		return side.Records, nil
	}
	var rows []json.RawMessage
	var e error
	switch format {
	case "csl":
		rows, e = csl(data)
	case "bibtex":
		rows, e = bibtex(string(data))
	case "ris":
		rows, e = ris(string(data))
	default:
		return nil, library.Invalid
	}
	if e != nil {
		return nil, library.Invalid
	}
	if _, e = inspect(rows); e != nil {
		return nil, e
	}
	if format == "csl" && localTypes(rows) != nil {
		return nil, library.Invalid
	}
	return rows, nil
}

func ReadSidecar(data []byte, trusted string) (*Sidecar, error) {
	var s Sidecar
	if len(data) == 0 || len(data) > maxBytes || !structured(data, 3_000_000) || !wellFormedJSON(data) ||
		library.Decode(data, &s) != nil || !bytes.Equal(library.Canonical(s), data) {
		return nil, library.Invalid
	}
	if s.Version == "bibliography/1" && trusted == "" || trusted != "" && library.Hash(data) != trusted {
		return nil, library.Conflict
	}
	return &s, nil
}
