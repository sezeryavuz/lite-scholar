// SPDX-License-Identifier: Apache-2.0
package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReadingOffsets(t *testing.T) {
	cases := []struct {
		text, needle, raw string
		count             int
	}{
		{"ön ﬁeld sıcaklığı", "field", "ﬁeld", 1},
		{"öﬃce notes", "ffi", "ﬃ", 1},
		{"ﬃ", "f", "", 0},
		{"ﬃ", "fi", "", 0},
		{"ﬃ f", "f", "f", 1},
		{"ﬃﬂ", "if", "", 0},
		{"ﬁeld field", "field", "", 2},
		{"A ﬀ‑ﬂ ﬄ ﬅ ﬆ", "ff‑fl ffl st st", "ﬀ‑ﬂ ﬄ ﬅ ﬆ", 1},
		{"Sıcak-\r\nlık 2", "Sıcaklık", "Sıcak-\r\nlık", 1},
		{"Sıcak-\r\nlık", "Sıcak", "Sıcak", 1},
		{"Sıcak-\r\nlık", "lık", "lık", 1},
		{"Vera\u00adnda", "Veranda", "Vera\u00adnda", 1},
		{"Ölçüm‐\nler bitti", "Ölçümler", "Ölçüm‐\nler", 1},
		{"TEMPER-\nature", "temperature", "", 0},
		{"co-occurrence", "cooccurrence", "", 0},
		{"x-\n2", "x2", "", 0},
		{"x−\ny", "xy", "", 0},
		{"x-\ny", "xy", "x-\ny", 1},
		{"x-\n\ny", "xy", "", 0},
		{"x-\n y", "xy", "", 0},
		{"x-\fy", "xy", "", 0},
		{"x\fy", "x\fy", "", 0},
		{"ana-\nna", "ana", "", 2},
		{"ﬁ-\neld post", "field", "ﬁ-\neld", 1},
		{"−12.5 C", "−12.5", "−12.5", 1},
		{"", "x", "", 0},
	}
	for _, tc := range cases {
		a, z, n := LocateReading([]byte(tc.text), tc.needle)
		if n != tc.count || tc.text[a:z] != tc.raw {
			t.Errorf("reading %q %q returned %q, %d", tc.text, tc.needle, tc.text[a:z], n)
		}
		if n == 1 {
			result := tc.raw
			if m := ReadingMap([]byte(tc.raw)); m != nil {
				result = m.Text
			}
			if result != tc.needle {
				t.Errorf("offset round trip %q", tc.raw)
			}
		}
	}
	m := ReadingMap([]byte("ö ﬁeld ölçü-\nmü"))
	if m == nil || m.Text != "ö field ölçümü" || len(m.Changes) != 2 ||
		m.Changes[0] != (ReadingChange{[2]int{3, 6}, [2]int{3, 5}, "ligature"}) ||
		m.Changes[1] != (ReadingChange{[2]int{17, 19}, [2]int{16, 16}, "line hyphen"}) {
		t.Errorf("reading intervals %+v", m)
	}
}

func TestDiscretionaryHyphen(t *testing.T) {
	helper, _ := filepath.Abs("../../bin/lite-pdf")
	if _, e := os.Stat(helper); e != nil {
		if os.Getenv("REQUIRE_PDF") == "1" {
			t.Fatal(e)
		}
		t.Skip("build the isolated PDF reader first")
	}
	for _, word := range []string{"temper-", "temper\\255"} {
		b := visualPage("BT /F 20 Tf 30 130 Td (" + word + ") Tj 0 -24 Td (ature controls) Tj ET")
		raw, e := Read(t.Context(), helper, b, 0)
		if e != nil {
			t.Fatal(e)
		}
		view, e := Read(t.Context(), helper, b, 1)
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(view.Text, raw.Text) || string(raw.Text) != "temper\u00adature controls" {
			t.Fatal("new extraction", word)
		}
		a, z, n := LocateReading(raw.Text, "temperature")
		if n != 1 || a != 0 || z != 13 {
			t.Fatal("position", a, z, n)
		}
		_, span, valid := view.Pages[0].Region(a, z)
		if !valid || span != [2]int{0, 12} {
			t.Fatal("glyph map", span)
		}
		marks, ok := view.Pages[0].Highlights(span)
		if !ok || len(marks) != 2 || marks[0][3] >= marks[1][1] || !visibleInk(view.Pages[0], marks[0]) || !visibleInk(view.Pages[0], marks[1]) {
			t.Fatal("line-end highlights", marks)
		}
	}
}

func TestReadingLimits(t *testing.T) {
	text := bytes.Repeat([]byte("a"), 8*MiB)
	needle := strings.Repeat("a", 2047) + "b"
	text[len(text)-1] = 'b'
	if a, z, n := LocateReading(text, needle); n != 1 || z != len(text) || z-a != 2048 {
		t.Fatal("large search")
	}
	if _, _, n := LocateReading(text, "a"+needle); n != 0 {
		t.Fatal("oversized needle")
	}
	if ReadingMap(text) != nil {
		t.Fatal("oversized mapping")
	}
}

func FuzzLayoutLookup(f *testing.F) {
	f.Add("ﬃeld", "ff")
	f.Add("ﬃeld", "ffi")
	f.Add("sıcak-\nlık", "sıcaklık")
	f.Add("ﬁ-\neld", "field")
	f.Fuzz(func(t *testing.T, text, needle string) {
		if len(text) > 2048 || !utf8.ValidString(text) || !utf8.ValidString(needle) {
			return
		}
		a, z, n := LocateReading([]byte(text), needle)
		if n == 1 {
			result := text[a:z]
			if m := ReadingMap([]byte(result)); m != nil {
				result = m.Text
			}
			if result != needle || len(needle) == 0 {
				t.Error("lookup failed round trip")
			}
		}
	})
}
