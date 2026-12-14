package server

import (
	"context"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"net/http"
	"time"
)

// Yield the write turn during pacing. A cancellation or revoked session
// invalidates the pending operation before the next lease can be issued.
func (s *Server) pace(r *http.Request, p *Principal) func(context.Context, time.Duration) error {
	return func(ctx context.Context, d time.Duration) error {
		s.mu.Unlock()
		timer := time.NewTimer(max(d, 0))
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
		s.mu.Lock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		current, _ := s.auth(r)
		if current != p || p.Role != "owner" || p.CSRF == "" {
			return library.Denied
		}
		return nil
	}
}
func (s *Server) thread(r *http.Request, p *Principal, b []byte) (int, M) {
	if p.Role != "owner" || p.CSRF == "" {
		return errResult(library.Denied)
	}
	var x struct {
		Request provider.ThreadRequest
		Confirm string
	}
	if library.Decode(b, &x) != nil {
		return errResult(library.Invalid)
	}
	if x.Confirm == "" {
		v, e := x.Request.Preview(s.Store, s.Ledger, s.Store.Now())
		if e != nil {
			return errResult(e)
		}
		p.thread = v
		p.plan = library.Digest([]any{p.Library, p.Actor, v})
		p.planTTL = s.Store.Now().Add(5 * time.Minute)
		return 200, M{"plan": v, "digest": p.plan, "payable_usd": 0, "external_requests": 0}
	}
	if x.Request != p.thread.ThreadRequest || x.Confirm != p.plan || x.Confirm != library.Digest([]any{p.Library, p.Actor, p.thread}) || !s.Store.Now().Before(p.planTTL) {
		return errResult(library.Conflict)
	}
	plan := p.thread
	p.plan = ""
	p.thread = provider.ThreadPreview{}
	run, e := x.Request.Read(r.Context(), s.Store, s.Ledger, plan, s.Store.Now, s.pace(r, p))
	if e != nil {
		return errResult(e)
	}
	return 201, M{"run": run.ID, "question": run.Question, "status": run.Status}
}
