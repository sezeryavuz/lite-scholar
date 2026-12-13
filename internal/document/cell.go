// SPDX-License-Identifier: Apache-2.0
package document

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Cell carries transcribed labels. Notes written by the reader stay separate
// from any exact printed footnote supplied for a geometry check.
type Cell struct {
	Number, Caption, Row, Column, Unit, Footnote string
}

type rect struct{ left, top, right, bottom float64 }

// Transform verified display coordinates back into the ordered page axes.
// Crop and scale have already been applied by PDFium.
func (p Page) upright(a, z int) (rect, bool) {
	b, _, ok := p.Region(a, z)
	if !ok {
		return rect{}, false
	}
	return p.orient(b)
}
func (p Page) orient(b [4]float64) (rect, bool) {
	switch p.Rotation {
	case 0:
		return rect{b[0], b[1], b[2], b[3]}, true
	case 1:
		return rect{b[1], 1 - b[2], b[3], 1 - b[0]}, true
	case 2:
		return rect{1 - b[2], 1 - b[3], 1 - b[0], 1 - b[1]}, true
	case 3:
		return rect{1 - b[3], b[0], 1 - b[1], b[2]}, true
	}
	return rect{}, false
}

func oneSpan(text, label string, a, z int) (int, int, bool) {
	if a < 0 || z > len(text) || a >= z || label == "" {
		return 0, 0, false
	}
	pos := strings.Index(text[a:z], label)
	if pos < 0 {
		return 0, 0, false
	}
	pos += a
	if strings.Contains(text[pos+1:z], label) {
		return 0, 0, false
	}
	return pos, pos + len(label), true
}

func first(text string) rune { r, _ := utf8.DecodeRuneInString(text); return r }
func last(text string) rune  { r, _ := utf8.DecodeLastRuneInString(text); return r }

func separate(before, after string) bool {
	return (before == "" || unicode.IsSpace(last(before))) && (after == "" || unicode.IsSpace(first(after)))
}

func unitIn(header, unit string) bool {
	if unit == "" || unit == header {
		return false
	}
	for start := 0; start < len(header); {
		pos := strings.Index(header[start:], unit)
		if pos < 0 {
			return false
		}
		pos += start
		end := pos + len(unit)
		prev, next := last(header[:pos]), first(header[end:])
		if (pos == 0 || unicode.IsSpace(prev) || strings.ContainsRune("([", prev)) &&
			(end == len(header) || unicode.IsSpace(next) || strings.ContainsRune(")]", next)) {
			return true
		}
		start = pos + 1
	}
	return false
}

func lineStart(text string, at int) int { return strings.LastIndexAny(text[:at], "\r\n") + 1 }
func lineEnd(text string, at int) int {
	n := strings.IndexAny(text[at:], "\r\n")
	if n < 0 {
		return len(text)
	}
	return at + n
}

// PartialNumber rejects an omitted sign, digit or decimal component at
// either edge of a selection. It does not interpret the number or its unit.
func PartialNumber(before, value, after string) bool {
	v := strings.TrimSpace(value)
	a, z := first(v), last(v)
	if unicode.IsDigit(a) || strings.ContainsRune(".,", a) && len(v) > 1 && unicode.IsDigit(first(v[1:])) {
		left := last(before)
		prev := last(strings.TrimRightFunc(before, unicode.IsSpace))
		if unicode.IsDigit(left) || strings.ContainsRune(".,", left) || strings.ContainsRune("−-+±﹣－", prev) {
			return true
		}
	}
	if unicode.IsDigit(z) {
		right := first(after)
		next := first(strings.TrimLeftFunc(after, unicode.IsSpace))
		if unicode.IsDigit(right) || strings.ContainsRune(".,", right) && len(after) > 1 && unicode.IsDigit(first(after[1:])) || strings.ContainsRune("−-+±﹣－", next) {
			return true
		}
	}
	return false
}

// MatchesCell supports single-line, left-to-right printed table labels.
// Reject ambiguous labels and layouts instead of borrowing a nearby row.
func (p Page) MatchesCell(start, end int, c Cell) bool {
	text := p.Text
	if start < 0 || end <= start || end > len(text) || end-start > 2048 {
		return false
	}
	for _, s := range []string{c.Number, c.Caption, c.Row, c.Column, c.Unit, text[start:end]} {
		if len(s) == 0 || len(s) > 2048 || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n\f") {
			return false
		}
	}
	if !strings.HasPrefix(c.Caption, c.Number) || len(c.Number) == len(c.Caption) ||
		!strings.ContainsRune(".:–—- \t", first(c.Caption[len(c.Number):])) ||
		!unitIn(c.Column, c.Unit) || !separate(text[:start], text[end:]) ||
		PartialNumber(text[:start], text[start:end], text[end:]) {
		return false
	}
	a, b, ok := oneSpan(text, c.Caption, 0, start)
	if !ok || strings.TrimSpace(text[lineStart(text, a):lineEnd(text, b)]) != c.Caption {
		return false
	}
	x, y, ok := oneSpan(text, c.Column, b, start)
	if !ok || !separate(text[:x], text[y:]) {
		return false
	}
	row := lineStart(text, start)
	if row <= y {
		return false
	}
	r, s, ok := oneSpan(text, c.Row, row, start)
	if !ok || strings.TrimSpace(text[row:r]) != "" || !separate(text[:r], text[s:]) {
		return false
	}
	cap, ok := p.upright(a, b)
	if !ok {
		return false
	}
	col, ok := p.upright(x, y)
	if !ok {
		return false
	}
	label, ok := p.upright(r, s)
	if !ok {
		return false
	}
	val, ok := p.upright(start, end)
	if !ok {
		return false
	}
	center := (val.left + val.right) / 2
	if !(cap.bottom < col.top && col.bottom < val.top && col.bottom < label.top &&
		center >= col.left && center <= col.right && label.right < val.left &&
		max(label.top, val.top) < min(label.bottom, val.bottom)) {
		return false
	}
	if c.Footnote != "" {
		if len(c.Footnote) > 2048 || strings.TrimSpace(c.Footnote) != c.Footnote || strings.ContainsAny(c.Footnote, "\r\n\f") {
			return false
		}
		i, j, ok := oneSpan(text, c.Footnote, end, len(text))
		if !ok || !separate(text[:i], text[j:]) {
			return false
		}
		foot, ok := p.upright(i, j)
		if !ok || foot.top <= val.bottom {
			return false
		}
	}
	return true
}
