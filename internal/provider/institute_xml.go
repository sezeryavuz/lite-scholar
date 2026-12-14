// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const oaiNS = "http://www.openarchives.org/OAI/2.0/"

type instituteDescription struct {
	Names     []string `xml:"http://www.openarchives.org/OAI/2.0/ repositoryName"`
	URLs      []string `xml:"http://www.openarchives.org/OAI/2.0/ baseURL"`
	Protocols []string `xml:"http://www.openarchives.org/OAI/2.0/ protocolVersion"`
	Dates     []string `xml:"http://www.openarchives.org/OAI/2.0/ earliestDatestamp"`
	Deletion  []string `xml:"http://www.openarchives.org/OAI/2.0/ deletedRecord"`
	Precision []string `xml:"http://www.openarchives.org/OAI/2.0/ granularity"`
	Addresses []string `xml:"http://www.openarchives.org/OAI/2.0/ adminEmail"`
}

func (v instituteDescription) matches() bool {
	only := func(values []string, expected string) bool { return len(values) == 1 && values[0] == expected }
	return only(v.Names, instituteName) && only(v.URLs, instituteBase) && only(v.Protocols, "2.0") && only(v.Dates, "2025-01-01") &&
		only(v.Deletion, instituteDeleted) && only(v.Precision, instituteGrain) && len(v.Addresses) == 1 && strings.TrimSpace(v.Addresses[0]) != ""
}

