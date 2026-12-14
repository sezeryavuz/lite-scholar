// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Reconstruct the previous wire format only to validate older file pairs.
// It escaped structural braces in names and omitted the loss list from
// checks. Never issue new files or infer unbound fields with this codec.
func legacyNames(c Citation) []string {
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
func legacyEncode(format string, records []json.RawMessage) ([]byte, Sidecar, error) {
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
			for _, pair := range [][2]string{{"title", c.Title}, {"author", strings.Join(legacyNames(c), " and ")}, {"doi", c.DOI}, {"url", c.URL}, {"version", c.Version}, {"date", date(c)}, {"year", strings.SplitN(date(c), "-", 2)[0]}, {"entrysubtype", c.Type}} {
				if pair[1] != "" {
					fmt.Fprintf(&out, "  %s = {%s},\n", pair[0], escape(pair[1]))
				}
			}
			out.WriteString("}\n")
		} else if format == "ris" {
			fmt.Fprintf(&out, "TY  - %s\nID  - %s\n", kind, c.ID)
			for _, a := range legacyNames(c) {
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
