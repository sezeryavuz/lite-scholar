// SPDX-License-Identifier: Apache-2.0
package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func (s *Server) canAnnotate(p *Principal) bool {
	return s.Announcements && p.Role == "owner" && p.Audience == "" && p.CSRF != "" && s.Store.Profile.Version == "local/1"
}

type linkRequest struct {
	Entry   provider.Announcement `json:"entry"`
	Confirm string                `json:"confirm,omitempty"`
}

// A stopped source always prevents intake. An old receipt is checked by
// the same path with replay=true and can never dispatch a second import.
func (s *Server) announcement(p *Principal, b []byte, replay bool) (int, M) {
	if !s.canAnnotate(p) {
		return errResult(library.Denied)
	}
	var x linkRequest
	if library.Decode(b, &x) != nil {
		return errResult(library.Invalid)
	}
	state, e := s.Ledger.Status()
	id := x.Entry.Source
	if e != nil || state.Operator.Routes[id].Disabled || state.Preferences[id].Disabled {
		return errResult(library.Denied)
	}
	record, e := provider.PrepareAnnouncement(x.Entry, p.Actor, s.Store.Now())
	if e != nil {
		return errResult(e)
	}
	digest := library.Digest([]any{"manual-post/1", p.Actor, p.Library, x.Entry, record.Meta.Announcement.Policy, state.Operator.Routes[id], state.Preferences[id]})
	if x.Confirm != "" && x.Confirm != digest {
		return errResult(library.Conflict)
	}
	if x.Confirm == "" || replay {
		return 200, M{"digest": digest}
	}
	added, e := s.Store.Import([]library.Input{record})
	if e != nil {
		return errResult(e)
	}
	return 201, M{"edition": added[0].ID, "count": len(added)}
}
