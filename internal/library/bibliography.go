// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

const BibliographyTypeMarker = "lite-scholar-item-type"

// A private convention distinguishes preprints and non-scholarly sources
// in a portable CSL file. It confers no rights or editorial status.
func PortableKind(local string) string {
	switch local {
	case "preprint":
		return "manuscript"
	case "story", "comment":
		return "post"
	case "news":
		return "webpage"
	}
	return ""
}

func (s *Store) CSL(b []byte, r Rights) ([]Edition, error) {
	return s.ImportBibliography("csl", b, r)
}

type importedCitation struct {
	ID                                        json.RawMessage
	Key                                       string `json:"citation-key"`
	Title, Abstract, Type, DOI, URL, Language string
	Version                                   json.RawMessage
	Custom                                    map[string]json.RawMessage
	Issued                                    struct {
		Parts [][]json.RawMessage `json:"date-parts"`
		Raw   string
	}
}

// Preserve integer identifiers beyond the exact range of float64.
func citationString(b json.RawMessage) (string, error) {
	if len(b) == 0 || string(b) == "null" {
		return "", nil
	}
	var value string
	if b[0] == '"' {
		if json.Unmarshal(b, &value) != nil {
			return "", Invalid
		}
	} else if b[0] == '-' || b[0] >= '0' && b[0] <= '9' {
		value = string(b)
	} else {
		return "", Invalid
	}
	if strings.IndexFunc(value, unicode.IsControl) != -1 {
		return "", Invalid
	}
	return value, nil
}

func (c importedCitation) date() (string, error) {
	if len(c.Issued.Parts) == 0 {
		if Date(c.Issued.Raw) {
			return c.Issued.Raw, nil
		}
		return "", nil
	}
	if len(c.Issued.Parts) > 2 {
		return "", Invalid
	}
	var start string
	for i, parts := range c.Issued.Parts {
		if len(parts) < 1 || len(parts) > 3 {
			return "", Invalid
		}
		var v []string
		for j, p := range parts {
			text, err := citationString(p)
			if err != nil || j == 0 && len(text) != 4 || j > 0 && len(text) > 2 {
				return "", Invalid
			}
			n, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				return "", Invalid
			}
			if j == 0 {
				v = append(v, text)
			} else {
				v = append(v, fmt.Sprintf("%02d", n))
			}
		}
		d := strings.Join(v, "-")
		if !Date(d) {
			return "", Invalid
		}
		if i == 0 {
			start = d
		}
	}
	return start, nil
}

// ImportBibliography receives CSL records in their original order, after
// parsing a selected text format when necessary. The format is part of
// source identity. Never relabel previously stored records on upgrade.
func (s *Store) ImportBibliography(source string, b []byte, r Rights) ([]Edition, error) {
	if !one(source, "csl", "ris", "bibtex") || len(b) > 64*MiB {
		return nil, Invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if token, e := d.Token(); e != nil || token != json.Delim('[') {
		return nil, Invalid
	}
	var items []Input
	ids, keys := map[string]bool{}, map[string]bool{}
	for d.More() {
		var raw json.RawMessage
		var c importedCitation
		if len(items) >= 10000 || d.Decode(&raw) != nil || len(raw) > 8*MiB ||
			verifyRecord(raw) != nil || json.Unmarshal(raw, &c) != nil || strings.TrimSpace(c.Title) == "" {
			return nil, Invalid
		}
		id, e := citationString(c.ID)
		if e != nil || strings.IndexFunc(c.Key, unicode.IsControl) != -1 {
			return nil, Invalid
		}
		if id == "" {
			id = c.Key
		}
		if id == "" {
			id = Digest(raw)
		}
		key := c.Key
		if key == "" {
			key = id
		}
		if ids[id] || keys[key] {
			return nil, Invalid
		}
		ids[id], keys[key] = true, true
		date, e := c.date()
		if e != nil {
			return nil, e
		}
		version, e := citationString(c.Version)
		if e != nil {
			return nil, e
		}
		if tag := c.Custom[BibliographyTypeMarker]; tag != nil {
			var kind string
			if json.Unmarshal(tag, &kind) != nil {
				return nil, Invalid
			}
			if expected := PortableKind(kind); expected != "" {
				if c.Type != expected {
					return nil, Invalid
				}
				c.Type = kind
			}
		}
		if c.Type == "" {
			c.Type = "document"
		}
		if c.URL != "" && !SafeLink(c.URL) {
			return nil, errors.New("unsafe_link")
		}
		items = append(items, Input{Meta: Edition{
			Title: c.Title, Abstract: c.Abstract, Version: version, Language: c.Language, Kind: c.Type, Date: date,
			DOI: c.DOI, Link: c.URL, Native: id, Source: source, Rights: r, CSL: raw,
		}})
	}
	if token, e := d.Token(); e != nil || token != json.Delim(']') {
		return nil, Invalid
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, Invalid
	}
	return s.Import(items)
}

func verifyRecord(raw json.RawMessage) error {
	// Count the surrounding list towards the normal JSON depth limit.
	if !ValidJSONEscapes(raw) {
		return Invalid
	}
	var one []json.RawMessage
	wrapped := make([]byte, 0, len(raw)+2)
	wrapped = append(wrapped, '[')
	wrapped = append(wrapped, raw...)
	return Decode(append(wrapped, ']'), &one)
}

// Merge source fields without rounding IDs or introducing a case variant
// of a field already present in the edition projection.
func mergeCitation(dest map[string]any, raw json.RawMessage) error {
	var original map[string]any
	if Decode(raw, &original) != nil {
		return Damaged
	}
	defaults := map[string]string{}
	for k := range dest {
		defaults[strings.ToLower(k)] = k
	}
	for k, v := range original {
		if field := defaults[strings.ToLower(k)]; field != "" {
			k = field
		}
		if k == "id" && (v == nil || v == "") {
			continue
		}
		dest[k] = v
	}
	return nil
}

// ValidJSONEscapes checks identity-bearing records before decoding.
// A JSON decoder can silently replace an unmatched UTF-16 escape. A
// replacement would change a title or a name even in a lossless round trip.
func ValidJSONEscapes(b []byte) bool {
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
