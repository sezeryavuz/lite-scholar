// SPDX-License-Identifier: Apache-2.0
// Command pagereview produces local review material for the fixed synthetic
// PDF set only. It cannot load a user-supplied document or set a review flag.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
)

const setDigest = "b1293aeae5d3526f37d181684d58c8b15e3bf4bd3651c4438ac62cca43428afc"
const result = "Shade reduced noon canopy temperature by 2 C in plot A."

type proposal struct {
	Text    string     `json:"text"`
	Bytes   [2]int     `json:"utf8_bytes"`
	Box     [4]float64 `json:"box"`
	Glyphs  [2]int     `json:"glyphs"`
	Page    int        `json:"page"`
	Printed string     `json:"printed"`
}

type page struct {
	Text   string `json:"text"`
	PNG    []byte `json:"png"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type report struct {
	Source  string     `json:"source_sha256"`
	Text    string     `json:"text_sha256"`
	Pages   []page     `json:"pages"`
	Targets []proposal `json:"targets"`
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func readSet(r io.Reader) ([][]byte, error) {
	wire, e := io.ReadAll(io.LimitReader(r, 1<<20))
	var docs [][]byte
	if e != nil || len(wire) >= 1<<20 || json.Unmarshal(wire, &docs) != nil || len(docs) != 50 {
		return nil, fmt.Errorf("invalid fixture list")
	}
	var hashes []byte
	for _, d := range docs {
		sum := sha256.Sum256(d)
		hashes = append(hashes, sum[:]...)
	}
	if digest(hashes) != setDigest {
		return nil, fmt.Errorf("unexpected fixture set")
	}
	return docs, nil
}

func render(helper string, index int, input []byte) (report, error) {
	var row report
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	all, e := document.Read(ctx, helper, input, 0)
	if e != nil || len(all.Pages) != 10 {
		return row, fmt.Errorf("incomplete document")
	}
	row.Source = digest(input)
	row.Text = digest(all.Text)
	quotes := []string{result, "−2"}
	if index >= 30 {
		quotes = []string{"−" + strconv.Itoa(index-29)}
	}
	for i, label := range all.Pages {
		view, e := document.Read(ctx, helper, input, i+1)
		if e != nil || len(view.Pages) != 1 {
			return row, fmt.Errorf("rendering stopped")
		}
		single := view.Pages[0]
		if single.Number != i+1 || single.Text != label.Text || single.Printed != label.Printed {
			return row, fmt.Errorf("page mismatch")
		}
		var buf bytes.Buffer
		if png.Encode(&buf, &image.RGBA{Pix: single.Pixels, Stride: single.Width * 4, Rect: image.Rect(0, 0, single.Width, single.Height)}) != nil {
			return row, fmt.Errorf("image failure")
		}
		row.Pages = append(row.Pages, page{single.Text, buf.Bytes(), single.Width, single.Height})
		for _, q := range quotes {
			start := bytes.Index(all.Text, []byte(q))
			if start < 0 || bytes.Count(all.Text, []byte(q)) != 1 {
				return row, fmt.Errorf("ambiguous target")
			}
			end := start + len(q)
			if start < label.Start || end > label.Start+len(label.Text) {
				continue
			}
			box, span, ok := single.Region(start-label.Start, end-label.Start)
			if !ok {
				return row, fmt.Errorf("unmapped target")
			}
			row.Targets = append(row.Targets, proposal{q, [2]int{start, end}, box, span, single.Number, single.Printed})
		}
	}
	if len(row.Targets) != len(quotes) || ctx.Err() != nil {
		return row, fmt.Errorf("incomplete links")
	}
	return row, nil
}

func run() error {
	inputs, e := readSet(os.Stdin)
	if e != nil {
		return e
	}
	helper, e := filepath.Abs("bin/lite-pdf")
	if e != nil {
		return fmt.Errorf("reader path")
	}
	info, e := os.Lstat(helper)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("check reader permissions")
	}
	out := json.NewEncoder(os.Stdout)
	for i, doc := range inputs {
		row, e := render(helper, i, doc)
		if e != nil {
			return fmt.Errorf("fixture %d: %w", i+1, e)
		}
		if out.Encode(row) != nil {
			return fmt.Errorf("output unavailable")
		}
	}
	return nil
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
