// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"strings"
	"testing"
)

func TestSearchShape(t *testing.T) {
	q := Question{Original: "secret-query", Query: "secret-terms", Language: "secret-lang", Mode: "ranked",
		From: "2022-01-02", To: "2022-12-31", Filters: &Filters{Focus: "research", Source: "secret-source", DateBasis: "publication"},
		Protocol: map[string]string{"secret-key": "secret-value"}, Variants: []Variant{
			{Language: "secret-lang", Query: `secretone "secret two"`, Field: "author"},
			{Language: "tr", Concepts: [][]string{{"secret", "secret terim"}, {"secretson"}}, Field: "subject", Exclude: []string{"secretomit"}},
		}}
	a, e := q.SearchShape()
	if e != nil || len(a.Variants) != 2 || !a.PublicationDays || a.EventDays || !a.Turkish || a.Variants[0].Language != "und" ||
		a.Variants[0].Abstract(true) != `(term1 OR "phrase2")` || a.Variants[1].Abstract(false) != "term1 phrase2 term3" || a.Variants[1].Exclude != 1 {
		t.Fatal("shape", e)
	}
	for _, s := range []string{"secret", "2022", "terim", "two"} {
		if bytes.Contains(JSON(a), []byte(s)) {
			t.Fatal("unsafe shape")
		}
	}
	for _, mode := range []string{"literal", "identifier", "any"} {
		q.Mode = mode
		b, e := q.SearchShape()
		if e != nil || len(b.Variants) > 1 || len(b.Variants) == 1 && b.Variants[0].Field != "" {
			t.Fatal("variant bleed", mode)
		}
	}
	q.Mode = "ranked"
	q.Variants[0].Field = "secret"
	if _, e = q.SearchShape(); e == nil {
		t.Fatal("unapproved field")
	}
	q.Variants = nil
	for _, term := range []string{strings.Repeat("x", 513), "x\ny"} {
		q.Variants = []Variant{{Concepts: [][]string{{term}}}}
		if b, e := q.SearchShape(); e != nil || !b.Variants[0].TooLong {
			t.Fatal("untranslatable input", e)
		}
	}
}
