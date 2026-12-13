package server

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var aliasPattern = regexp.MustCompile("^[a-z][a-z0-9_-]{1,30}$")

func (s *Server) issueClient(w http.ResponseWriter, p *Principal, b []byte) {
	var v struct {
		Run, Role, Alias string
		Passages         bool
	}
	if library.Decode(b, &v) != nil || v.Run == "" || len(s.sessions) >= 32 {
		fail(w, 422, "snapshot_required")
		return
	}
	run, e := s.Store.Run(v.Run)
	if e != nil {
		failure(w, e)
		return
	}
	// A snapshot with narrower permissions cannot be projected as a shared collection.
	for _, h := range run.Hits {
		m, err := s.Store.Edition(h.Edition)
		if err != nil || !m.Rights.Lab {
			fail(w, 403, "private_snapshot")
			return
		}
	}
	scopes := []string{"records:read"}
	actor := library.ID("reader")
	if v.Role == "" {
		v.Role = "client"
	}
	if v.Role != "client" {
		if !s.Lab || !aliasPattern.MatchString(v.Alias) || v.Alias == "owner" {
			fail(w, 403, "lab_disabled_or_alias")
			return
		}
		actor = "lab_" + v.Alias
		for _, session := range s.sessions {
			if session.Actor == actor {
				fail(w, 409, "alias_active")
				return
			}
		}
	}
	switch v.Role {
	case "client", "reader":
	case "reviewer":
		scopes = append(scopes, "screen:write")
	case "adjudicator":
		scopes = append(scopes, "adjudicate:write")
	case "operator":
		if v.Passages {
			fail(w, 403, "scope")
			return
		}
		scopes = []string{"capacity:read"}
	default:
		fail(w, 403, "scope")
		return
	}
	if v.Passages {
		scopes = append(scopes, "passages:read")
	}
	client := Principal{Actor: actor, Library: p.Library, Role: v.Role, Audience: v.Run, Expiry: s.Store.Now().Add(15 * time.Minute), Scopes: scopes}
	send(w, 201, M{"token": s.issue(client), "actor": client.Actor, "expires": client.Expiry, "scopes": scopes, "run": v.Run, "role": v.Role})
}

func (s *Server) panel(r *http.Request, p *Principal, b []byte, adjudicate bool) (int, M) {
	if !s.Lab || p.Audience == "" || (adjudicate && !p.allows("adjudicate:write")) || (!adjudicate && !p.allows("screen:write")) {
		return errResult(library.Denied)
	}
	var x struct {
		Run, Edition, Stage, Rule, Action, Reason, Note, Prior string
		Resolves                                               []string
	}
	if library.Decode(b, &x) != nil || x.Run != p.Audience || !s.visible(p, x.Edition) {
		return errResult(library.Denied)
	}
	if r.Header.Get("If-Match") == "" {
		return 428, M{"error": M{"code": "review_revision_required"}}
	}
	if x.Stage == "full text" && !p.allows("passages:read") {
		return errResult(library.Denied)
	}
	ev := library.Event{Blind: true, Kind: "decision", Run: x.Run, Edition: x.Edition, Stage: x.Stage, Rule: x.Rule, Action: x.Action, Reason: x.Reason, Note: x.Note, Prior: x.Prior, Resolves: x.Resolves, Reviewer: p.Actor}
	if adjudicate {
		ev.Kind = "adjudication"
	}
	ev, e := s.Store.Record(ev)
	if e != nil {
		return errResult(e)
	}
	return 201, M{"id": ev.ID, "revision": s.Store.Revision()}
}

// Reject out-of-scope writes before reading their bodies or creating receipts.
func permittedWrite(p *Principal, path string) bool {
	if p.Audience == "" {
		return true
	}
	return path == "/v1/decisions" && p.allows("screen:write") || path == "/v1/adjudications" && p.allows("adjudicate:write")
}
func scrubRun(r *library.Run) {
	r.Base, r.Lineage, r.Index, r.Question = "", "", "", ""
	for i := range r.Sources {
		c := &r.Sources[i]
		c.Request = ""
		c.Route = ""
		if strings.HasPrefix(c.Reason, "preserved from ") || strings.HasPrefix(c.Reason, "carried from ") {
			c.Reason = "from an earlier snapshot"
		}
		c.Receipts = nil
		c.Fingerprint = ""
		c.Validator = ""
		c.Next = ""
		c.Frontier = nil
	}
	for i := range r.Hits {
		h := &r.Hits[i]
		h.Local = nil
		h.Native = ""
		h.MatchedDate, h.DateReview, h.DateBasis = "", "", ""
		if !strings.HasPrefix(h.Why, "synthetic route") {
			h.Why = "approved snapshot match"
		}
	}
	r.Observations = nil
	r.Context = nil
	r.Tick = nil
	r.Windows = nil
	r.Graph = nil
}
