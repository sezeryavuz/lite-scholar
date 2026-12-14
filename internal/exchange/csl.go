// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"encoding/json"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// CSL input v1 has no preprint type. A local type marker carries this
// distinction through tools that retain custom metadata. It conveys no
// editorial, rights, identity or review status.
const typeMarker = "lite-scholar-item-type"

func portableType(kind string) string {
	switch kind {
	case "preprint":
		return "manuscript"
	case "comment", "story":
		return "post"
	case "news":
		return "webpage"
	case "article", "article-journal", "article-magazine", "article-newspaper", "bill", "book",
		"broadcast", "chapter", "classic", "collection", "dataset", "document", "entry",
		"entry-dictionary", "entry-encyclopedia", "event", "figure", "graphic", "hearing", "interview",
		"legal_case", "legislation", "manuscript", "map", "motion_picture", "musical_score", "pamphlet",
		"paper-conference", "patent", "performance", "periodical", "personal_communication", "post",
		"post-weblog", "regulation", "report", "review", "review-book", "software", "song", "speech",
		"standard", "thesis", "treaty", "webpage":
		return kind
	default:
		return "document"
	}
}

type properties = map[string]json.RawMessage

func scalar(raw json.RawMessage, kinds string) bool {
	if len(raw) == 0 {
		return false
	}
	if raw[0] == '"' {
		return strings.Contains(kinds, "s")
	}
	if raw[0] == 't' || raw[0] == 'f' {
		return strings.Contains(kinds, "b")
	}
	return (raw[0] == '-' || raw[0] >= '0' && raw[0] <= '9') && strings.Contains(kinds, "n")
}

func nameFields(b json.RawMessage) (json.RawMessage, bool) {
	var list []properties
	if json.Unmarshal(b, &list) != nil || list == nil || len(list) > maxFields {
		return nil, false
	}
	for _, p := range list {
		if p == nil {
			return nil, false
		}
		for k, v := range p {
			switch k {
			case "family", "given", "literal", "dropping-particle", "non-dropping-particle", "suffix":
				if !scalar(v, "s") {
					delete(p, k)
				}
			case "static-ordering", "parse-names", "comma-suffix":
				if !scalar(v, "snb") {
					delete(p, k)
				}
			default:
				delete(p, k)
			}
		}
	}
	return library.JSON(list), true
}

func dateFields(b json.RawMessage) (json.RawMessage, bool) {
	var obj properties
	if json.Unmarshal(b, &obj) != nil || obj == nil {
		return nil, false
	}
	for k, v := range obj {
		switch k {
		case "date-parts":
			var values [][]json.RawMessage
			if json.Unmarshal(v, &values) != nil || len(values) == 0 || len(values) > 2 {
				return nil, false
			}
			for _, a := range values {
				if len(a) == 0 || len(a) > 3 {
					return nil, false
				}
				for _, part := range a {
					if !scalar(part, "sn") {
						return nil, false
					}
				}
			}
		case "literal", "raw":
			if !scalar(v, "s") {
				delete(obj, k)
			}
		case "season":
			if !scalar(v, "sn") {
				delete(obj, k)
			}
		case "circa":
			if !scalar(v, "snb") {
				delete(obj, k)
			}
		default:
			delete(obj, k)
		}
	}
	return library.JSON(obj), true
}

// Only project fields with a known representation. Other properties and
// their original JSON types remain bound to the companion file.
func projectField(k string, v json.RawMessage) (json.RawMessage, bool) {
	switch k {
	case "citation-key", "language", "journalAbbreviation", "shortTitle", "abstract", "annote",
		"archive", "archive_collection", "archive_location", "archive-place", "authority", "call-number",
		"citation-label", "collection-title", "container-title", "container-title-short", "dimensions",
		"division", "DOI", "event", "event-title", "event-place", "genre", "ISBN", "ISSN",
		"jurisdiction", "keyword", "medium", "note", "original-publisher", "original-publisher-place",
		"original-title", "part-title", "PMCID", "PMID", "publisher", "publisher-place", "references",
		"reviewed-genre", "reviewed-title", "scale", "section", "source", "status", "title",
		"title-short", "URL", "version", "volume-title", "volume-title-short", "year-suffix":
		return v, scalar(v, "s")
	case "id", "chapter-number", "citation-number", "collection-number", "edition",
		"first-reference-note-number", "issue", "locator", "number", "number-of-pages",
		"number-of-volumes", "page", "page-first", "part", "printing", "supplement", "volume":
		return v, scalar(v, "sn")
	case "accessed", "available-date", "event-date", "issued", "original-date", "submitted":
		return dateFields(v)
	case "author", "chair", "collection-editor", "compiler", "composer", "container-author",
		"contributor", "curator", "director", "editor", "editorial-director", "executive-producer",
		"guest", "host", "interviewer", "illustrator", "narrator", "organizer", "original-author",
		"performer", "producer", "recipient", "reviewed-author", "script-writer", "series-creator",
		"translator":
		return nameFields(v)
	case "categories":
		var a []json.RawMessage
		if json.Unmarshal(v, &a) != nil || a == nil {
			return nil, false
		}
		for _, x := range a {
			if !scalar(x, "s") {
				return nil, false
			}
		}
		return v, true
	case "custom":
		return v, v[0] == '{'
	}
	return nil, false
}

func projectCSL(source json.RawMessage, c Citation) (json.RawMessage, error) {
	var original properties
	if json.Unmarshal(source, &original) != nil {
		return nil, library.Invalid
	}
	obj := properties{}
	for k, v := range original {
		if p, ok := projectField(k, v); ok {
			obj[k] = p
		}
	}
	if len(obj["id"]) == 0 || string(obj["id"]) == `""` {
		obj["id"] = library.JSON(c.ID)
	}
	obj["title"] = library.JSON(c.Title)
	if c.Version != "" {
		obj["version"] = library.JSON(c.Version)
	}
	kind := portableType(c.Type)
	obj["type"] = library.JSON(kind)
	if c.Type != "" && kind != c.Type {
		extra := properties{}
		if v, ok := obj["custom"]; ok {
			if json.Unmarshal(v, &extra) != nil || extra[typeMarker] != nil {
				return nil, library.Invalid
			}
		}
		extra[typeMarker] = library.JSON(c.Type)
		obj["custom"] = library.JSON(extra)
	}
	return library.JSON(obj), nil
}

// Interpret our convention only after duplicate-key and depth checks.
// Do not grant a generic document a different domain through an extension.
func localTypes(rows []json.RawMessage) error {
	for i, b := range rows {
		var item, extra properties
		var marker, kind string
		if json.Unmarshal(b, &item) != nil {
			return library.Invalid
		}
		if item["custom"] == nil || json.Unmarshal(item["custom"], &extra) != nil || extra[typeMarker] == nil {
			continue
		}
		if json.Unmarshal(extra[typeMarker], &marker) != nil || json.Unmarshal(item["type"], &kind) != nil {
			return library.Invalid
		}
		switch marker {
		case "preprint", "story", "comment", "news":
			if portableType(marker) != kind {
				return library.Invalid
			}
			item["type"] = library.JSON(marker)
			delete(extra, typeMarker)
			if len(extra) == 0 {
				delete(item, "custom")
			} else {
				item["custom"] = library.JSON(extra)
			}
			rows[i] = library.JSON(item)
		}
	}
	return nil
}
