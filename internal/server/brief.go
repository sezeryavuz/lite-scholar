// SPDX-License-Identifier: Apache-2.0
package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func (s *Server) canBrief(p *Principal) bool {
	return s.Briefs && p.Role == "owner" && p.CSRF != "" && p.Audience == "" && s.VolumeOK == nil && s.Store.Profile.Version == "local/1"
}

// Read a current card or recheck a previously seen fingerprint. No user
// prompt, supplied passage, external context or write operation is accepted.
func (s *Server) brief(w http.ResponseWriter, r *http.Request, p *Principal, id string) {
	if !s.canBrief(p) {
		fail(w, 403, "briefs_disabled")
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["revision"]) != 1 || r.ContentLength != 0 || len(r.Header.Values("If-Match")) > 1 {
		fail(w, 422, "revision_required")
		return
	}
	revision, e := strconv.Atoi(q.Get("revision"))
	if e != nil || revision < 0 || strconv.Itoa(revision) != q.Get("revision") {
		fail(w, 422, "revision_required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Store.CompileBrief(ctx, id, revision)
	if e != nil {
		failure(w, e)
		return
	}
	if ctx.Err() != nil || !p.Expiry.After(s.Store.Now()) {
		fail(w, 403, "expired")
		return
	}
	tag := "\"" + v.Digest + "\""
	if r.Header.Values("If-Match") != nil && r.Header.Get("If-Match") != tag {
		fail(w, 412, "evidence_changed")
		return
	}
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	send(w, 200, v)
}
