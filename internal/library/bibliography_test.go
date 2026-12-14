// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"testing"
)

func TestCitationIDPrecision(t *testing.T) {
	s := setup(t)
	record := []byte(`[{"title":"Thermometer","id":9007199254740993,"citation-key":"T42","type":"article-journal","doi":"10.0000/field","url":"https://example.org/papers/d"}]`)
	items, e := s.CSL(record, ExampleRights())
	if e != nil || len(items) != 1 || items[0].Native != "9007199254740993" {
		t.Fatal("source id", e)
	}
	q, e := s.Save(Question{Original: "Marker", Query: "thermometer", Language: "en"})
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Local(q.ID, "")
	if e != nil || len(r.Hits) != 1 {
		t.Fatal(e)
	}
	b, e := s.Bundle(Export{Run: r.ID, Audience: "local", Revision: s.Revision()})
	if e != nil {
		t.Fatal(e)
	}
	wire := Canonical(b)
	if !bytes.Contains(Canonical(b.Payloads["csl-json"]), []byte(`"id":9007199254740993`)) {
		t.Error("numeric id rounded")
	}
	if _, e = VerifyBytes(wire, Hash(wire)); e != nil {
		t.Error("failed replay", e)
	}
}
