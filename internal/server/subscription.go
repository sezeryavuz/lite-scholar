package server

import (
	"net/http"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func (s *Server) subscription(r *http.Request, p *Principal, id, op string, b []byte) (int, M) {
	if p.Role != "owner" || p.CSRF == "" || !p.allows("subscriptions:manage") {
		return errResult(library.Denied)
	}
	if id == "" && r.Method == "POST" {
		var body struct {
			Request provider.ScheduleRequest `json:"request,omitempty"`
			Confirm string                   `json:"confirm,omitempty"`
		}
		if library.Decode(b, &body) != nil {
			return errResult(library.Invalid)
		}
		if body.Confirm == "" {
			p.reviewed = s.Store.Now().UTC().Truncate(time.Second)
		}
		v, e := body.Request.Preview(s.Store, s.Ledger, p.Actor, p.reviewed)
		if e != nil {
			return errResult(e)
		}
		digest := library.Digest([]any{p.Actor, p.Library, body.Request, v})
		if body.Confirm == "" {
			p.plan = digest
			p.planTTL = p.reviewed.Add(5 * time.Minute)
			return 200, M{"digest": digest, "plan": v, "synthetic_only": true, "external_requests": 0, "file_slots": 0}
		}
		if p.plan != digest || body.Confirm != digest || !s.Store.Now().Before(p.planTTL) {
			return errResult(library.Conflict)
		}
		p.plan = ""
		sub, e := s.Store.Register(v.Proposed)
		if e != nil {
			return errResult(e)
		}
		return 201, M{"subscription": sub.ID}
	}
	if id == "" {
		return errResult(library.Invalid)
	}
	if r.Method == "DELETE" && op == "" {
		op = "revoke"
	}
	switch op {
	case "pause", "resume", "revoke":
		v, e := s.Store.ControlSubscription(id, p.Actor, op)
		if e != nil {
			return errResult(e)
		}
		return 200, M{"state": v.State}
	case "step":
		var a struct {
			At      time.Time `json:"at,omitempty"`
			Outages []string  `json:"outages,omitempty"`
		}
		if library.Decode(b, &a) != nil {
			return errResult(library.Invalid)
		}
		out, e := provider.Step(r.Context(), s.Store, s.Ledger, id, p.Actor, a.At, a.Outages, s.pace(r, p))
		if e != nil {
			return errResult(e)
		}
		return 201, M{"run": out.ID, "question": out.Question, "status": out.Status}
	}
	return errResult(library.Invalid)
}
