// Package document bounds input and verifies output of the external document reader.
package document

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const MiB = 1 << 20
const PDFTool = "PDFium 8206 · glyph map/2"

var invalid = errors.New("unmapped or unsafe document")
var active = make(chan struct{}, 1)

type Glyph struct {
	Start, End int
	Box        [4]float64
}
type Page struct {
	Number  int     `json:"number,omitempty"`
	Printed string  `json:"printed,omitempty"`
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	Start   int     `json:"start,omitempty"`
	Text    string  `json:"text,omitempty"`
	Glyphs  []Glyph `json:"glyphs,omitempty"`
	Pixels  []byte  `json:"-"`
}
type Document struct {
	Pages   []Page
	Text    []byte
	Quality string
}

func Binary() string { exe, _ := os.Executable(); return filepath.Join(filepath.Dir(exe), "lite-pdf") }
func Available() bool {
	i, e := os.Lstat(Binary())
	return e == nil && i.Mode().IsRegular() && i.Mode().Perm()&0022 == 0
}

// Reserve the full helper limit and 64 MiB headroom before reading any
// untrusted document. Unknown core memory must fail closed.
func fitsReader(core uint64) bool { return core > 0 && core <= 448*MiB }

// Once active, continue to enforce both limits. A process that has already
// exited can produce a zero child sample between the final write and Wait.
func fitsWorkingSet(core, helper uint64) bool {
	return core > 0 && helper <= 512*MiB && core <= 960*MiB-helper
}
func Read(parent context.Context, helper string, data []byte, page int) (Document, error) {
	if len(data) > 25*MiB || !bytes.HasPrefix(data, []byte("%PDF-")) || page < 0 || page > 200 || !filepath.IsAbs(helper) {
		return Document{}, invalid
	}
	select {
	case active <- struct{}{}:
		defer func() { <-active }()
	default:
		return Document{}, errors.New("reader busy")
	}
	if !fitsReader(resident(os.Getpid())) {
		return Document{}, errors.New("insufficient memory headroom")
	}
	timeout := 30 * time.Second
	if page > 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, helper, fmt.Sprint(page))
	cmd.Env = []string{"LANG=C"}
	cmd.Dir = "/"
	cmd.Stdin = bytes.NewReader(data)
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return Document{}, e
	}
	if e = cmd.Start(); e != nil {
		return Document{}, e
	}
	stopped := make(chan struct{})
	go func(pid int) {
		defer close(stopped)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !fitsWorkingSet(resident(os.Getpid()), resident(pid)) {
					cancel()
					return
				}
			}
		}
	}(cmd.Process.Pid)
	b, e := io.ReadAll(io.LimitReader(pipe, 36*MiB+1))
	if e != nil || len(b) > 36*MiB {
		cancel()
	}
	err := cmd.Wait()
	cancel()
	<-stopped
	if err != nil || e != nil || len(b) > 36*MiB {
		return Document{}, invalid
	}
	return decode(b, page)
}
func decode(b []byte, selected int) (Document, error) {
	var d Document
	d.Quality = "mapped"
	if !bytes.HasPrefix(b, []byte("LSP1")) {
		return d, invalid
	}
	b = b[4:]
	number := func() int {
		if len(b) < 4 {
			return -1
		}
		n := binary.LittleEndian.Uint32(b)
		b = b[4:]
		return int(n)
	}
	count := number()
	if count < 1 || count > 200 || selected > count {
		return d, invalid
	}
	for i := 1; i <= count; i++ {
		if selected != 0 && selected != i {
			continue
		}
		if i > 1 && selected == 0 {
			d.Text = append(d.Text, '\f')
		}
		p := Page{Number: number(), Width: number(), Height: number(), Start: len(d.Text)}
		if p.Number != i || p.Width < 1 || p.Height < 1 || p.Width > 2048 || p.Height > 2048 {
			return d, invalid
		}
		n := number()
		if n < 0 || n > 256 || n%2 != 0 || n > len(b) {
			return d, invalid
		}
		label := make([]uint16, n/2)
		for j := range label {
			label[j] = binary.LittleEndian.Uint16(b[2*j:])
		}
		p.Printed = strings.TrimRight(string(utf16.Decode(label)), "\x00")
		b = b[n:]
		chars := number()
		if chars < 0 || chars > 250000 {
			return d, invalid
		}
		if chars < 10 {
			d.Quality = "suspect · near-empty page"
		}
		for j := 0; j < chars; j++ {
			r := rune(number())
			if !utf8.ValidRune(r) || r < 32 && r != '\r' && r != '\n' && r != '\t' {
				r = utf8.RuneError
				d.Quality = "suspect · missing glyph"
			}
			start := len(d.Text) - p.Start
			d.Text = utf8.AppendRune(d.Text, r)
			if len(d.Text) > 8*MiB {
				return d, invalid
			}
			if selected > 0 {
				var box [4]float64
				for k := range box {
					v := number()
					dim := p.Width
					if k%2 == 1 {
						dim = p.Height
					}
					if v < 0 || v > dim {
						return d, invalid
					}
					box[k] = float64(v) / float64(dim)
				}
				p.Glyphs = append(p.Glyphs, Glyph{start, len(d.Text) - p.Start, box})
			}
		}
		p.Text = string(d.Text[p.Start:])
		if selected > 0 {
			if len(b) != p.Width*p.Height*4 {
				return d, invalid
			}
			p.Pixels = b
			for j := 3; j < len(b); j += 4 {
				b[j] = 255
			}
			b = nil
		}
		d.Pages = append(d.Pages, p)
	}
	if len(b) != 0 {
		return d, invalid
	}
	return d, nil
}
func (p Page) Region(start, end int) (box [4]float64, span [2]int, ok bool) {
	box = [4]float64{1, 1, 0, 0}
	if start < 0 || end <= start || end > len(p.Text) || !utf8.ValidString(p.Text[start:end]) {
		return
	}
	for i, g := range p.Glyphs {
		if g.Start >= start && g.End <= end {
			if g.Start == start {
				span[0] = i
			}
			span[1] = i + 1
			if g.Box == [4]float64{} {
				continue
			}
			for _, n := range []int{0, 2} {
				box[0] = math.Min(box[0], g.Box[n])
				box[2] = math.Max(box[2], g.Box[n])
				box[1] = math.Min(box[1], g.Box[n+1])
				box[3] = math.Max(box[3], g.Box[n+1])
			}
		}
	}
	return box, span, box[0] < box[2] && box[1] < box[3]
}
