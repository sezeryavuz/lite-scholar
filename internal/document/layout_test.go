// SPDX-License-Identifier: Apache-2.0
package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type target struct {
	Physical               int
	Printed, Section, Text string
	Region                 [4]int
}
type layout struct {
	Index          int
	Layout, SHA256 string
	Size           [2]int
	Targets        []target
}

// Display-space expected regions were frozen from authored baselines before
// reading the documents. Check both ends against the actual rendered pixels
// so a blank area in a correctly numbered page cannot satisfy the test.
func visibleInk(p Page, box [4]float64) bool {
	horizontal := box[2]-box[0] > box[3]-box[1]
	var low, high bool
	for y := int(box[1] * float64(p.Height)); y < int(box[3]*float64(p.Height)); y++ {
		for x := int(box[0] * float64(p.Width)); x < int(box[2]*float64(p.Width)); x++ {
			index := 4 * (y*p.Width + x)
			if p.Pixels[index] > 160 || p.Pixels[index+1] > 160 || p.Pixels[index+2] > 160 {
				continue
			}
			v := (float64(y)/float64(p.Height) - box[1]) / (box[3] - box[1])
			if horizontal {
				v = (float64(x)/float64(p.Width) - box[0]) / (box[2] - box[0])
			}
			if v < 0.4 {
				low = true
			}
			if v > 0.6 {
				high = true
			}
		}
	}
	return low && high
}

func TestDigitalLayouts(t *testing.T) {
	reader, _ := filepath.Abs("../../bin/lite-pdf")
	if _, e := os.Stat(reader); e != nil {
		if os.Getenv("REQUIRE_PDF") == "1" {
			t.Fatal(e)
		}
		t.Skip("build the PDF helper to exercise the six layouts")
	}
	raw, e := os.ReadFile("../../testdata/document/layout-labels.json")
	var suite []layout
	if e != nil || json.Unmarshal(raw, &suite) != nil || len(suite) != 30 {
		t.Fatal("layout set", e)
	}
	name := filepath.Join(t.TempDir(), "layout.pdf")
	totals := map[string]int{}
	var elapsed []time.Duration
	pages, mapped := 0, 0
	for index, gold := range suite {
		if index != gold.Index || len(gold.Targets) != 2 {
			t.Fatal("case numbering")
		}
		err := exec.Command("python3", "-B", "../../scripts/layout_fixture.py", name, strconv.Itoa(index)).Run()
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(name)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != gold.SHA256 {
			t.Fatal("source changed", index)
		}
		d, err := Read(t.Context(), reader, data, 0)
		if err != nil || len(d.Pages) != 5 || bytes.Count(d.Text, []byte{'\f'}) != 4 {
			t.Fatal("page boundaries", index, err)
		}
		for _, v := range gold.Targets {
			needle := []byte(v.Text)
			a := bytes.Index(d.Text, needle)
			if a < 0 || bytes.Count(d.Text, needle) != 1 {
				t.Errorf("%d expected one occurrence of %q", index, v.Text)
				continue
			}
			n := 1 + bytes.Count(d.Text[:a], []byte{'\f'})
			if n != v.Physical || !strings.Contains(d.Pages[n-1].Text, v.Section) {
				t.Errorf("wrong physical page or section %d %d", index, n)
				continue
			}
			start := time.Now()
			view, err := Read(t.Context(), reader, data, n)
			elapsed = append(elapsed, time.Since(start))
			if err != nil || len(view.Pages) != 1 {
				t.Fatal("render", index, n, err)
			}
			p := view.Pages[0]
			if n != p.Number || p.Printed != v.Printed || p.Text != d.Pages[n-1].Text || p.Width != 2*gold.Size[0] || p.Height != 2*gold.Size[1] {
				t.Errorf("wrong label, derivative or transform %d %d %q %d x %d", index, n, p.Printed, p.Width, p.Height)
				continue
			}
			pages++
			local := a - d.Pages[n-1].Start
			box, span, ok := p.Region(local, local+len(needle))
			if !ok {
				t.Log("unmapped", index, n)
				continue
			}
			if p.Text[p.Glyphs[span[0]].Start:p.Glyphs[span[1]-1].End] != v.Text {
				t.Error("wrong slice", index, n)
				continue
			}
			good := true
			var pt [4]float64
			for k, actual := range box {
				pt[k] = actual * float64(gold.Size[k%2])
				if math.Abs(pt[k]-float64(v.Region[k])) > 3 {
					good = false
				}
			}
			ink := visibleInk(p, box)
			if !good || !ink {
				t.Errorf("region %d, page %d: measured %v, expected %v, visible ends %v", index, n, pt, v.Region, ink)
				continue
			}
			marks, ok := p.Highlights(span)
			if !ok || len(marks) != 1 || marks[0] != box {
				t.Error("single region", index, n, len(marks))
			}
			if strings.Contains(v.Text, "cooled") {
				next := "Outdoor reading at noon."
				pos := strings.Index(p.Text[local:], next)
				if pos < 0 {
					t.Fatal("second line")
				}
				_, pair, found := p.Region(local, local+pos+len(next))
				marks, ok = p.Highlights(pair)
				if !found || !ok || len(marks) != 2 || marks[0] != box || !visibleInk(p, marks[1]) {
					t.Error("separate lines", index, len(marks))
				}
			}
			mapped++
			totals[gold.Layout]++
		}
	}
	slices.Sort(elapsed)
	if len(elapsed) == 60 {
		t.Logf("layout render n=60 p50=%v p95=%v max=%v", elapsed[29], elapsed[56], elapsed[59])
	}
	t.Logf("physical pages %d/60 · regions %d/60 · %v", pages, mapped, totals)
	if pages != 60 || mapped < 57 || len(totals) != 6 {
		t.Fatal("coverage threshold")
	}
}
