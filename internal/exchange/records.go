// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type entry struct {
	fields  map[string]string
	authors []Person
	extra   []Field
	count   int
}

func (r *entry) set(name, value string) error {
	if _, dup := r.fields[name]; dup || len(value) > maxField {
		return library.Invalid
	}
	r.fields[name] = value
	return nil
}

func person(s string) Person {
	s = flat(s)
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		return Person{Literal: s[1 : len(s)-1]}
	}
	family, given, ok := strings.Cut(s, ",")
	if ok {
		return Person{Family: strings.TrimSpace(family), Given: strings.TrimSpace(given)}
	}
	return Person{Family: s}
}

func (r *entry) finish() (json.RawMessage, error) {
	f := r.fields
	c := Citation{
		ID: f["id"], Title: f["title"], DOI: f["doi"], URL: f["url"], Version: f["version"],
		Type: f["type"], Author: r.authors, Language: f["language"], Container: f["container"],
		Volume: f["volume"], Issue: f["issue"], Page: f["page"], Publisher: f["publisher"],
		Abstract: f["abstract"], Extra: r.extra,
	}
	if v := f["end"]; v != "" {
		if c.Page == "" {
			return nil, library.Invalid
		}
		c.Page += "-" + v
	}
	normalizedDate := func(s string) string {
		if !strings.Contains(s, "/") {
			return s
		}
		if strings.Contains(s, "-") || len(s) > 11 {
			return "invalid"
		}
		return strings.TrimRight(strings.ReplaceAll(s, "/", "-"), "-")
	}
	d := normalizedDate(f["date"])
	y := normalizedDate(f["year"])
	if d == "" {
		d = y
	}
	if y != "" && y != d && !(len(y) == 4 && strings.HasPrefix(d, y+"-")) {
		return nil, library.Invalid
	}
	if d != "" {
		if !validDate(d) {
			return nil, library.Invalid
		}
		var parts []int
		for _, v := range strings.Split(d, "-") {
			n, _ := strconv.Atoi(v)
			parts = append(parts, n)
		}
		c.Issued.Parts = [][]int{parts}
	}
	if c.ID == "" {
		c.ID = "ls-" + library.Digest(c)
		c.Extra = append(c.Extra, Field{Format: "generated", Name: "id", Value: c.ID})
	}
	data := library.JSON(c)
	if len(data) > maxField {
		return nil, library.Invalid
	}
	return data, nil
}

var risTypes = map[string]string{
	"JOUR": "article-journal", "DATA": "dataset", "UNPB": "manuscript", "BOOK": "book",
	"CONF": "paper-conference", "RPRT": "report", "GEN": "document", "MISC": "document",
}

var risFields = map[string]string{
	"ID": "id", "TI": "title", "T1": "title", "DO": "doi", "UR": "url", "ET": "version",
	"PY": "year", "DA": "date", "Y1": "date", "LA": "language", "T2": "container", "JF": "container",
	"JO": "container", "VL": "volume", "IS": "issue", "SP": "page", "EP": "end", "PB": "publisher",
	"AB": "abstract", "N2": "abstract",
}

func (r *entry) risField(tag, value string) error {
	r.count++
	if r.count > maxFields || len(value) > maxField {
		return library.Invalid
	}
	if tag == "AU" || tag == "A1" {
		r.authors = append(r.authors, person(value))
		return nil
	}
	if tag == "C1" && strings.HasPrefix(value, "LiteScholar/") {
		typ := strings.TrimPrefix(value, "LiteScholar/")
		if typ == "preprint" && r.fields["type"] == "manuscript" || typ == "article" && r.fields["type"] == "article-journal" {
			r.fields["type"] = typ
			return nil
		}
		return library.Invalid
	}
	if f := risFields[tag]; f != "" {
		return r.set(f, value)
	}
	r.extra = append(r.extra, Field{"ris", tag, value})
	return nil
}

func ris(data string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	var row *entry
	var current string
	var value strings.Builder
	total := 0
	for line := range strings.Lines(data) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if len(line) > maxField || strings.ContainsRune(line, '\r') {
			return nil, library.Invalid
		}
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if current == "" || value.Len()+len(line) > maxField {
				return nil, library.Invalid
			}
			value.WriteByte(' ')
			value.WriteString(strings.TrimSpace(line))
			continue
		}
		if len(line) < 5 || line[2:5] != "  -" || line[0] < 'A' || line[0] > 'Z' || !(line[1] >= '0' && line[1] <= '9' || line[1] >= 'A' && line[1] <= 'Z') {
			return nil, library.Invalid
		}
		if current != "" {
			if row.risField(current, value.String()) != nil {
				return nil, library.Invalid
			}
			current = ""
			value.Reset()
		}
		tag, v := line[:2], strings.TrimSpace(line[5:])
		switch tag {
		case "TY":
			if row != nil || v == "" || len(out) >= maxRows {
				return nil, library.Invalid
			}
			row = &entry{fields: map[string]string{"type": risTypes[v]}}
			if row.fields["type"] == "" {
				row.fields["type"] = "document"
				row.extra = append(row.extra, Field{"ris", tag, v})
			}
		case "ER":
			if row == nil || v != "" {
				return nil, library.Invalid
			}
			b, err := row.finish()
			total += len(b) + 1
			if err != nil || total > maxBytes {
				return nil, library.Invalid
			}
			out = append(out, b)
			row = nil
		default:
			if row == nil {
				return nil, library.Invalid
			}
			current = tag
			value.WriteString(v)
		}
	}
	if row != nil {
		return nil, library.Invalid
	}
	return out, nil
}
