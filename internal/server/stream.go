package server

import (
	"net/http"
	"strconv"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// A stateless, read-only escape path for a full volume. The preview commits
// to the exact audience, cutoff, review revision, permissions and bytes.
// Recompute authorization and the full digest on every request.
func (s *Server) streamBundle(w http.ResponseWriter, r *http.Request, p *Principal, id string, download bool) {
	if !p.satisfies(exportPermission) || p.Audience != "" {
		fail(w, 403, "scope")
		return
	}
	q := r.URL.Query()
	revision, e := strconv.Atoi(q.Get("revision"))
	if e != nil || len(q["revision"]) != 1 || len(q["audience"]) != 1 || len(q) != 2 {
		fail(w, 422, "export_parameters")
		return
	}
	out, e := s.Store.Bundle(library.Export{Run: id, Revision: revision, Audience: q.Get("audience")})
	if e != nil {
		failure(w, e)
		return
	}
	hash, e := library.StreamDigest(out)
	if e != nil {
		failure(w, library.Damaged)
		return
	}
	tag := strconv.Quote(hash)
	w.Header().Set("ETag", tag)
	if !download {
		send(w, 200, M{"digest": hash, "request": out.Request, "omissions": out.Omissions, "hashes": out.Hashes, "saved": false})
		return
	}
	if r.Header.Get("If-Match") == "" {
		fail(w, 428, "preview_required")
		return
	}
	if r.Header.Get("If-Match") != tag {
		fail(w, 412, "review_again")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=\"evidence.json\"")
	_ = library.StreamBundle(w, out)
}
