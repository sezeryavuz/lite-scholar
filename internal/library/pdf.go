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
func (s *Store) mapPDF(id string, l *Locator) error {
	view, e := s.PDF(context.Background(), id, l.Page)
	if e != nil {
		return e
	}
	box, span, ok := view.Region(l.Bytes[0]-view.Start, l.Bytes[1]-view.Start)
	if !ok {
		return Invalid
	}
	l.Box = box[:]
	l.Glyphs = span[:]
	l.Printed = view.Printed
	return nil
}
func (s *Store) checkPDF(id string, l Locator, ref Locator) error {
	if !slices.Equal(l.Box, ref.Box) || !slices.Equal(l.Glyphs, ref.Glyphs) || l.Printed != ref.Printed {
		return Conflict
	}
	if l.Table == "" {
		if l.Row != "" || l.Column != "" || l.Caption != "" || l.Unit != "" || l.Note != "" {
			return Conflict
		}
		return nil
	}
	if l.Caption == "" || l.Row == "" || l.Column == "" || l.Unit == "" || l.Note == "" {
		return Invalid
	}
	b, e := s.Read(id, false)
	if e != nil {
		return e
	}
	before := string(b[:l.Bytes[0]])
	after := string(b[l.Bytes[1]:])
	if strings.HasSuffix(strings.TrimRight(before, " \t"), "−") || strings.HasSuffix(strings.TrimRight(before, " \t"), "-") {
		return Conflict
	}
	if len(before) > 0 && strings.ContainsAny(before[len(before)-1:], "0123456789.,") || len(after) > 0 && strings.ContainsAny(after[:1], "0123456789.,") {
		return Conflict
	}
	_, last, _ := strings.Cut(before[strings.LastIndex(before, "\f")+1:], l.Caption)
	if !strings.Contains(l.Caption, l.Table) || !strings.Contains(l.Column, l.Unit) || !strings.Contains(last, l.Column) || !strings.Contains(last, l.Row) || strings.Index(last, l.Row) < strings.Index(last, l.Column) {
		return Conflict
	}
	return nil
}
