package library

import (
	"bytes"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/document"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestPageLinkedCells(t *testing.T) {
	if os.Getenv("LITE_CELLS") != "1" {
		t.Skip("run scripts/cells.sh to place the test application beside the contained reader")
	}
	s := setup(t)
	file := filepath.Join(t.TempDir(), "page.pdf")
	mapped := 0
	for i := 30; i < 50; i++ {
		if e := exec.Command("python3", "../../scripts/pdf_fixture.py", file, strconv.Itoa(i)).Run(); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		d, e := document.Read(t.Context(), document.Binary(), b, 0)
		if e != nil {
			t.Fatal(e)
		}
		m, e := s.Import([]Input{{Meta: Edition{Title: "Curated cell", Version: "2", Native: strconv.Itoa(i), Source: "fixture", Media: "application/pdf", Tool: "PDFium 8206", Rights: ExampleRights()}, Text: d.Text, Original: b}})
		if e != nil {
			t.Fatal(e)
		}
		value := "−" + strconv.Itoa(i-29)
		a := bytes.Index(d.Text, []byte(value))
		actual, e := s.Passage(m[0].ID, "Results", a, a+len(value))
		if e != nil {
			t.Fatal(e)
		}
		l := actual.Locator
		if l.Page != 2+(i+2)%9 || l.Printed != strconv.Itoa(l.Page-1) || l.Box[0] < .55 || l.Box[1] < .41 || l.Box[2] > .68 || l.Box[3] > .47 {
			t.Fatal("region", l)
		}
		l.Table = "Table 1"
		l.Caption = "Table 1. Noon measurements, shade minus control"
		l.Row = fmt.Sprintf("Plot %c", 'A'+i-30)
		l.Column = "Noon difference (C)"
		l.Unit = "C"
		l.Note = "Negative values indicate cooling."
		ev := Event{Kind: "evidence", Edition: m[0].ID, Hash: m[0].Hash, Original: m[0].Original, QuoteHash: Hash([]byte(value)), Quote: value, Locator: &l, Reviewer: "fixture", Confirm: true}
		record, e := s.Record(ev)
		if e != nil {
			t.Fatal(i, e, l)
		}
		check, e := s.Event(record.ID)
		if e != nil || Digest(l) != Digest(check.Locator) || check.Quote != value || check.Original != Hash(b) {
			t.Fatal("record", e)
		}
		mapped++
		if i == 30 {
			l.Column = "Site (C)"
			if s.CheckQuote(ev) == nil {
				t.Fatal("swapped column")
			}
			l.Column = "Noon difference (C)"
			l.Page++
			if s.CheckQuote(ev) == nil {
				t.Fatal("changed physical page")
			}
			l.Page--
			unsigned, e := s.Passage(m[0].ID, "Results", a+len("−"), a+len(value))
			if e != nil {
				t.Fatal(e)
			}
			l.Bytes = unsigned.Locator.Bytes
			l.Box = unsigned.Locator.Box
			l.Glyphs = unsigned.Locator.Glyphs
			ev.Quote = unsigned.Quote
			ev.QuoteHash = unsigned.QuoteHash
			if s.CheckQuote(ev) == nil {
				t.Fatal("lost minus")
			}
		}
	}
	t.Logf("%d/20 cell values, page labels, full metadata and boxes", mapped)
}
