// SPDX-License-Identifier: Apache-2.0
package library

import "unicode/utf8"

func regionOK(x []float64) bool {
	return len(x) == 4 && 0 <= x[0] && x[0] < x[2] && x[2] <= 1 && 0 <= x[1] && x[1] < x[3] && x[3] <= 1
}

// Check relationships that survive in a portable handoff. This cannot
// replace reading the independently trusted original and matching its page.
func coherentLocator(l *Locator, quote string) bool {
	if l == nil || l.Page < 1 || l.Paragraph < 1 || l.Bytes[0] < 0 || l.Bytes[1] <= l.Bytes[0] || l.Bytes[1]-l.Bytes[0] > 2048 {
		return false
	}
	if quote != "" && l.Bytes[1]-l.Bytes[0] != len(quote) {
		return false
	}
	if len(l.Box) == 0 {
		return len(l.Glyphs) == 0 && len(l.Boxes) == 0 && l.Printed == "" && l.Table == "" && l.Row == "" && l.Column == "" && l.Caption == "" && l.Unit == "" && l.Footnote == "" && l.Note == ""
	}
	if l.Page > 200 || !regionOK(l.Box) || len(l.Glyphs) != 2 || l.Glyphs[0] < 0 || l.Glyphs[1] <= l.Glyphs[0] || l.Glyphs[1] > 250000 {
		return false
	}
	count := l.Glyphs[1] - l.Glyphs[0]
	if count > l.Bytes[1]-l.Bytes[0] || quote != "" && count != utf8.RuneCountInString(quote) {
		return false
	}
	if len(l.Boxes) == 0 {
		return true
	}
	if len(l.Boxes) < 2 || len(l.Boxes) > min(128, count) {
		return false
	}
	union := [4]float64{1, 1, 0, 0}
	for _, mark := range l.Boxes {
		if !regionOK(mark[:]) {
			return false
		}
		union[0] = min(union[0], mark[0])
		union[1] = min(union[1], mark[1])
		union[2] = max(union[2], mark[2])
		union[3] = max(union[3], mark[3])
	}
	return union == [4]float64(l.Box)
}
