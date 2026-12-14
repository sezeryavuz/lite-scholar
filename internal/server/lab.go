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
	if !s.shareable(run) {
		fail(w, 403, "private_snapshot")
		return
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
func permittedWrite(p *Principal, method, path string) bool {
	if p.Audience != "" {
		return method == "POST" && (path == "/v1/decisions" && p.allows("screen:write") || path == "/v1/adjudications" && p.allows("adjudicate:write"))
	}
	// Use the contract before looking up an idempotency key. A later client
	// with the same actor may have fewer permissions than the original.
	name := routeName(method, path)
	if p.Role == "researcher" && name == "example" {
		return false
	}
	for _, op := range operations {
		if op.Name != name {
			continue
		}
		if op.Permission == "owner" {
			return p.Role == "owner" && p.CSRF != ""
		}
		return p.satisfies(op.Permission)
	}
	return false
}

func (p *Principal) satisfies(permission string) bool {
	for _, choice := range strings.Split(permission, " or ") {
		allowed := true
		for _, part := range strings.Split(choice, " and ") {
			allowed = allowed && p.allows(part)
		}
		if allowed {
			return true
		}
	}
	return false
}

// A grant is for an approved snapshot. An omission or one narrower
// edition invalidates the projection, even for a conditional re-read.
func (s *Server) shareable(r library.Run) bool {
	for _, c := range r.Sources {
		if c.Source == "rights" && c.Status == "denied" {
			return false
		}
	}
	for _, h := range r.Hits {
		m, err := s.Store.Edition(h.Edition)
		if err != nil || !m.Rights.Lab {
			return false
		}
	}
	return true
}

// Construct the projection from allowed fields so additions to a private
// record cannot silently expand a client grant.
func scrubRun(r *library.Run) {
	out := library.Run{ID: r.ID, Created: r.Created, Revision: r.Revision, Mode: r.Mode, Status: r.Status, Complete: r.Complete, Hits: []library.Hit{}}
	for _, c := range r.Sources {
		out.Sources = append(out.Sources, library.Coverage{
			Source: c.Source, Status: c.Status, Operation: c.Operation, Clock: c.Clock, Page: c.Page,
			HTTP: c.HTTP, Attempts: c.Attempts, Observed: c.Observed, Skipped: c.Skipped, Total: c.Total,
		})
	}
	for _, h := range r.Hits {
		manual := h.SelectedFile && h.Source == "local"
		why := "approved snapshot match"
		if manual {
			why = "approved manual file selection"
		}
		out.Hits = append(out.Hits, library.Hit{
			Edition: h.Edition, Lane: h.Lane, Title: h.Title, Date: h.Date, Language: h.Language,
			SelectedFile: manual, Why: why, Status: h.Status, Source: h.Source, Link: h.Link, Hash: h.Hash,
		})
	}
	*r = out
}

func sharedEdition(m library.Edition, passages bool) library.Edition {
	out := library.Edition{ID: m.ID, Version: m.Version, Title: m.Title, Kind: m.Kind, Language: m.Language, Date: m.Date, Basis: m.Basis, Link: m.Link, DOI: m.DOI, Source: m.Source, Status: m.Status, Checked: m.Checked, Retrieved: m.Retrieved, Hash: m.Hash, Original: m.Original, Media: m.Media, Bytes: m.Bytes, Rights: library.Rights{Basis: m.Rights.Basis, Attribution: m.Rights.Attribution}}
	if passages {
		out.Abstract = m.Abstract
	}
	return out
}

func sharedEvidence(v library.Event) library.Event {
	out := library.Event{ID: v.ID, Run: v.Run, Edition: v.Edition, Kind: v.Kind, Original: v.Original, Hash: v.Hash, Quote: v.Quote, QuoteHash: v.QuoteHash, Confirm: v.Confirm}
	if v.Locator != nil {
		l := v.Locator
		out.Locator = &library.Locator{Section: l.Section, Page: l.Page, Printed: l.Printed, Paragraph: l.Paragraph, Bytes: l.Bytes, Box: l.Box, Boxes: l.Boxes, Glyphs: l.Glyphs}
	}
	return out
}
