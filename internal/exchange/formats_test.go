// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Build the expected projection separately from the reader and emitter.
// Cases alternate individual and corporate authors, missing identifiers,
// dates of three precisions and typed fields that require a companion.
func TestExchangeMatrix(t *testing.T) {
	var originals, expected, portable []json.RawMessage
	for i := range 30 {
		authors := []Person{{Family: "Örnek", Given: "D."}, {Literal: "Field and Forest {Ege}, A & B"}}
		if i%2 == 0 {
			slices.Reverse(authors)
		}
		entry := Citation{
			ID: fmt.Sprintf("canopy:%02d", i), Type: []string{"article-journal", "dataset", "preprint"}[i%3],
			Title: fmt.Sprintf("Gölge %d °C {ısı} #A_B & $5 %%", i), Author: authors,
			Issued: Issued{Parts: [][]int{[]int{2024, 2, 29}[:1+i%3]}}, Version: fmt.Sprint(i + 1),
			Language: []string{"en", "tr"}[i%2], Container: "Çalışma", Volume: "8", Issue: "3", Page: "45-51", Publisher: "Sample",
		}
		if i%2 == 1 {
			entry.DOI = fmt.Sprintf("10.0000/Fixture-%d", i)
		}
		if i%4 != 0 {
			entry.URL = fmt.Sprintf("https://example.org/source/%d", i)
		}
		clean := library.JSON(entry)
		expected = append(expected, clean)
		var raw map[string]any
		if json.Unmarshal(clean, &raw) != nil {
			t.Fatal("fixture")
		}
		raw["edition"] = fmt.Sprintf("ed-%d", i)
		raw["note"] = "internal"
		portable = append(portable, library.JSON(raw))
		raw["aliases"] = []string{"trial", fmt.Sprint(i)}
		raw["links"] = []string{"related"}
		originals = append(originals, library.JSON(raw))
	}
	for _, format := range []string{"csl", "ris", "bibtex"} {
		t.Run(format, func(t *testing.T) {
			data, side, e := Encode(format, originals)
			if e != nil {
				t.Fatal(e)
			}
			want := expected
			expectedLosses := 120
			if format == "csl" {
				want = portable
				expectedLosses = 80
			}
			if len(side.Losses) != expectedLosses {
				t.Fatal("loss count", len(side.Losses))
			}
			projected, e := Decode(format, data, nil)
			if e != nil || len(projected) != 30 {
				t.Fatal("projection", e)
			}
			for i, row := range projected {
				if library.Digest(want[i]) != library.Digest(row) {
					t.Fatalf("record %d changed", i)
				}
			}
			bytes := library.Canonical(side)
			s, e := ReadSidecar(bytes, library.Hash(bytes))
			if e != nil {
				t.Fatal(e)
			}
			restored, e := Decode(format, data, s)
			if e != nil || library.Digest(restored) != library.Digest(originals) {
				t.Fatal("restoration", e)
			}
			if format == "bibtex" && !strings.Contains(string(data), `{Field and Forest \{Ege\}, A \& B}`) {
				t.Fatal("name lost grouping")
			}
			if format != "csl" && strings.Contains(string(data), "internal") {
				t.Fatal("unexpected note")
			}
		})
	}
}

func TestImportSyntax(t *testing.T) {
	ris := "TY  - DATA\r\nAU  - Yılmaz,İ.\r\nTI  - Çiçek\r\n     sıcaklığı\r\nPY  - 2024\r\nDA  - 2024/02/29/\r\nKW  - K1\r\nKW  - K2\r\nER  -\r\n"
	records, e := Decode("ris", []byte(ris), nil)
	if e != nil {
		t.Fatal(e)
	}
	c, e := citation(records[0])
	if e != nil || !strings.HasPrefix(c.ID, "ls-") || c.Type != "dataset" || c.Title != "Çiçek sıcaklığı" || date(c) != "2024-02-29" || c.Author[0].Given != "İ." || len(c.Extra) != 3 {
		t.Fatal("RIS fields", e)
	}
	if _, err := Decode("ris", []byte(ris+ris), nil); err == nil {
		t.Error("duplicate generated ID")
	}
	input := `@article{İklim1,
        title = "One \{test\}", year=2025,
        author = {{Plot AND Weather} AND Aydın, Y.},
        keyword = {lab},
        note = {metadata}
    }`
	records, e = Decode("bibtex", []byte(input), nil)
	if e != nil {
		t.Fatal(e)
	}
	c, e = citation(records[0])
	if e != nil || c.ID != "İklim1" || c.Title != "One {test}" || date(c) != "2025" || len(c.Author) != 2 || c.Author[0].Literal != "Plot AND Weather" || len(c.Extra) != 2 {
		t.Fatal("BibTeX fields", e)
	}
	body := []byte(`[{"id":7,"title":"\ud83d\udcd6","version":2,"private-flag":"no"}]`)
	records, e = Decode("csl", body, nil)
	if e != nil {
		t.Fatal(e)
	}
	data, info, e := Encode("ris", records)
	if e != nil || !bytes.Contains(data, []byte("ID  - 7")) || !bytes.Contains(data, []byte("ET  - 2")) ||
		!bytes.Contains(data, []byte("📖")) || strings.Contains(strings.Join(info.Losses, " "), "private-flag") {
		t.Fatal("conversion", e)
	}
}

