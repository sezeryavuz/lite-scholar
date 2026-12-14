package exchange

import (
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	var records []json.RawMessage
	for i := 0; i < 30; i++ {
		doi := ""
		if i%2 == 0 {
			doi = fmt.Sprintf("10.0000/mock-%d", i)
		}
		records = append(records, library.JSON(Citation{ID: fmt.Sprintf("k%d", i), Type: []string{"article-journal", "dataset", "preprint"}[i%3], Title: "Öğle ısısı {test} & A_B", Author: []Person{{Family: "Örnek", Given: "İ."}, {Literal: "Field Group"}}, Issued: Issued{Parts: [][]int{{2026, 12, 10}}}, DOI: doi, URL: "https://example.org/fixture", Version: "2"}))
	}
	for _, format := range []string{"csl", "ris", "bibtex"} {
		t.Run(format, func(t *testing.T) {
			b, side, e := Encode(format, records)
			if e != nil {
				t.Fatal(e)
			}
			for _, s := range []*Sidecar{nil, &side} {
				out, e := Decode(format, b, s)
				if e != nil || library.Digest(out) != library.Digest(records) {
					t.Fatal("round trip", format, e)
				}
			}
			if _, e := Decode(format, append(b, ' '), &side); e == nil {
				t.Fatal("tampered file")
			}
			if _, _, e := Encode(format, append(records, records[0])); e == nil {
				t.Fatal("duplicate")
			}
		})
	}
	if _, e := Decode("ris", []byte("TY  - JOUR\nID  - a\nTI  - One\n      Two\nER  - \n"), nil); e != nil {
		t.Fatal(e)
	}
	if _, e := Decode("bibtex", []byte("@Article{k,title={\\input{a}}}"), nil); e == nil {
		t.Fatal("macro")
	}
}
