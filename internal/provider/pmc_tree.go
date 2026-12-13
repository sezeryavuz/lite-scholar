// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"bytes"
	"encoding/xml"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"slices"
	"strings"
	"unicode"
)

// This is a deliberately small JATS reading profile, not a generic XML
// renderer. Never silently omit unsupported marked-up body text.
type pmcPart struct {
	tag     string
	attr    map[string]string
	content strings.Builder
	parts   []*pmcPart
}

func (n *pmcPart) one(tag string) *pmcPart {
	if n != nil {
		for _, kid := range n.parts {
			if kid.tag == tag {
				return kid
			}
		}
	}
	return nil
}

func (n *pmcPart) text() string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.content.String())
}
func (n *pmcPart) value(tag string) string { return n.one(tag).text() }

type pmcRule struct {
	attrs, children, many []string
	text, emphasis        bool
}

var pmcRules = map[string]pmcRule{
	"OAI-PMH":      {children: []string{"responseDate", "request", "GetRecord"}},
	"responseDate": {text: true},
	"request":      {attrs: []string{"identifier", "verb", "metadataPrefix"}, text: true},
	"GetRecord":    {children: []string{"record"}},
	"record":       {children: []string{"header", "metadata"}},
	"header":       {children: []string{"identifier", "datestamp"}, many: []string{"setSpec"}},
	"identifier":   {text: true}, "datestamp": {text: true}, "setSpec": {text: true},
	"metadata":        {children: []string{"article"}},
	"article":         {attrs: []string{"article-type", "xml:lang"}, children: []string{"front", "body"}},
	"front":           {children: []string{"article-meta"}},
	"article-meta":    {children: []string{"article-version", "title-group", "contrib-group", "pub-date", "permissions"}, many: []string{"article-id"}},
	"article-id":      {attrs: []string{"pub-id-type"}, text: true},
	"article-version": {text: true},
	"title-group":     {children: []string{"article-title"}},
	"article-title":   {text: true, emphasis: true},
	"contrib-group":   {many: []string{"contrib"}},
	"contrib":         {attrs: []string{"contrib-type"}, children: []string{"name"}},
	"name":            {children: []string{"surname", "given-names"}},
	"surname":         {text: true}, "given-names": {text: true},
	"pub-date":    {attrs: []string{"date-type", "iso-8601-date"}},
	"permissions": {children: []string{"license"}},
	"license":     {attrs: []string{"xlink:href"}},
	"body":        {many: []string{"sec"}},
	"sec":         {attrs: []string{"id"}, children: []string{"title"}, many: []string{"p", "sec"}},
	"title":       {text: true, emphasis: true}, "p": {text: true, emphasis: true},
}

func pmcElement(v xml.StartElement, parent *pmcPart) (*pmcPart, error) {
	tag := v.Name.Local
	rule, ok := pmcRules[tag]
	if !ok {
		return nil, library.Denied
	}
	if parent == nil {
		if tag != "OAI-PMH" {
			return nil, library.Invalid
		}
	} else {
		permitted := pmcRules[parent.tag]
		if !slices.Contains(permitted.many, tag) && (!slices.Contains(permitted.children, tag) || parent.one(tag) != nil) {
			return nil, library.Conflict
		}
	}
	n := &pmcPart{tag: tag, attr: map[string]string{}}
	for _, a := range v.Attr {
		name := a.Name.Local
		switch a.Name.Space {
		case "xmlns":
			continue
		case "":
			if name == "xmlns" {
				continue
			}
		case textNS:
			name = "xml:" + name
		case "http://www.w3.org/1999/xlink":
			name = "xlink:" + name
		case "http://www.w3.org/2001/XMLSchema-instance":
			if tag == "OAI-PMH" && name == "schemaLocation" {
				continue
			}
			return nil, library.Invalid
		default:
			return nil, library.Denied
		}
		if !slices.Contains(rule.attrs, name) || !feedPlain(a.Value, 512) {
			return nil, library.Denied
		}
		n.attr[name] = a.Value
	}
	return n, nil
}

// xmlSafe has already bounded depth and rejected directives, duplicate
// attributes and multiple roots. Only ordinary emphasis can be flattened.
// Keep character data in token order, including every italic negation.
func pmcTree(b []byte) (*pmcPart, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	var root *pmcPart
	var stack []*pmcPart
	total, nodes, inline := 0, 0, 0
	first := true
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, library.Invalid
		}
		var n *pmcPart
		if len(stack) > 0 {
			n = stack[len(stack)-1]
		}
		switch v := tok.(type) {
		case xml.StartElement:
			nodes++
			if nodes > 65536 || len(stack) >= 16 {
				return nil, library.Capacity
			}
			if n != nil && pmcRules[n.tag].emphasis {
				if v.Name.Space != "" || len(v.Attr) > 0 || !slices.Contains([]string{"italic", "bold", "underline", "monospace"}, v.Name.Local) {
					return nil, library.Denied
				}
				inline++
				break
			}
			ns := oaiNS
			if len(stack) >= 4 && stack[3].tag == "metadata" {
				ns = ""
			}
			if v.Name.Space != ns {
				return nil, library.Invalid
			}
			next, e := pmcElement(v, n)
			if e != nil {
				return nil, e
			}
			if n == nil {
				root = next
			} else {
				n.parts = append(n.parts, next)
			}
			stack = append(stack, next)
		case xml.EndElement:
			if inline > 0 {
				inline--
				break
			}
			if n == nil {
				return nil, library.Invalid
			}
			if pmcRules[n.tag].text && n.text() == "" {
				return nil, library.Invalid
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if n == nil || !pmcRules[n.tag].text {
				if len(bytes.TrimSpace(v)) > 0 {
					return nil, library.Invalid
				}
				break
			}
			total += len(v)
			if total > 8*library.MiB || n.content.Len()+len(v) > 512*1024 {
				return nil, library.Capacity
			}
			if bytes.IndexFunc(v, func(r rune) bool {
				return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
			}) >= 0 {
				return nil, library.Invalid
			}
			n.content.Write(v)
		case xml.ProcInst:
			if !first || v.Target != "xml" {
				return nil, library.Invalid
			}
		case xml.Comment:
			// XML comments have no rendered text.
		default:
			return nil, library.Denied
		}
		first = false
	}
	if root == nil || len(stack) > 0 || inline != 0 {
		return nil, library.Invalid
	}
	return root, nil
}
