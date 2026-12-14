// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func escape(s string) string {
	return strings.NewReplacer("\\", "\\\\", "{", "\\{", "}", "\\}", "%", "\\%", "&", "\\&", "#", "\\#", "_", "\\_", "$", "\\$").Replace(flat(s))
}

type category struct{ bib, ris string }

var categories = map[string]category{
	"article-journal":  {"article", "JOUR"},
	"article":          {"article", "JOUR"},
	"dataset":          {"misc", "DATA"},
	"preprint":         {"unpublished", "UNPB"},
	"manuscript":       {"unpublished", "UNPB"},
	"book":             {"book", "BOOK"},
	"paper-conference": {"inproceedings", "CONF"},
	"report":           {"techreport", "RPRT"},
	"document":         {"misc", "GEN"},
}

func name(p Person, bib bool) string {
	if p.Literal != "" {
		if bib {
			return "{" + escape(p.Literal) + "}"
		}
		return "{" + flat(p.Literal) + "}"
	}
	family, given := flat(p.Family), flat(p.Given)
	if bib {
		family = escape(family)
		given = escape(given)
	}
	if given != "" {
		return family + ", " + given
	}
	return family
}

func render(out *bytes.Buffer, format string, c Citation) error {
	kind, ok := categories[c.Type]
	if !ok {
		kind = categories["document"]
	}
	d := date(c)
	if !validDate(d) {
		if len(d) > 10 && library.Date(d) {
			d = d[:10]
		} else {
			d = ""
		}
	}
	if format == "bibtex" {
		fmt.Fprintf(out, "@%s{%s,\n", kind.bib, c.citationKey())
		if len(c.Author) > 0 {
			names := make([]string, len(c.Author))
			for i, p := range c.Author {
				names[i] = name(p, true)
			}
			fmt.Fprintf(out, "  author = {%s},\n", strings.Join(names, " and "))
		}
		venue := "journal"
		if c.Type == "paper-conference" {
			venue = "booktitle"
		}
		subtype := ""
		if ok {
			subtype = c.Type
		}
		for _, p := range [][2]string{
			{"title", c.Title}, {"doi", c.DOI}, {"url", c.URL}, {"version", c.Version},
			{"date", d}, {"year", strings.SplitN(d, "-", 2)[0]}, {"entrysubtype", subtype},
			{"language", c.Language}, {venue, c.Container}, {"volume", c.Volume}, {"number", c.Issue},
			{"pages", c.Page}, {"publisher", c.Publisher},
		} {
			if p[1] != "" {
				fmt.Fprintf(out, "  %s = {%s},\n", p[0], escape(p[1]))
			}
		}
		out.WriteString("}\n")
	} else if format == "ris" {
		fmt.Fprintf(out, "TY  - %s\nID  - %s\n", kind.ris, c.citationKey())
		if c.Type == "preprint" || c.Type == "article" {
			fmt.Fprintf(out, "C1  - LiteScholar/%s\n", c.Type)
		}
		for _, a := range c.Author {
			fmt.Fprintf(out, "AU  - %s\n", name(a, false))
		}
		first, last, _ := strings.Cut(c.Page, "-")
		for _, p := range [][2]string{
			{"TI", c.Title}, {"DO", c.DOI}, {"UR", c.URL}, {"ET", c.Version},
			{"DA", strings.ReplaceAll(d, "-", "/")}, {"LA", c.Language}, {"T2", c.Container},
			{"VL", c.Volume}, {"IS", c.Issue}, {"SP", first}, {"EP", last}, {"PB", c.Publisher},
		} {
			if p[1] != "" {
				fmt.Fprintf(out, "%s  - %s\n", p[0], flat(p[1]))
			}
		}
		out.WriteString("ER  - \n\n")
	} else {
		return library.Invalid
	}
	if out.Len() > maxBytes {
		return library.Invalid
	}
	return nil
}

