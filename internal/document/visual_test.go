// SPDX-License-Identifier: Apache-2.0
package document

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A single authored page with a visible control and a second text object.
// Both are extractable. Only visible and mapped words may form a citation.
func visualPage(content string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 360 180] /Resources << /Font << /F 4 0 R >> /ExtGState << /Transparent 6 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /ExtGState /ca 0 /CA 0 >>",
	}
	var offsets []int
	for i, body := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func TestTextVisibility(t *testing.T) {
	helper, _ := filepath.Abs("../../bin/lite-pdf")
	if _, e := os.Stat(helper); e != nil {
		if os.Getenv("REQUIRE_PDF") == "1" {
			t.Fatal(e)
		}
		t.Skip("build the isolated PDF reader first")
	}
	const control = "BT /F 20 Tf 30 130 Td (Control sentence.) Tj ET\n"
	const phrase = "Cooling evidence"
	for _, tc := range []struct {
		name, pre, mode, post string
		visible, warning      bool
	}{
		{"normal", "", "0", "", true, false},
		{"stroke", "", "1", "", true, false},
		{"invisible", "", "3", "", false, true},
		{"clip only", "", "7", "", false, true},
		{"overlapping", "0 0 0 rg 0 0 340 95 re f", "3", "", false, true},
		{"transparent", "/Transparent gs", "0", "", false, true},
		{"white on white", "1 1 1 rg", "0", "", false, false},
		{"covered", "", "0", "1 1 1 rg 0 0 340 95 re f", false, false},
		{"partially erased", "", "0", "1 1 1 rg 0 0 105 95 re f", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := visualPage(control + tc.pre + "\nBT /F 20 Tf " + tc.mode + " Tr 30 60 Td (" + phrase + ") Tj ET\n" + tc.post)
			raw, e := Read(t.Context(), helper, doc, 0)
			if e != nil {
				t.Fatal(e)
			}
			d, e := Read(t.Context(), helper, doc, 1)
			if e != nil {
				t.Fatal(e)
			}
			p := d.Pages[0]
			start := strings.Index(p.Text, phrase)
			if start < 0 || !bytes.Equal(raw.Text, d.Text) {
				t.Fatal("text layer lost")
			}
			if _, _, ok := p.Region(0, len("Control sentence.")); !ok {
				t.Error("visible control lost")
			}
			if _, _, ok := p.Region(start, start+len(phrase)); ok != tc.visible {
				t.Error("incorrect region eligibility")
			}
			if tc.warning && !strings.HasPrefix(raw.Quality, "suspect") {
				t.Error("extraction warning missing")
			}
			if tc.visible && raw.Quality != "mapped" {
				t.Error("unexpected warning")
			}
		})
	}
}

func TestCompleteRegions(t *testing.T) {
	p := Page{Width: 4, Height: 4, Text: "A B", Pixels: make([]byte, 64)}
	p.Pixels[0] = 255
	normal := [4]float64{0, 0, .5, .5}
	p.Glyphs = []Glyph{{Start: 0, End: 1, Box: normal}, {Start: 1, End: 2}, {Start: 2, End: 3, Box: normal}}
	if _, _, ok := p.Region(0, 3); !ok {
		t.Fatal("generated space")
	}
	for _, test := range []struct {
		name string
		g    []Glyph
	}{
		{"missing end", p.Glyphs[:2]},
		{"missing start", p.Glyphs[1:]},
		{"gap", []Glyph{p.Glyphs[0], p.Glyphs[2]}},
		{"no box", []Glyph{p.Glyphs[0], p.Glyphs[1], {Start: 2, End: 3}}},
		{"empty box", []Glyph{p.Glyphs[0], p.Glyphs[1], {Start: 2, End: 3, Box: [4]float64{.4, .4, .4, .4}}}},
	} {
		v := p
		v.Glyphs = test.g
		if _, _, ok := v.Region(0, 3); ok {
			t.Error(test.name)
		}
	}
}

func TestVisibilityProtocol(t *testing.T) {
	packet := func(turns, value uint32, magic string) []byte {
		b := []byte(magic)
		for _, n := range []uint32{1, 1, 4, 4, 0, turns, 1, value, 0, 0, 2, 2} {
			b = binary.LittleEndian.AppendUint32(b, n)
		}
		pixels := make([]byte, 64)
		pixels[0] = 255
		return append(b, pixels...)
	}
	for _, bad := range [][]byte{packet(0, 'a', "LSP1"), packet(0, 'a', "LSP2"), packet(4, 'a', "LSP3"), packet(0, 0x04000061, "LSP3"), packet(0, 0x80000061, "LSP3")} {
		if _, e := decode(bad, 1); e == nil {
			t.Error("unknown or incompatible protocol")
		}
	}
	for _, v := range []uint32{'a', 0x01000061, 0x02000061, 0x03000061, 0xd800, 0xfffd} {
		d, e := decode(packet(1, v, "LSP3"), 1)
		if e != nil || d.Pages[0].Rotation != 1 {
			t.Fatal(v, e)
		}
		if _, _, ok := d.Pages[0].Region(0, len(d.Text)); ok != (v == 'a') {
			t.Error("invalid eligibility", v)
		}
	}
	p := Page{Width: 2048, Height: 2048, Pixels: make([]byte, 2048*2048*4)}
	p.Pixels[0] = 255
	remaining := 16 * MiB
	for n := 0; n < 5; n++ {
		if p.contrast([4]float64{1, 1, 0, 0}, &remaining) != (n < 4) {
			t.Error("unbounded raster work")
		}
	}
}
