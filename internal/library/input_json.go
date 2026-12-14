// SPDX-License-Identifier: Apache-2.0
package library

import (
	"strconv"
	"strings"
	"unicode"
)

// The JSON decoder matches struct fields by Unicode simple folding. A
// lowercase-only check would let two spellings select the same field.
func jsonField(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 {
			if r >= 'A' && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return unicode.ToLower(next)
			}
			r = next
		}
	}, name)
}

// JSONWithin bounds object overhead in addition to the byte limit. Count separators
// outside strings before building a potentially large tree.
func JSONWithin(b []byte, limit int) bool {
	quoted := false
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			quoted = !quoted
		case '\\':
			if quoted {
				i++
			}
		case '[', '{', ',', ':':
			if !quoted {
				limit--
				if limit < 0 {
					return false
				}
			}
		}
	}
	return !quoted
}

// ValidJSONEscapes checks identity-bearing records before decoding.
// A JSON decoder can silently replace an unmatched UTF-16 escape. A
// replacement would change a title or a name even in a lossless round trip.
func ValidJSONEscapes(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		i++
		if i >= len(b) {
			return false
		}
		if b[i] != 'u' {
			continue
		}
		if i+4 >= len(b) {
			return false
		}
		x, err := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
		if err != nil || x == 0 {
			return false
		}
		i += 4
		if x >= 0xdc00 && x <= 0xdfff {
			return false
		}
		if x < 0xd800 || x > 0xdbff {
			continue
		}
		if i+6 >= len(b) || b[i+1] != '\\' || b[i+2] != 'u' {
			return false
		}
		y, err := strconv.ParseUint(string(b[i+3:i+7]), 16, 16)
		if err != nil || y < 0xdc00 || y > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}
