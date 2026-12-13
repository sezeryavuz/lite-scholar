package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"net/http"
	"time"
)

func (s *Server) providers() any { return M{"network": "off", "payable_usd": 0} }
func (s *Server) settings(p *Principal) M {
	v, e := s.Ledger.Status()
	return M{"profiles": s.providers(), "profile": s.Store.Profile, "ledger": v, "history_available": e == nil, "persistence": "disabled", "backup": "no independent destination configured"}
}
func (s *Server) owner(w http.ResponseWriter, r *http.Request, p *Principal, key string, b []byte) {
	if s.Store.Now().Sub(p.Auth) > 15*time.Minute {
		fail(w, 403, "recent_authentication_required")
		return
	}
	switch r.URL.Path {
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
		var v struct {
			Run      string
			Passages bool
		}
		if library.Decode(b, &v) != nil || v.Run == "" {
			fail(w, 422, "snapshot_required")
			return
		}
		if _, e := s.Store.Run(v.Run); e != nil {
			failure(w, e)
			return
		}
		scopes := []string{"records:read"}
		if v.Passages {
			scopes = append(scopes, "passages:read")
		}
		client := Principal{Actor: library.ID("reader"), Library: p.Library, Role: "reader", Audience: v.Run, Expiry: s.Store.Now().Add(15 * time.Minute), Scopes: scopes}
		send(w, 201, M{"token": s.issue(client), "actor": client.Actor, "expires": client.Expiry, "scopes": scopes})
	default:
		fail(w, 403, "disabled")
	}
}
