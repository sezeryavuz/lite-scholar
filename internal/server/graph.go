package server

import (
	"net/http"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func (s *Server) expand(r *http.Request, p *Principal, b []byte) (int, M) {
	if p.Role != "owner" || p.CSRF == "" || !p.allows("graph:expand") {
		return errResult(library.Denied)
	}
	var x struct {
		Request provider.Expansion
		Confirm string
	}
	if library.Decode(b, &x) != nil {
		return errResult(library.Invalid)
	}
	v, e := x.Request.Preview(s.Store, s.Ledger)
	if e != nil {
		return errResult(e)
	}
	digest := library.Digest([]any{p.Actor, p.Library, v})
	if x.Confirm == "" {
		p.plan = digest
		p.planTTL = s.Store.Now().Add(5 * time.Minute)
		return 200, M{"plan": v, "digest": digest, "external_requests": 0, "payable_usd": 0}
	}
	if x.Confirm != digest || p.plan != digest || !s.Store.Now().Before(p.planTTL) {
		return errResult(library.Conflict)
	}
	p.plan = ""
	out, e := v.Read(r.Context(), s.Store, s.Ledger, s.pace(r, p))
	if e != nil {
		return errResult(e)
	}
	return 201, M{"run": out.ID, "question": out.Question, "status": out.Status}
}