func TestRejectMalformedRecords(t *testing.T) {
	for format, cases := range map[string][]string{
		"csl": {
			`[{"id":"t","title":"a","Title":"b"}]`, `[{"title":"\ud800"}]`, `[{"title":"\ud801\u0041"}]`,
			`[{"title":"\udc00"}]`, `[{"title":"x","URL":"file://example.org/test"}]`, `[{"title":"x","DOI":"notanidentifier"}]`,
			`[{"title":"x","issued":{"date-parts":[[2023,2,29]]}}]`, `[{"title":"x","author":[{"literal":"A","family":"B"}]}]`,
			`[{"title":"x","author":[{"given":"A"}]}]`, `[{"title":"x","id":"α"},{"title":"y","id":"α"}]`,
			`[{"title":"x"}]{}`, `[{"title":"\u202eA"}]`, `[{"id":"A","title":"  "}]`, `[{"title":"x","id":"evil,"}]`,
		},
		"bibtex": {
			`@preamble{"text"}`, `@string{a="b"}`, `@article{k,title=ref}`, `@misc{k,title={x} # "more"}`,
			`@article{k,title={\write{4}}}`, `@article{k,title={^^41}}`, `@article{k,title={X},year=2023,day={open}`,
			`@misc{k,title={X},author={A and  }}`, `@article{k,title={X},entrysubtype={preprint}}`,
			`@article{k,title={X},journal={A},booktitle={B}}`, `@article{k,title={X},year=2023,date={2021-03}}`,
			"@misc{k,title=" + strings.Repeat("{", 17) + "A" + strings.Repeat("}", 18),
		},
		"ris": {
			"TY  - JOUR\nTI  - One\nDA  - 2023/02/29\nER  -\n", "TY  - JOUR\nTI  - A\n",
			"   continuation\nTY  - JOUR\nTI  - A\nER  -\n", "TY  - JOUR\nTY  - BOOK\nTI  - A\nER  -\n",
			"TY  - JOUR\nTI  - One\nUR  - https://example.org/story?private=1\nER  -\n",
			"TY  - JOUR\nTI  - One\nC1  - LiteScholar/preprint\nER  -\n",
			"TY  - DATA\nTI  - One\nID  - a\nID  - b\nER  -\n",
		},
	} {
		for i, s := range cases {
			if _, e := Decode(format, []byte(s), nil); e == nil {
				t.Errorf("%s case %d accepted", format, i)
			}
		}
	}
}

func TestSidecarRejection(t *testing.T) {
	original := []json.RawMessage{json.RawMessage(`{"id":"T1","title":"Cooling","type":"dataset","aliases":["q"]}`)}
	b, side, e := Encode("bibtex", original)
	if e != nil {
		t.Fatal(e)
	}
	encoded := library.Canonical(side)
	for _, bad := range [][]byte{
		append(slices.Clone(encoded), '\n'),
		append([]byte(`{"format":"bibtex",`), encoded[1:]...),
		append([]byte(`{"more":1,`), encoded[1:]...),
		[]byte("null"),
	} {
		if _, err := ReadSidecar(bad, ""); err == nil {
			t.Error("invalid companion accepted")
		}
	}
	if _, err := ReadSidecar(encoded, library.Hash(b)); err == nil {
		t.Error("digest mismatch")
	}
	for i, mutate := range []func(*Sidecar){
		func(s *Sidecar) {
			s.Records[0] = json.RawMessage(`{"id":"T1","title":"Cooling","type":"dataset","aliases":["r"]}`)
		},
		func(s *Sidecar) { s.Checksum = "" }, func(s *Sidecar) { s.Version = "unknown" },
		func(s *Sidecar) { s.Losses = nil }, func(s *Sidecar) { s.Format = "csl" },
		func(s *Sidecar) { s.Losses[0] = "changed" },
		func(s *Sidecar) { s.File = library.Hash(nil) },
	} {
		s, err := ReadSidecar(encoded, "")
		if err != nil {
			t.Fatal(err)
		}
		mutate(s)
		if _, err := Decode("bibtex", b, s); err == nil {
			t.Errorf("alteration %d", i)
		}
	}
	for _, kind := range []string{"csl", "bibtex", "ris"} {
		file, old, e := legacyEncode(kind, original)
		if e != nil {
			t.Fatal(e)
		}
		raw := library.Canonical(old)
		if library.Hash(raw) != oldMetadata[kind] {
			t.Fatal("legacy digest drift", kind)
		}
		if _, e := ReadSidecar(raw, ""); e == nil {
			t.Error("unbound old companion")
		}
		s, e := ReadSidecar(raw, library.Hash(raw))
		if e != nil {
			t.Fatal(e)
		}
		if v, e := Decode(kind, file, s); e != nil || library.Digest(v) != library.Digest(original) {
			t.Fatal("old pair", e)
		}
	}
}

