package library

import (
	"bytes"
	"context"
	"github.com/sezeryavuz/lite-scholar/internal/document"
	"slices"
	"strings"
)

func (s *Store) PDF(ctx context.Context, id string, page int) (document.Page, error) {
	m, e := s.Edition(id)
	if e != nil {
		return document.Page{}, e
	}
	if page < 1 || m.Media != "application/pdf" || !document.Available() {
		return document.Page{}, Invalid
	}
	b, e := s.Read(id, true)
	if e != nil {
		return document.Page{}, e
	}
	text, e := s.Read(id, false)
	if e != nil {
		return document.Page{}, e
	}
	d, e := document.Read(ctx, document.Binary(), b, page)
	if e != nil {
		return document.Page{}, e
	}
	p := d.Pages[0]
	pages := bytes.Split(text, []byte{'\f'})
	if page > len(pages) || string(pages[page-1]) != p.Text {
		return document.Page{}, Damaged
	}
	for i := 0; i < page-1; i++ {
		p.Start += len(pages[i]) + 1
	}
	return p, nil
}
func (s *Store) mapPDF(id string, l *Locator, verify *Locator) error {
	view, e := s.PDF(context.Background(), id, l.Page)
	if e != nil {
		return e
	}
	box, span, ok := view.Region(l.Bytes[0]-view.Start, l.Bytes[1]-view.Start)
	if !ok {
		return Unmapped
	}
	marks, ok := view.Highlights(span)
	if !ok {
		return Unmapped
	}
	if len(marks) > 1 {
		l.Boxes = marks
	}
	l.Box = box[:]
	l.Glyphs = span[:]
	l.Printed = view.Printed
	if verify != nil {
		return checkPDF(view, *verify, *l)
	}
	return nil
}
func checkPDF(view document.Page, l Locator, ref Locator) error {
	if (l.Boxes != nil && !slices.Equal(l.Boxes, ref.Boxes)) || !slices.Equal(l.Box, ref.Box) || !slices.Equal(l.Glyphs, ref.Glyphs) || l.Printed != ref.Printed {
		return Conflict
	}
	start, end := ref.Bytes[0]-view.Start, ref.Bytes[1]-view.Start
	if document.PartialNumber(view.Text[:start], view.Text[start:end], view.Text[end:]) {
		return Conflict
	}
	if l.Table == "" {
		if l.Row != "" || l.Column != "" || l.Caption != "" || l.Unit != "" || l.Note != "" || l.Footnote != "" {
			return Conflict
		}
		return nil
	}
	if l.Caption == "" || l.Row == "" || l.Column == "" || l.Unit == "" || len(l.Note) > 2048 || strings.TrimSpace(l.Note) == "" {
		return Invalid
	}
	if !view.MatchesCell(start, end, document.Cell{Number: l.Table, Caption: l.Caption, Row: l.Row, Column: l.Column, Unit: l.Unit, Footnote: l.Footnote}) {
		return Conflict
	}
	return nil
}
