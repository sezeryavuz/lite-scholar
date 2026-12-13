// Package exchange reads a bounded data-only subset of bibliography formats.
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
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
	ID      string   `json:"id,omitempty"`
	Type    string   `json:"type,omitempty"`
	Title   string   `json:"title,omitempty"`
	Author  []Person `json:"author,omitempty"`
	Issued  Issued   `json:"issued,omitempty"`
	DOI     string   `json:"DOI,omitempty"`
	URL     string   `json:"URL,omitempty"`
	Version string   `json:"version,omitempty"`
}
type Sidecar struct {
	Version string            `json:"version,omitempty"`
	File    string            `json:"sha256,omitempty"`
	Records []json.RawMessage `json:"records,omitempty"`
	Losses  []string          `json:"losses,omitempty"`
}

var key = regexp.MustCompile(`^[A-Za-z0-9:_./+-]{1,200}$`)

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
func names(c Citation) []string {
	var a []string
	for _, p := range c.Author {
		if p.Literal != "" {
			a = append(a, "{"+p.Literal+"}")
		} else if p.Given != "" {
			a = append(a, p.Family+", "+p.Given)
		} else {
			a = append(a, p.Family)
		}
	}
	return a
}
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }
func escape(s string) string {
	return strings.NewReplacer("\\", "\\\\", "{", "\\{", "}", "\\}", "%", "\\%", "&", "\\&", "#", "\\#", "_", "\\_", "$", "\\$").Replace(flat(s))
}
func Encode(format string, records []json.RawMessage) ([]byte, Sidecar, error) {
	side := Sidecar{Version: "bibliography/1", Records: records}
	var out bytes.Buffer
	seen := map[string]bool{}
	if len(records) == 0 || len(records) > 10000 {
		return nil, side, library.Invalid
	}
	for i, raw := range records {
		var c Citation
		if json.Unmarshal(raw, &c) != nil || c.Title == "" || !key.MatchString(c.ID) || seen[c.ID] || c.URL != "" && !library.SafeLink(c.URL) {
			return nil, side, library.Invalid
		}
		seen[c.ID] = true
		if format == "csl" {
			continue
		}
		kind := "MISC"
		bib := "misc"
		switch c.Type {
		case "article-journal", "article":
			kind = "JOUR"
			bib = "article"
		case "dataset":
			kind = "DATA"
		case "preprint":
			kind = "UNPB"
			bib = "unpublished"
		}
		side.Losses = append(side.Losses, fmt.Sprintf("%d · type detail, extension fields, aliases, edition links and exact spacing require the sidecar", i+1))
		if format == "bibtex" {
			fmt.Fprintf(&out, "@%s{%s,\n", bib, c.ID)
			for _, pair := range [][2]string{{"title", c.Title}, {"author", strings.Join(names(c), " and ")}, {"doi", c.DOI}, {"url", c.URL}, {"version", c.Version}, {"date", date(c)}, {"year", strings.Split(date(c), "-")[0]}, {"entrysubtype", c.Type}} {
				if pair[1] != "" {
					fmt.Fprintf(&out, "  %s = {%s},\n", pair[0], escape(pair[1]))
				}
			}
			out.WriteString("}\n")
		} else if format == "ris" {
			fmt.Fprintf(&out, "TY  - %s\nID  - %s\n", kind, c.ID)
			for _, a := range names(c) {
				fmt.Fprintf(&out, "AU  - %s\n", flat(a))
			}
			for _, pair := range [][2]string{{"TI", c.Title}, {"DO", c.DOI}, {"UR", c.URL}, {"ET", c.Version}, {"DA", strings.ReplaceAll(date(c), "-", "/")}} {
				if pair[1] != "" {
					fmt.Fprintf(&out, "%s  - %s\n", pair[0], flat(pair[1]))
				}
			}
			out.WriteString("ER  - \n\n")
		} else {
			return nil, side, library.Invalid
		}
	}
	data := out.Bytes()
	if format == "csl" {
		data = library.Canonical(records)
	}
	side.File = library.Hash(data)
	return data, side, nil
}
func Decode(format string, data []byte, side *Sidecar) ([]json.RawMessage, error) {
	if len(data) > 64*library.MiB || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, library.Invalid
	}
	var out []json.RawMessage
	var e error
	switch format {
	case "csl":
		e = library.Decode(data, &out)
	case "bibtex":
		out, e = bibtex(string(data))
	case "ris":
		out, e = ris(string(data))
	default:
		return nil, library.Invalid
	}
	if e != nil || len(out) == 0 || len(out) > 10000 {
		return nil, library.Invalid
	}
	keys := map[string]bool{}
	for _, raw := range out {
		var c Citation
		if json.Unmarshal(raw, &c) != nil || !key.MatchString(c.ID) || keys[c.ID] || c.Title == "" || c.URL != "" && !library.SafeLink(c.URL) {
			return nil, library.Invalid
		}
		keys[c.ID] = true
	}
	if side != nil {
		if side.Version != "bibliography/1" || side.File != library.Hash(data) || len(side.Records) != len(out) {
			return nil, library.Conflict
		}
		regenerated, _, err := Encode(format, side.Records)
		if err != nil || !bytes.Equal(data, regenerated) {
			return nil, library.Conflict
		}
		return side.Records, nil
	}
	return out, nil
}
func from(fields map[string]string, people []string) json.RawMessage {
	c := Citation{ID: fields["id"], Title: fields["title"], DOI: fields["doi"], URL: fields["url"], Version: fields["version"], Type: fields["type"]}
	if c.Type == "" {
		c.Type = "article-journal"
	}
	d := strings.TrimRight(strings.ReplaceAll(fields["date"], "/", "-"), "-")
	if d == "" {
		d = fields["year"]
	}
	if library.Date(d) {
		var parts []int
		for _, v := range strings.Split(d, "-") {
			n, _ := strconv.Atoi(v)
			parts = append(parts, n)
		}
		c.Issued.Parts = [][]int{parts}
	} else {
		c.Issued.Raw = d
	}
	for _, name := range people {
		if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
			c.Author = append(c.Author, Person{Literal: name[1 : len(name)-1]})
		} else {
			family, given, _ := strings.Cut(name, ", ")
			c.Author = append(c.Author, Person{Family: family, Given: given})
		}
	}
	return library.JSON(c)
}
func ris(data string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	var authors []string
	var fields map[string]string
	last := ""
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, " ") && last != "" {
			if last == "author" {
				authors[len(authors)-1] += " " + strings.TrimSpace(line)
			} else {
				fields[last] += " " + strings.TrimSpace(line)
			}
			continue
		}
		if len(line) < 5 || line[2:5] != "  -" {
			return nil, library.Invalid
		}
		tag, value := line[:2], strings.TrimSpace(line[5:])
		last = ""
		if tag == "TY" {
			if fields != nil {
				return nil, library.Invalid
			}
			fields = map[string]string{"type": map[string]string{"JOUR": "article-journal", "DATA": "dataset", "UNPB": "preprint"}[value]}
			continue
		}
		if fields == nil {
			return nil, library.Invalid
		}
		if tag == "ER" {
			out = append(out, from(fields, authors))
			fields = nil
			authors = nil
			continue
		}
		if tag == "AU" || tag == "A1" {
			authors = append(authors, value)
			last = "author"
			continue
		}
		last = map[string]string{"ID": "id", "TI": "title", "T1": "title", "DO": "doi", "UR": "url", "ET": "version", "PY": "year", "DA": "date"}[tag]
		if last != "" {
			fields[last] = value
		}
	}
	if fields != nil {
		return nil, library.Invalid
	}
	return out, nil
}
func bibtex(data string) ([]json.RawMessage, error) {
	var out []json.RawMessage
	trim := func() { data = strings.TrimLeft(data, " \r\n\t") }
	for trim(); len(data) > 0; trim() {
		header, tail, ok := strings.Cut(data, "{")
		if !ok {
			return nil, library.Invalid
		}
		kind := strings.ToLower(strings.TrimSpace(header))
		switch kind {
		case "@" + "article", "@" + "misc", "@" + "unpublished":
		default:
			return nil, library.Invalid
		}
		id, tail, ok := strings.Cut(tail, ",")
		if !ok {
			return nil, library.Invalid
		}
		fields := map[string]string{"id": strings.TrimSpace(id)}
		data = tail
		var people []string
		for {
			trim()
			if len(data) == 0 {
				return nil, library.Invalid
			}
			if data[0] == '}' {
				data = data[1:]
				break
			}
			k, tail, ok := strings.Cut(data, "=")
			if !ok {
				return nil, library.Invalid
			}
			k = strings.ToLower(strings.TrimSpace(k))
			if !key.MatchString(k) {
				return nil, library.Invalid
			}
			data = tail
			trim()
			if len(data) == 0 || data[0] != '{' {
				return nil, library.Invalid
			}
			data = data[1:]
			var v strings.Builder
			depth := 1
			for len(data) > 0 && depth > 0 {
				c := data[0]
				data = data[1:]
				switch c {
				case '\\':
					if len(data) == 0 || !strings.ContainsRune("\\{}%&#_$", rune(data[0])) {
						return nil, library.Invalid
					}
					c = data[0]
					data = data[1:]
				case '{':
					depth++
					if depth > 16 {
						return nil, library.Invalid
					}
				case '}':
					depth--
					if depth == 0 {
						continue
					}
				}
				v.WriteByte(c)
			}
			if depth != 0 {
				return nil, library.Invalid
			}
			if k == "author" {
				people = strings.Split(v.String(), " and ")
			} else {
				if k == "entrysubtype" {
					k = "type"
				}
				fields[k] = v.String()
			}
			trim()
			if strings.HasPrefix(data, ",") {
				data = data[1:]
			}
		}
		out = append(out, from(fields, people))
	}
	return out, nil
}
