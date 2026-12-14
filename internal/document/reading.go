// SPDX-License-Identifier: Apache-2.0
package document

import (
	"bytes"
	"unicode"
	"unicode/utf8"
)

// Reading is a lookup aid. Both intervals are zero-based, half-open UTF-8
// byte ranges relative to the beginning of the supplied quotation. The
// unchanged passages between them map byte for byte.
type Reading struct {
	Version string          `json:"version"`
	Text    string          `json:"text"`
	Changes []ReadingChange `json:"changes"`
}
type ReadingChange struct {
	Raw  [2]int `json:"raw"`
	Read [2]int `json:"read"`
	Rule string `json:"rule"`
}

var ligatures = [...]string{"ff", "fi", "fl", "ffi", "ffl", "st", "st"}

// edits visits non-overlapping differences only. A physical page boundary,
// mathematical minus, signed value, inline hyphen and blank line all survive.
// Any compound split at a line end remains a human interpretation problem.
func edits(text []byte, emit func(a, z int, replacement, rule string) bool) bool {
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRune(text[i:])
		end := i + n
		switch {
		case r >= 0xfb00 && r <= 0xfb06:
			if !emit(i, end, ligatures[r-0xfb00], "ligature") {
				return false
			}
		case r == '\u00ad' || r == '-' || r == '\u2010':
			prev, _ := utf8.DecodeLastRune(text[:i])
			if !unicode.IsLetter(prev) {
				break
			}
			z := end
			if z < len(text) && text[z] == '\r' {
				z++
			}
			if z < len(text) && text[z] == '\n' {
				z++
			}
			if z == end && r != '\u00ad' {
				break
			}
			next, _ := utf8.DecodeRune(text[z:])
			if !unicode.IsLetter(next) {
				break
			}
			rule := "line hyphen"
			if r == '\u00ad' {
				rule = "discretionary hyphen"
			}
			if !emit(i, z, "", rule) {
				return false
			}
			end = z
		}
		i = end
	}
	return true
}

// ReadingMap returns nil for unchanged text. No lookup transformation is
// used for the source digest, quotation digest or exact index.
func ReadingMap(raw []byte) *Reading {
	if len(raw) == 0 || len(raw) > 2048 || !utf8.Valid(raw) {
		return nil
	}
	var out bytes.Buffer
	var changes []ReadingChange
	previous := 0
	edits(raw, func(a, z int, replacement, rule string) bool {
		out.Write(raw[previous:a])
		start := out.Len()
		out.WriteString(replacement)
		changes = append(changes, ReadingChange{[2]int{a, z}, [2]int{start, out.Len()}, rule})
		previous = z
		return true
	})
	if previous == 0 {
		return nil
	}
	out.Write(raw[previous:])
	return &Reading{Version: "layout/1", Text: out.String(), Changes: changes}
}

// LocateReading searches a derivative for one case-sensitive reading.
// Streaming prefix matching uses memory proportional to the needle, even on
// a long document of repeated ligatures. Retain the source start for only
// the last needle-length bytes and reject matches that split a single glyph.
// A second valid occurrence is enough to stop, including an overlapping one.
func LocateReading(text []byte, needle string) (start, end, count int) {
	n := len(needle)
	if n == 0 || n > 2048 || !utf8.ValidString(needle) || bytes.IndexByte([]byte(needle), '\f') >= 0 {
		return
	}
	prefix := make([]int, n)
	for i, k := 1, 0; i < n; i++ {
		for k > 0 && needle[i] != needle[k] {
			k = prefix[k-1]
		}
		if needle[i] == needle[k] {
			k++
		}
		prefix[i] = k
	}
	starts := make([]int, n)
	idx, k := 0, 0
	emit := func(b byte, a, z int) bool {
		starts[idx] = a
		idx++
		if idx == n {
			idx = 0
		}
		for k > 0 && needle[k] != b {
			k = prefix[k-1]
		}
		if needle[k] == b {
			k++
		}
		if k == n {
			k = prefix[k-1]
			if starts[idx] >= 0 && z >= 0 {
				count++
				if count > 1 {
					start, end = 0, 0
					return false
				}
				start, end = starts[idx], z
			}
		}
		return true
	}
	previous := 0
	plain := func(to int) bool {
		for i := previous; i < to; i++ {
			if !emit(text[i], i, i+1) {
				return false
			}
		}
		return true
	}
	complete := edits(text, func(a, z int, replacement, _ string) bool {
		if !plain(a) {
			return false
		}
		for j := 0; j < len(replacement); j++ {
			left, right := -1, -1
			if j == 0 {
				left = a
			}
			if j == len(replacement)-1 {
				right = z
			}
			if !emit(replacement[j], left, right) {
				return false
			}
		}
		previous = z
		return true
	})
	if complete {
		plain(len(text))
	}
	return
}