type instituteSets struct {
	Values []struct {
		Keys  []string `xml:"http://www.openarchives.org/OAI/2.0/ setSpec"`
		Names []string `xml:"http://www.openarchives.org/OAI/2.0/ setName"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ set"`
	Other []struct{} `xml:",any"`
}

func (s instituteSets) matches() bool {
	if len(s.Other) != 0 || len(s.Values) == 0 || len(s.Values) > 32 {
		return false
	}
	found := false
	ids := map[string]bool{}
	for _, v := range s.Values {
		if len(v.Keys) != 1 || len(v.Names) != 1 || ids[v.Keys[0]] || v.Keys[0] == "" || v.Names[0] == "" {
			return false
		}
		ids[v.Keys[0]] = true
		if v.Keys[0] == instituteSet {
			if v.Names[0] != "Canopy observations" {
				return false
			}
			found = true
		}
	}
	return found
}

type instituteResults struct {
	Records []oaRecord `xml:"http://www.openarchives.org/OAI/2.0/ record"`
	Tokens  []oaToken  `xml:"http://www.openarchives.org/OAI/2.0/ resumptionToken"`
	Other   []struct{} `xml:",any"`
}

type instituteMessage struct {
	XMLName  xml.Name `xml:"http://www.openarchives.org/OAI/2.0/ OAI-PMH"`
	Times    []string `xml:"http://www.openarchives.org/OAI/2.0/ responseDate"`
	Requests []struct {
		Attr  []xml.Attr `xml:",any,attr"`
		URL   string     `xml:",chardata"`
		Other []struct{} `xml:",any"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ request"`
	Errors []struct {
		Code string `xml:"code,attr"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ error"`
	Details []instituteDescription `xml:"http://www.openarchives.org/OAI/2.0/ Identify"`
	Sets    []instituteSets        `xml:"http://www.openarchives.org/OAI/2.0/ ListSets"`
	Single  []instituteResults     `xml:"http://www.openarchives.org/OAI/2.0/ GetRecord"`
	Lists   []instituteResults     `xml:"http://www.openarchives.org/OAI/2.0/ ListRecords"`
	Other   []struct{}             `xml:",any"`
}

func (m instituteMessage) expected(t Template) bool {
	if len(m.Times) != 1 || !oaDate(m.Times[0], false) || len(m.Requests) != 1 || len(m.Other) > 0 || len(m.Errors)+len(m.Details)+len(m.Sets)+len(m.Single)+len(m.Lists) != 1 {
		return false
	}
	v := m.Requests[0]
	if v.URL != instituteBase || len(v.Other) > 0 || len(v.Attr) != len(t.Parameters) {
		return false
	}
	for _, a := range v.Attr {
		if a.Name.Space != "" || a.Value == "" || t.Parameters.Get(a.Name.Local) != a.Value {
			return false
		}
	}
	return true
}

func institutePage(t Template, b []byte) (p Page, err error) {
	var m instituteMessage
	if !instituteShape(b) || xml.Unmarshal(b, &m) != nil || !m.expected(t) {
		return p, library.Invalid
	}
	q := t.Query
	if len(m.Errors) == 1 {
		switch m.Errors[0].Code {
		case "noRecordsMatch":
			if q.Op == "pages" && q.Page == 0 {
				return p, nil
			}
		case "badResumptionToken":
			if q.Op == "pages" && q.Page > 0 {
				return Page{Status: "partial", Warning: "resumption token rejected · restart the selected window"}, nil
			}
		case "idDoesNotExist":
			if q.Op == "resolve" {
				return Page{Status: "partial", Warning: "catalog record unavailable"}, nil
			}
		}
		return p, library.Invalid
	}
	// Management receipts must not become research hits.
	switch {
	case q.Op == "identify" && len(m.Details) == 1 && m.Details[0].matches():
		p.Items = []Record{{ID: instituteHost, Type: "repository"}}
		p.Warning = instituteName + " · daily datestamps · persistent deletion notices"
		return p, nil
	case q.Op == "sets" && len(m.Sets) == 1 && m.Sets[0].matches():
		p.Items = []Record{{ID: instituteSet, Type: "collection"}}
		p.Warning = "Selected collection · Canopy observations"
		return p, nil
	case q.Op == "resolve" && len(m.Single) == 1 && len(m.Single[0].Tokens) == 0 && len(m.Single[0].Records) == 1:
		m.Lists = m.Single
	case q.Op == "pages" && len(m.Lists) == 1:
		if m.Times[0][:10] < q.To {
			return p, library.Conflict
		}
	default:
		return p, library.Conflict
	}
	v := m.Lists[0]
	if len(v.Other) > 0 || len(v.Records) == 0 || len(v.Records) > 50 || len(v.Tokens) > 1 {
		return p, library.Invalid
	}
	seen := map[string]bool{}
	for _, raw := range v.Records {
		r, e := raw.institutional(q, m.Times[0])
		if e != nil || seen[r.ID] {
			return Page{}, library.Invalid
		}
		seen[r.ID] = true
		if r.Status == "deleted" {
			p.Warning = "Removed catalog entry · the paper's status remains unverified"
		}
		p.Items = append(p.Items, r)
	}
	if len(v.Tokens) == 1 {
		token := v.Tokens[0]
		// This registered collection always supplies a zero-based cursor and
		// total with an unfinished or final page, including the empty last token.
		if token.Cursor == nil || token.Size == nil {
			return Page{}, library.Invalid
		}
		pos, ok := countValue(*token.Cursor)
		n, valid := countValue(*token.Size)
		if !ok || !valid || n < pos+len(v.Records) || q.Page == 0 && pos != 0 || q.Page == 1 && pos != 2 {
			return Page{}, library.Invalid
		}
		p.Total = &n
		p.Next = token.Value
		if p.Next != "" {
			if p.Next != instituteCursor || q.Page != 0 || len(v.Records) != 2 || !oaDate(token.Expires, false) || token.Expires <= m.Times[0] {
				return Page{}, library.Invalid
			}
			p.Expires = token.Expires
		} else if token.Expires != "" {
			return Page{}, library.Invalid
		}
		if (n > pos+len(v.Records)) != (p.Next != "") {
			p.Status, p.Warning = "partial", "reported collection count differs from visible entries"
		}
	} else if q.Page != 0 {
		p.Status, p.Warning = "partial", "missing final token"
	}
	return p, nil
}

// Restrict the fixture to its published subset. encoding/xml otherwise
// joins text on either side of an unexpected child, changing a field's
// meaning. Count nodes before allocating any repeated envelope fields.
func instituteShape(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	var parents []xml.Name
	nodes := 0
	for {
		tok, e := d.Token()
		if e == io.EOF {
			return len(parents) == 0
		}
		if e != nil {
			return false
		}
		switch x := tok.(type) {
		case xml.StartElement:
			nodes++
			if nodes > 8192 {
				return false
			}
			name := x.Name
			var parent xml.Name
			if n := len(parents); n > 0 {
				parent = parents[n-1]
			}
			if !instituteChild(parent, name) {
				return false
			}
			parents = append(parents, name)
		case xml.EndElement:
			if len(parents) == 0 {
				return false
			}
			parents = parents[:len(parents)-1]
		}
	}
}

func instituteChild(parent, name xml.Name) bool {
	const dcRoot = "http://www.openarchives.org/OAI/2.0/oai_dc/"
	if parent.Local == "" {
		return name.Space == oaiNS && name.Local == "OAI-PMH"
	}
	if parent.Space == dcRoot && parent.Local == "dc" {
		return name.Space == dublinNS
	}
	if parent.Space != oaiNS {
		return false
	}
	if parent.Local == "metadata" {
		return name.Space == dcRoot && name.Local == "dc"
	}
	if name.Space != oaiNS {
		return false
	}
	fields := instituteGrammar[parent.Local]
	return fields != "" && strings.Contains(" "+fields+" ", " "+name.Local+" ")
}

var instituteGrammar = map[string]string{
	"OAI-PMH":  "responseDate request error Identify ListSets ListRecords GetRecord",
	"Identify": "repositoryName baseURL protocolVersion adminEmail earliestDatestamp deletedRecord granularity",
	"ListSets": "set", "set": "setSpec setName",
	"ListRecords": "record resumptionToken", "GetRecord": "record",
	"record": "header metadata", "header": "identifier datestamp setSpec",
}