// Compare the actual projection with its source. Use only known field names
// or stable positions in the sorted object. Never print unknown input keys.
func differences(row int, before, after json.RawMessage) []string {
	var a, b map[string]json.RawMessage
	_ = json.Unmarshal(before, &a)
	_ = json.Unmarshal(after, &b)
	var keys []string
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	var messages []string
	for n, k := range keys {
		v, old := a[k]
		w, next := b[k]
		if old && next && library.Digest(v) == library.Digest(w) {
			continue
		}
		label := k
		switch k {
		case "id", "citation-key", "custom", "title", "author", "version", "type", "issued",
			"DOI", "URL", "abstract", "container-title", "page", "issue", "volume", "language", "publisher",
			"alias", "aliases", "edition", "links", "note", "keyword", "ISSN", "ISBN", "license", "editor",
			"lite-scholar-fields":
		default:
			label = fmt.Sprintf("extension at sorted position %d", n+1)
		}
		why := "normalized or partial, exact value in sidecar"
		if !next {
			why = "sidecar only"
		}
		if !old {
			why = "added to the text projection"
		}
		if k == "id" && (!old || string(v) == `""` || string(v) == "null") {
			why = "deterministic citation key assigned"
		}
		if k == "id" && old && next && string(v) != "\"\"" && string(v) != "null" {
			why = "text key or JSON type changed, original ID in sidecar"
		}
		if k == "type" && old && next {
			why = "mapped to the target vocabulary, original type in sidecar"
		}
		if k == "custom" && next {
			why = "local item type recorded for reimport"
		}
		if k == "citation-key" && !next {
			why = "used as text citation key, original ID in sidecar"
		}
		if k == "issued" && old && next {
			why = "calendar projection, original date structure and precision in sidecar"
		}
		if k == "author" && old && next {
			why = "name structure or spacing changed, inspect author list before use"
		}
		messages = append(messages, fmt.Sprintf("%d · %s · %s", row, label, why))
	}
	return messages
}

func Encode(format string, rows []json.RawMessage) ([]byte, Sidecar, error) {
	return EncodeWithTrail(format, rows, nil)
}

func EncodeWithTrail(format string, rows []json.RawMessage, trail *Trail) ([]byte, Sidecar, error) {
	side := Sidecar{Version: "bibliography/2", Format: format, Records: rows, Evidence: trail}
	records, e := inspect(rows)
	if e != nil {
		return nil, side, e
	}
	if trail != nil {
		if !trail.valid(records) {
			return nil, side, library.Conflict
		}
		side.Losses = append(side.Losses, "Edition and source identifiers, evidence links, omissions and coverage stay in the private sidecar")
		for i, v := range trail.Editions {
			if v.OmittedLink != "" {
				side.Losses = append(side.Losses, fmt.Sprintf("%d · URL · special discussion link in sidecar only", i+1))
			}
		}
	}
	var file []byte
	if format == "csl" {
		projected := make([]json.RawMessage, len(rows))
		for i, raw := range rows {
			projected[i], e = projectCSL(raw, records[i])
			if e != nil {
				return nil, side, e
			}
			side.Losses = append(side.Losses, differences(i+1, raw, projected[i])...)
			if len(side.Losses) > 200000 {
				return nil, side, library.Invalid
			}
		}
		file = library.Canonical(projected)
	} else {
		var out bytes.Buffer
		for _, c := range records {
			if e = render(&out, format, c); e != nil {
				return nil, side, e
			}
		}
		file = out.Bytes()
		projected, err := Decode(format, file, nil)
		if err != nil || len(projected) != len(rows) {
			return nil, side, library.Invalid
		}
		for i, raw := range rows {
			side.Losses = append(side.Losses, differences(i+1, raw, projected[i])...)
			if len(side.Losses) > 200000 {
				return nil, side, library.Invalid
			}
		}
	}
	if len(file) > maxBytes {
		return nil, side, library.Invalid
	}
	side.File = library.Hash(file)
	side.Checksum = library.Digest(side)
	b := library.Canonical(side)
	// Never promise a sidecar that the reader cannot consume.
	if len(b) > maxBytes || !structured(b, 3_000_000) || library.Decode(b, &Sidecar{}) != nil {
		return nil, side, library.Invalid
	}
	return file, side, nil
}
