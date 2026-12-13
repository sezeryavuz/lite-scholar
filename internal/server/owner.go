package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"net/http"
	"time"
)

func (s *Server) providers() any {
	return M{"network": "off", "sources": provider.Profiles(), "payable_usd": 0}
}
func (s *Server) settings(p *Principal) M {
	v, e := s.Ledger.Status()
	binding := M{"configured": false}
	if p.bound(s.Store.Now()) {
		binding = M{"configured": true, "handle": p.binding.Handle, "expires": p.binding.Expires, "provider": p.binding.Provider}
	}
	usage, _ := s.Store.Space()
	return M{"storage": usage, "lab": s.Lab, "binding": binding, "profiles": s.providers(), "profile": s.Store.Profile, "ledger": v, "history_available": e == nil, "persistence": "disabled", "backup": "no independent destination configured"}
}
func (s *Server) owner(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	if s.Store.Now().Sub(p.Auth) > 15*time.Minute {
		fail(w, 403, "recent_authentication_required")
		return
	}
	switch r.URL.Path {
	case "/v1/owner/withdraw":
		var x struct{ Edition, Confirm string }
		if library.Decode(b, &x) != nil {
			failure(w, library.Invalid)
			return
		}
		m, e := s.Store.Edition(x.Edition)
		if e != nil {
			failure(w, e)
			return
		}
		digest := library.Digest([]any{s.Store.Library, m, s.Store.Revision()})
		if x.Confirm == "" {
			send(w, 200, M{"digest": digest, "edition": m.ID})
			return
		}
		if digest != x.Confirm {
			failure(w, library.Conflict)
			return
		}
		if e = s.Store.Revoke(m.ID); e != nil {
			failure(w, e)
			return
		}
		send(w, 200, M{"withdrawn": true})
	case "/v1/owner/cleanup":
		var in struct{ Confirm string }
		if library.Decode(b, &in) != nil {
			failure(w, library.Invalid)
			return
		}
		plan, e := s.Store.Clean(in.Confirm)
		if e != nil {
			failure(w, e)
			return
		}
		send(w, 200, plan)
	case "/v1/owner/provider-bindings", "/v1/owner/provider-test":
		s.binding(w, r, p, key, b)
	case "/v1/owner/revoke-client":
		var x struct{ Actor string }
		if library.Decode(b, &x) != nil {
			fail(w, 422, "actor")
			return
		}
		for k, v := range s.sessions {
			if v.Role != "owner" && v.Actor == x.Actor {
				delete(s.sessions, k)
			}
		}
		send(w, 200, M{"revoked": true})
	case "/v1/owner/limits":
		var x struct {
			Limits  policy.Limits
			Confirm string
		}
		if library.Decode(b, &x) != nil || !x.Limits.Valid() {
			fail(w, 422, "invalid_limits")
			return
		}
		preview := library.Digest(x.Limits)
		if x.Confirm == "" {
			send(w, 200, M{"digest": preview, "requested": x.Limits, "effective": x.Limits.Clamp(policy.Default()), "reason": "product and provider ceilings, no usage reset"})
			return
		}
		if preview != x.Confirm || s.Ledger.Set(x.Limits) != nil {
			fail(w, 409, "limits_changed")
			return
		}
		send(w, 200, s.settings(p))
	case "/v1/owner/clients":
		s.issueClient(w, p, b)
	default:
		fail(w, 403, "disabled")
	}
}
