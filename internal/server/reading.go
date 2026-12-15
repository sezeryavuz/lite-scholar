// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"unicode/utf8"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Return a view into the verified text. No reading positions or search records
// are written. Only physical PDF page numbers can identify printed content.
func (s *Server) readingPage(id string, number int) (M, error) {
	m, err := s.Store.Edition(id)
	if err != nil {
		return nil, err
	}
	text, err := s.Store.Read(id, false)
	if err != nil {
		return nil, err
	}
	physical := m.Media == "application/pdf"
	start, end, count, truncated := readingRange(text, number, physical)
	if number < 1 || number > count {
		return nil, library.Invalid
	}
	return M{"edition": m.ID, "sha256": m.Hash, "number": number, "count": count,
		"physical": physical, "start": start, "end": end, "text": string(text[start:end]),
		"truncated": truncated}, nil
}

func readingRange(text []byte, number int, physical bool) (start, end, count int, truncated bool) {
	if physical {
		// Use precisely the same separators as the renderer, including blank pages.
		count = bytes.Count(text, []byte{'\f'}) + 1
		if number < 1 || number > count {
			return
		}
		for i := 1; i < number; i++ {
			start += bytes.IndexByte(text[start:], '\f') + 1
		}
		page, _, _ := bytes.Cut(text[start:], []byte{'\f'})
		n := readingCut(page, 64<<10)
		return start, start + n, count, n < len(page)
	}
	// Reflow other texts without dropping whitespace or splitting UTF-8.
	for pos := 0; pos < len(text); {
		n := readingCut(text[pos:], 4096)
		count++
		if count == number {
			start, end = pos, pos+n
		}
		pos += n
	}
	return
}

func readingCut(text []byte, limit int) int {
	if len(text) <= limit {
		return len(text)
	}
	for _, sep := range []byte{'\n', ' ', '\t'} {
		if i := bytes.LastIndexByte(text[:limit], sep); i >= limit*3/4 {
			return i + 1
		}
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return limit
}
