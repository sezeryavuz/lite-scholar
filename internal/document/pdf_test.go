package document

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPDFium(t *testing.T) {
	helper, _ := filepath.Abs("../../bin/lite-pdf")
	if _, e := os.Stat(helper); e != nil {
		if os.Getenv("REQUIRE_PDF") == "1" {
			t.Fatal(e)
		}
		t.Skip("run helpers/pdf/build.sh first")
	}
	file := filepath.Join(t.TempDir(), "study.pdf")
	mapped := 0
	pages := 0
	start := time.Now()
	for i := 0; i < 30; i++ {
		if e := exec.Command("python3", "../../scripts/pdf_fixture.py", file, strconv.Itoa(i)).Run(); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		doc, e := Read(context.Background(), helper, b, 0)
		if e != nil || len(doc.Pages) != 10 {
			t.Fatal(i, e)
		}
		gold := 2 + (i+2)%9
		for _, text := range []string{"Shade reduced noon canopy temperature by 2 C in plot A.", "−2"} {
			off := bytes.Index(doc.Text, []byte(text))
			if off < 0 {
				t.Fatalf("target absent in %d: %q", i, doc.Text)
			}
			n := 1 + bytes.Count(doc.Text[:off], []byte("\f"))
			if n != gold {
				t.Fatal(n, gold)
			}
			pages++
			view, e := Read(context.Background(), helper, b, n)
			if e != nil {
				t.Fatal(e)
			}
			p := view.Pages[0]
			if p.Printed != strconv.Itoa(gold-1) || p.Text != doc.Pages[gold-1].Text {
				t.Fatal("edition/page mismatch")
			}
			a := off - doc.Pages[n-1].Start
			box, span, ok := p.Region(a, a+len(text))
			if !ok {
				continue
			}
			if p.Text[p.Glyphs[span[0]].Start:p.Glyphs[span[1]-1].End] != text {
				t.Fatal("offset")
			}
			if text == "−2" && (box[0] < 0.55 || box[2] > 0.64 || box[1] < 0.41 || box[3] > 0.47) {
				t.Fatal("wrong table region", box)
			}
			if strings.HasPrefix(text, "Shade") && (box[1] < 0.18 || box[3] > 0.24) {
				t.Fatal("wrong paragraph region", box)
			}
			mapped++
		}
	}
	if pages != 60 || mapped < 57 {
		t.Fatal(pages, mapped)
	}
	t.Logf("physical pages %d/60, regions %d/60, elapsed %s", pages, mapped, time.Since(start))
	if _, e := Read(context.Background(), helper, []byte("%PDF-1.7\ninvalid"), 0); e == nil {
		t.Fatal("invalid PDF")
	}
}
func FuzzHelperOutput(f *testing.F) {
	f.Add([]byte("LSP1"))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = decode(b, 1) })
}
