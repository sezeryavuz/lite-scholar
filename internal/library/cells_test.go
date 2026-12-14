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
		l.Footnote = "Negative values indicate cooling."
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
			end := a + len(value) + len("\r\nNegative values indicate cooling.")
			p, e := s.Passage(m[0].ID, "Results", a, end)
			if e != nil || len(p.Locator.Boxes) != 2 || !coherentLocator(&p.Locator, p.Quote) {
				t.Fatal("two lines", e)
			}
			multi := ev
			multi.Locator = &p.Locator
			multi.Quote, multi.QuoteHash = p.Quote, p.QuoteHash
			multi.Locator.Boxes[0][0] = 0
			if s.CheckQuote(multi) != Conflict || coherentLocator(multi.Locator, multi.Quote) {
				t.Fatal("misplaced highlight")
			}
			multi.Locator.Boxes = nil
			pair, e := s.Record(multi)
			if e != nil || len(pair.Locator.Boxes) != 2 || len(multi.Locator.Boxes) > 0 {
				t.Fatal("derive lines", e)
			}
			reloaded, e := s.Event(pair.ID)
			if e != nil || Digest(reloaded.Locator) != Digest(pair.Locator) {
				t.Fatal("reread region", e)
			}
		}
		if i == 30 {
			q, e := s.Save(Question{Original: "Curated cell"})
			if e != nil {
				t.Fatal(e)
			}
			run, e := s.Local(q.ID, "")
			if e != nil {
				t.Fatal(e)
			}
			// Exercise both serialization paths after quote rights narrow.
			ed := m[0]
			ed.Rights.Quote = false
			if _, e := s.DB.Exec("update edition set meta=? where id=?", JSON(ed), ed.ID); e != nil {
				t.Fatal(e)
			}
			for _, audience := range []string{"local", "share"} {
				bundle, e := s.Bundle(Export{Run: run.ID, Revision: s.Revision(), Audience: audience})
				if e != nil {
					t.Fatal(e)
				}
				data := Canonical(bundle)
				for _, restricted := range []string{"Negative values indicate cooling.", "Table 1. Noon", "Noon difference", "Plot A", value} {
					if bytes.Contains(data, []byte(restricted)) {
						t.Error(audience, "restricted table text")
					}
				}
				if len(bundle.Omissions) == 0 || !bytes.Contains(data, []byte(record.QuoteHash)) {
					t.Error(audience, "omission binding lost")
				}
				if _, e := VerifyBytes(data, Hash(data)); e != nil {
					t.Error(audience, "rights-limited replay", e)
				}
			}
		}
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

// Verify the label against the signed cell on the same row, even when an
// equally plausible control row was extracted on the same page.
func TestCellGeometry(t *testing.T) {
	if os.Getenv("LITE_CELLS") != "1" {
		t.Skip("run scripts/cells.sh beside the contained reader")
	}
	s := setup(t)
	file := filepath.Join(t.TempDir(), "columns.pdf")
	count := 0
	for _, i := range []int{0, 5, 10, 15, 20, 25} {
		if e := exec.Command("python3", "../../scripts/layout_fixture.py", file, strconv.Itoa(i)).Run(); e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		d, e := document.Read(t.Context(), document.Binary(), raw, 0)
		if e != nil {
			t.Fatal(e)
		}
		input := Input{Meta: Edition{Title: "Hourly study", Version: "1", Native: strconv.Itoa(i), Source: "fixture", Media: "application/pdf", Tool: document.PDFTool, Rights: ExampleRights()}, Text: d.Text, Original: raw}
		ed, e := s.Import([]Input{input})
		if e != nil {
			t.Fatal(e)
		}
		signed := "−1"
		a := bytes.Index(d.Text, []byte(signed))
		actual, e := s.Passage(ed[0].ID, "Observations", a, a+len(signed))
		if e != nil {
			t.Fatal(e)
		}
		l := actual.Locator
		l.Table = "Table 4"
		l.Caption = "Table 4. Hourly changes at noon"
		l.Row = "Plot A"
		l.Column = "Change (C)"
		l.Unit = "C"
		l.Note = "I compared the signed value with the reference row."
		l.Footnote = "A negative change indicates cooling."
		ev := Event{Kind: "evidence", Edition: ed[0].ID, Hash: ed[0].Hash, Original: ed[0].Original, Quote: signed, QuoteHash: actual.QuoteHash, Locator: &l, Reviewer: "fixture", Confirm: true}
		if e := s.CheckQuote(ev); e != nil {
			t.Fatal("valid table", i, e)
		}
		for _, bad := range []struct {
			name  string
			key   *string
			value string
		}{
			{"other row", &l.Row, "Control"},
			{"row suffix", &l.Row, "lot A"},
			{"column substring", &l.Column, "hange (C)"},
			{"unit substring", &l.Unit, "hange"},
			{"table substring", &l.Table, "able 4"},
			{"caption fragment", &l.Caption, "Table 4. Hourly"},
			{"blank reviewer note", &l.Note, "  "},
			{"altered footnote", &l.Footnote, "A positive change indicates cooling."},
			{"earlier words", &l.Footnote, "Station"},
		} {
			before := *bad.key
			*bad.key = bad.value
			if e := s.CheckQuote(ev); e == nil {
				t.Errorf("layout %d accepted %s", i, bad.name)
			}
			*bad.key = before
		}
		count++
	}
	t.Logf("valid layouts %d/6, negative cases %d", count, count*9)
}
