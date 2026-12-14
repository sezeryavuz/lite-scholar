// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAmbiguityAndBinding(t *testing.T) {
	for _, tc := range []struct{ name, format, input string }{
		{"ris-repeated-title", "ris", "TY  - JOUR\nID  - k\nTI  - A\nT1  - B\nER  - \n"},
		{"ris-end-data", "ris", "TY  - JOUR\nID  - k\nTI  - A\nER  - B\n"},
		{"bib-id-field", "bibtex", "@article{k, id={other},title={First}}"},
		{"bib-repeated", "bibtex", "@article{k, title={First}, Title={Second}}"},
		{"bib-collision", "bibtex", "@article{k, title={First}year={2024}}"},
		{"year-and-date", "bibtex", "@article{k, title={First},year={2024},date={2025-01}}"},
		{"literal-nul", "csl", "[{\"id\":\"k\", \"title\":\"A\\u0000B\"}]"},
	} {
		if _, e := Decode(tc.format, []byte(tc.input), nil); e == nil {
			t.Error("ambiguity", tc.name)
		}
	}
	for _, tc := range []struct{ format, input string }{
		{"ris", "TY  - BOOK\nID  - k\nTI  - A\nER  - \n"},
		{"bibtex", "@misc{k,title={Data}}"},
		{"bibtex", "@unpublished{k,title={Unpublished}}"},
	} {
		b, e := Decode(tc.format, []byte(tc.input), nil)
		if e == nil && strings.Contains(string(b[0]), "article-journal") {
			t.Error(tc.format, "silent journal classification")
		}
	}
	rows := []json.RawMessage{json.RawMessage("{\"id\":\"k\",\"type\":\"dataset\",\"title\":\"A\",\"author\":[{\"literal\":\"Field and Forest\"}],\"edition\":\"2\"}")}
	b, m, e := Encode("bibtex", rows)
	if e != nil {
		t.Fatal(e)
	}
	v, e := Decode("bibtex", b, nil)
	if e != nil || !strings.Contains(string(v[0]), "Field and Forest") {
		t.Error("corporate author split")
	}
	originalLosses := m.Losses
	m.Losses = nil
	if _, e := Decode("bibtex", b, &m); e == nil {
		t.Error("omission notice not bound")
	}
	m.Losses = originalLosses
	m.Records[0] = json.RawMessage(strings.Replace(string(m.Records[0]), "\"2\"", "\"3\"", 1))
	if _, e := Decode("bibtex", b, &m); e == nil {
		t.Error("edition changed")
	}

}
