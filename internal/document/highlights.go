// SPDX-License-Identifier: Apache-2.0
package document

import (
	"math"
	"unicode"
	"unicode/utf8"
)

// Highlights splits an already verified glyph span into display rectangles.
// A union box remains available to older clients. Drawing the union alone
// can shade intervening evidence, a gutter or an adjacent measurement.
func (p Page) Highlights(span [2]int) ([][4]float64, bool) {
	if span[0] < 0 || span[1] > len(p.Glyphs) || span[1] <= span[0] || p.Width < 1 || p.Height < 1 {
		return nil, false
	}
	var result [][4]float64
	var line [4]float64
	var prior rect
	var height float64
	active := false
	width, h := float64(p.Width), float64(p.Height)
	if p.Rotation%2 == 1 {
		width, h = h, width
	}
	finish := func() {
		if active {
			result = append(result, line)
		}
		active = false
		height = 0
	}
	for _, g := range p.Glyphs[span[0]:span[1]] {
		if g.Start < 0 || g.End > len(p.Text) || g.End <= g.Start || g.uncertain {
			return nil, false
		}
		r, n := utf8.DecodeRuneInString(p.Text[g.Start:g.End])
		if r == utf8.RuneError || g.End-g.Start != n {
			return nil, false
		}
		if r == '\n' || r == '\r' {
			finish()
			continue
		}
		if unicode.IsSpace(r) {
			continue
		}
		b := g.Box
		raw := [4]float64{min(b[0], b[2]), min(b[1], b[3]), max(b[0], b[2]), max(b[1], b[3])}
		for _, x := range raw {
			if !(x >= 0 && x <= 1) {
				return nil, false
			}
		}
		glyph, ok := p.orient(raw)
		if !ok || glyph.top >= glyph.bottom || glyph.left >= glyph.right {
			return nil, false
		}
		if active {
			// A gap in vertical overlap indicates a new baseline. Also split a
			// wide gutter or a return to the opposite margin without a newline.
			above := (prior.top - glyph.bottom) * h
			below := (glyph.top - prior.bottom) * h
			gap := (glyph.left - prior.right) * width
			back := (prior.left - glyph.right) * width
			limit := max(12, 2*max(height, (glyph.bottom-glyph.top)*h))
			if above > 1 || below > 1 || gap > limit || back > limit {
				finish()
			}
		}
		if !active {
			if len(result) >= 128 {
				return nil, false
			}
			line = raw
			prior = glyph
			active = true
		} else {
			line = [4]float64{math.Min(line[0], raw[0]), math.Min(line[1], raw[1]), math.Max(line[2], raw[2]), math.Max(line[3], raw[3])}
			prior.left = min(prior.left, glyph.left)
			prior.right = max(prior.right, glyph.right)
			prior.top = min(prior.top, glyph.top)
			prior.bottom = max(prior.bottom, glyph.bottom)
		}
		height = max(height, (glyph.bottom-glyph.top)*h)
	}
	finish()
	return result, len(result) > 0
}
