// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"encoding/json"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var bibTypes = map[string]string{
	"@article": "article-journal", "@misc": "document", "@unpublished": "manuscript",
	"@dataset": "dataset", "@book": "book", "@inproceedings": "paper-conference", "@techreport": "report",
}

var bibFields = map[string]string{
	"title": "title", "doi": "doi", "url": "url", "version": "version", "date": "date", "year": "year",
	"language": "language", "journal": "container", "booktitle": "container", "volume": "volume",
	"number": "issue", "pages": "page", "publisher": "publisher", "abstract": "abstract",
}

func whitespace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// Keep groups distinct from escaped braces until the last author separator
// is read. Name boundaries only occur outside balanced groups.
func bibValue(data string, authors bool) (string, []Person, string, error) {
	invalid := func() (string, []Person, string, error) { return "", nil, "", library.Invalid }
	if data == "" {
		return invalid()
	}
	if data[0] >= '0' && data[0] <= '9' && !authors {
		i := 1
		for i < len(data) && data[i] >= '0' && data[i] <= '9' {
			i++
		}
		return data[:i], nil, data[i:], nil
	}
	end := byte('}')
	if data[0] == '"' {
		end = '"'
	} else if data[0] != '{' {
		return invalid()
	}
	var buf strings.Builder
	depth := 0
	var people []Person
	for i := 1; i < len(data) && i <= maxField; i++ {
		c := data[i]
		if depth == 0 && c == end {
			if authors {
				if len(people) >= maxFields || strings.TrimSpace(buf.String()) == "" {
					return invalid()
				}
				people = append(people, person(buf.String()))
			}
			return buf.String(), people, data[i+1:], nil
		}
		switch c {
		case '\\':
			i++
			if i == len(data) || !strings.ContainsRune("\\{}%&#_$", rune(data[i])) {
				return invalid()
			}
			c = data[i]
		case '{':
			depth++
			if depth >= 16 {
				return invalid()
			}
		case '}':
			depth--
			if depth < 0 {
				return invalid()
			}
		case '^':
			if i+1 < len(data) && data[i+1] == '^' {
				return invalid()
			}
		case 'a', 'A':
			if authors && depth == 0 && whitespace(data[i-1]) && i+3 < len(data) && strings.EqualFold(data[i:i+3], "and") && whitespace(data[i+3]) {
				if len(people) >= maxFields || strings.TrimSpace(buf.String()) == "" {
					return invalid()
				}
				people = append(people, person(buf.String()))
				buf.Reset()
				i += 3
				continue
			}
		}
		buf.WriteByte(c)
	}
	return invalid()
}

func bibtex(data string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	trim := func() { data = strings.TrimLeft(data, " \r\n\t") }
	total := 0
	for trim(); len(data) > 0; trim() {
		header, tail, ok := strings.Cut(data, "{")
		if !ok || len(header) > 32 || len(out) >= maxRows {
			return nil, library.Invalid
		}
		kind := strings.ToLower(strings.TrimSpace(header))
		typ := bibTypes[kind]
		if typ == "" {
			return nil, library.Invalid
		}
		id, tail, ok := strings.Cut(tail, ",")
		if !ok || len(id) > 1024 || !key.MatchString(strings.TrimSpace(id)) {
			return nil, library.Invalid
		}
		row := entry{fields: map[string]string{"id": strings.TrimSpace(id), "type": typ}}
		data = tail
		seen := map[string]bool{"id": true}
		for {
			trim()
			if data == "" {
				return nil, library.Invalid
			}
			if data[0] == '}' {
				data = data[1:]
				break
			}
			name, tail, ok := strings.Cut(data, "=")
			if !ok || len(name) > 256 || len(seen) > maxFields {
				return nil, library.Invalid
			}
			name = strings.ToLower(strings.TrimSpace(name))
			if !key.MatchString(name) || seen[name] {
				return nil, library.Invalid
			}
			seen[name] = true
			data = tail
			trim()
			value, people, rest, err := bibValue(data, name == "author")
			if err != nil {
				return nil, err
			}
			data = rest
			switch name {
			case "author":
				row.authors = people
			case "entrysubtype":
				if category, known := categories[value]; known {
					if "@"+category.bib != kind && value != typ {
						return nil, library.Invalid
					}
					row.fields["type"] = value
				} else {
					row.extra = append(row.extra, Field{"bibtex", name, value})
				}
			default:
				if k := bibFields[name]; k != "" {
					if row.set(k, flat(value)) != nil {
						return nil, library.Invalid
					}
				} else {
					row.extra = append(row.extra, Field{"bibtex", name, value})
				}
			}
			trim()
			if strings.HasPrefix(data, ",") {
				data = data[1:]
			} else if !strings.HasPrefix(data, "}") {
				return nil, library.Invalid
			}
		}
		b, err := row.finish()
		total += len(b) + 1
		if err != nil || total > maxBytes {
			return nil, library.Invalid
		}
		out = append(out, b)
	}
	return out, nil
}