func FuzzExchange(f *testing.F) {
	for i, v := range []string{`[{"id":"t","title":"A"}]`, `@misc{x,title={A}}`, "TY  - DATA\nTI  - One\nER  -\n"} {
		f.Add(i, v)
	}
	f.Fuzz(func(t *testing.T, kind int, s string) {
		if len(s) > 65536 {
			return
		}
		format := []string{"csl", "bibtex", "ris"}[uint(kind)%3]
		v, e := Decode(format, []byte(s), nil)
		if e != nil {
			return
		}
		for _, target := range []string{"csl", "ris", "bibtex"} {
			b, meta, e := Encode(target, v)
			if e != nil {
				continue
			}
			saved, e := ReadSidecar(library.Canonical(meta), "")
			if e != nil {
				t.Fatal(e)
			}
			got, e := Decode(target, b, saved)
			if e != nil || library.Digest(got) != library.Digest(v) {
				t.Fatal("round trip", e)
			}
		}
	})
}

// These are observations from a previous binary for this synthetic item.
var oldMetadata = map[string]string{
	"csl":    "6b83edac98ff945a163357e4bee7e622e92e608df88d86ab0354ea02a56bc64b",
	"bibtex": "0ad1b6d8b60229436bda2d928486508cb2ade9db52e6766363706b4b0da29753",
	"ris":    "899d77b7b01cbf49b23109793e340469f8a48014a1dae2f37e8371f83ecbaec1",
}

func TestPortableCSL(t *testing.T) {
	b := []byte(`[{"id":8,"citation-key":"Isı2026","title":"Öğle","type":"preprint","author":[{"family":"Örnek","suffix":"Jr.","unknown":"hidden"}],"aliases":["a","b"],"custom":{"q":"info"},"issued":{"date-parts":[["2024","02","29"]]},"version":2}]`)
	v, e := Decode("csl", b, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, format := range []string{"ris", "bibtex", "csl"} {
		data, meta, e := Encode(format, v)
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(data, []byte("hidden")) || bytes.Contains(data, []byte("aliases")) || !bytes.Contains(data, []byte("Isı2026")) {
			t.Fatal("foreign fields", format)
		}
		if format == "csl" {
			var out []map[string]any
			if e = json.Unmarshal(data, &out); e != nil {
				t.Fatal(e)
			}
			c := out[0]
			if c["id"] != float64(8) || c["citation-key"] != "Isı2026" || c["type"] != "manuscript" || c["version"] != "2" ||
				c["custom"].(map[string]any)[typeMarker] != "preprint" || c["custom"].(map[string]any)["q"] != "info" {
				t.Fatal("portable fields")
			}
		}
		check, e := Decode(format, data, nil)
		if e != nil {
			t.Fatal(e)
		}
		c, e := citation(check[0])
		if e != nil || c.citationKey() != "Isı2026" || c.Type != "preprint" || date(c) != "2024-02-29" {
			t.Fatal("parsed identity", e)
		}
		exact, e := Decode(format, data, &meta)
		if e != nil || library.Digest(exact) != library.Digest(v) {
			t.Fatal("sidecar fields")
		}
	}
	for _, bad := range []string{
		`[{"id":"1","citation-key":"two","title":"A"},{"id":"two","title":"B"}]`,
		`[{"id":"1","citation-key":"a","title":"A"},{"id":"1","citation-key":"b","title":"B"}]`,
		`[{"title":"A","type":"dataset","custom":{"lite-scholar-item-type":"preprint"}}]`,
		`[{"title":"A","issued":{"date-parts":[["2025","2","29"]]}}]`,
	} {
		if _, e := Decode("csl", []byte(bad), nil); e == nil {
			t.Error("ambiguous identity or date")
		}
	}
}
