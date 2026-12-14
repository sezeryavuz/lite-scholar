// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode"
)

func TestJSONNames(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if next := unicode.SimpleFold(r); next != r && jsonField(string(r)) != jsonField(string(next)) {
			t.Fatalf("folded field mismatch %U %U", r, next)
		}
	}
	for _, input := range []string{
		`{"scope":"title","\u017fcope":"full"}`,
		`{"nested":[{"Σ":"one","ς":"two"}]}`,
		`[{"K":1,"\u212a":2}]`,
		`{"title":"one","TITLE":"two"}`,
		`{"id":"one","\u0130d":"two"}`,
	} {
		var out any
		if Decode([]byte(input), &out) == nil {
			t.Fatal("ambiguous key")
		}
	}
	var names map[string]string
	if Decode([]byte(`{"Başlık":"İzmir","Şehir":"Iğdır","x":"\ud834\udd1e"}`), &names) != nil || names["Başlık"] != "İzmir" || names["Şehir"] != "Iğdır" || names["x"] != "𝄞" {
		t.Fatal("source spelling changed")
	}
}

func TestCSLShape(t *testing.T) {
	literal := strings.Repeat(`[{,"}:`, 20000)
	v, _ := json.Marshal(literal)
	if !JSONWithin(v, 0) || JSONWithin([]byte(`{"a":[]}`), 2) || !JSONWithin([]byte(`{"a":[]}`), 3) {
		t.Fatal("counted string data as structure")
	}
	s := setup(t)
	batch := func(n int) []byte {
		return []byte(`[{"title":"First"},{"title":"Next","custom":{"empty":[` + strings.Repeat("0,", n) + `0]}}]`)
	}
	for _, b := range [][]byte{
		batch(65536), batch(2000000),
		[]byte(`[{"title":"Trial","custom":{"source":1,"\u017fource":2}}]`),
		[]byte(`[{"title":"Trial\ud800"}]`),
	} {
		if _, e := s.CSL(b, ExampleRights()); e != Invalid {
			t.Fatal("accepted unbounded or ambiguous record", e)
		}
	}
	if n, e := s.Search(Question{Query: "First", Mode: "ranked"}, 10); e != nil || len(n) > 0 {
		t.Fatal("non-atomic CSL import", e)
	}
	record := append([]byte(`[{"id":"reference","title":"Field","custom":{"text":`), v...)
	record = append(record, []byte("}}]")...)
	rows, e := s.CSL(record, ExampleRights())
	if e != nil || len(rows) != 1 || !bytes.Contains(rows[0].CSL, v) {
		t.Fatal("lost literal punctuation", e)
	}
}
