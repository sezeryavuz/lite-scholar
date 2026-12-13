package server

import (
	"image"
	"image/png"
	"net/http"
	"strconv"
)

func (s *Server) page(w http.ResponseWriter, r *http.Request, p *Principal, id string) {
	if p.Role != "owner" {
		fail(w, 403, "scope")
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("number"))
	page, e := s.Store.PDF(r.Context(), id, n)
	if e != nil {
		failure(w, e)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, &image.RGBA{Pix: page.Pixels, Stride: page.Width * 4, Rect: image.Rect(0, 0, page.Width, page.Height)})
}
