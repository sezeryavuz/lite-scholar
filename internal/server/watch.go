// SPDX-License-Identifier: Apache-2.0
package server

import (
	"context"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

// One approved metadata route per grant. The exact public query is reviewed
// separately from the saved private question. The request and byte budgets
// below are lifetime ceilings, additional to the installation ledger.
type WatchRequest struct {
	Plan      provider.Plan `json:"plan"`
	First     time.Time     `json:"first"`
	Expires   time.Time     `json:"expires"`
	Hours     int           `json:"hours"`
	Attempts  int           `json:"attempts"`
	Bytes     int           `json:"bytes"`
	Automatic bool          `json:"automatic"`
}
type WatchEvent struct {
	Scheduled time.Time `json:"scheduled"`
	Started   time.Time `json:"started"`
	Job       string    `json:"job"`
	Run       string    `json:"run,omitempty"`
	State     string    `json:"state"`
	Actor     string    `json:"actor"`
	Attempts  int       `json:"attempts"`
	Bytes     int       `json:"bytes"`
}
type Watch struct {
	ID      string       `json:"id"`
	Library string       `json:"library"`
	Request WatchRequest `json:"request"`
	Policy  string       `json:"policy"`
	State   string       `json:"state"`
	Next    time.Time    `json:"next"`
	History []WatchEvent `json:"history"`
}

func (s *Server) watches() ([]Watch, error) {
	rows, err := s.Store.DB.Query("select k,content from checkpoint where substr(k,1,6)='watch_' order by rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Watch{}
	for rows.Next() {
		var id string
		var data []byte
		var w Watch
		if rows.Scan(&id, &data) != nil || library.Decode(data, &w) != nil || w.Library != s.Store.Library || w.ID != id || len(w.History) > w.Request.Attempts {
			return nil, library.Damaged
		}
		result = append(result, w)
	}
	return result, rows.Err()
}

func (s *Server) watchByID(id string) (Watch, error) {
	all, e := s.watches()
	if e != nil {
		return Watch{}, e
	}
	for _, w := range all {
		if w.ID == id {
			return w, nil
		}
	}
	return Watch{}, library.Missing
}

func (s *Server) writeWatch(w Watch, create bool) error {
	stmt := "update checkpoint set content=? where k=?"
	if create {
		stmt = "insert into checkpoint(content,k) values(?,?)"
	}
	r, e := s.Store.DB.Exec(stmt, library.JSON(w), w.ID)
	if e != nil {
		return e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return library.Conflict
	}
	return nil
}

func (s *Server) watchTerms(req WatchRequest) (M, string, error) {
	plan := req.Plan
	now := s.Store.Now()
	if req.Hours < 6 || req.Hours > 168 || req.Attempts < 1 || req.Attempts > 28 || req.Bytes < 1<<20 || req.Bytes > 28<<20 || !req.First.Before(req.Expires) || req.Expires.Sub(req.First) > 30*24*time.Hour || plan.Base != "" || plan.Probe || plan.Resume || plan.ContextItems != 0 || plan.FileSHA != "" || plan.Pages != 1 {
		return nil, "", library.Invalid
	}
	q, e := s.Store.Question(plan.Question)
	if e != nil {
		return nil, "", e
	}
	ts, e := plan.Templates(s.Connections, now)
	if e != nil {
		return nil, "", e
	}
	destinations := []string{}
	fields := []string{}
	requests := []policy.Request{}
	if plan.Mode == "connected" && len(ts) != 1 {
		return nil, "", library.Denied
	}
	for _, t := range ts {
		p, ok := provider.Lookup(t.Query.Provider)
		if !ok || t.File || t.Credits != 0 || provider.NeedsInput(p.ID) || p.ID == "opencitations" {
			return nil, "", library.Denied
		}
		if plan.Mode == "connected" {
			// Count-dependent operations and any route with an implicit second
			// request cannot be covered by the single-start reservation.
			if !slices.Contains([]string{"datacite", "hn_search", "nasa", "mit", "w3c", "trt", "arxiv", "openaire", "trdizin", "github", "stack", "doaj"}, p.ID) {
				return nil, "", library.Denied
			}
			destinations = append(destinations, t.URL())
		}
		fields = append(fields, p.ID+": "+p.Fields+" ("+p.Retention+")")
		requests = append(requests, t.Admission(provider.Grant{Limits: policy.Default()}))
	}
	status, forecast, e := s.Ledger.Quote(requests)
	if e != nil {
		return nil, "", e
	}
	policyID := library.Digest([]any{s.Store.Library, s.Store.Profile, req, q, ts, fields, status.Preferences, status.Operator, status.Limits})
	return M{"request": req, "destinations": destinations, "retention": fields, "policy": policyID, "forecast": forecast, "remaining": status.Remaining, "payable_usd": 0, "notice": "One start and 1048576 bytes reserved per slot. No file, retries, credential or catch-up burst. Public terms and network address are disclosed on each connected occurrence. The source may keep them. Automatic starts require the service switch."}, policyID, nil
}

func (s *Server) watchAction(p *Principal, id, op string, b []byte) (int, M) {
	now := s.Store.Now().UTC()
	if op == "run" {
		if p.Role != "owner" && (!p.satisfies("monitor:run and monitor:read and discovery:run") || p.watch != id) {
			return errResult(library.Denied)
		}
		if library.Decode(b, &struct{}{}) != nil {
			return errResult(library.Invalid)
		}
		w, e := s.watchByID(id)
		if e != nil {
			return errResult(e)
		}
		return s.startWatch(w, p)
	}
	if p.Role != "owner" || p.CSRF == "" || p.Auth.After(now) || now.Sub(p.Auth) > 15*time.Minute {
		return errResult(library.Denied)
	}
	if id != "" {
		var arg struct{ Action string }
		if library.Decode(b, &arg) != nil {
			return errResult(library.Invalid)
		}
		w, err := s.watchByID(id)
		if err != nil {
			return errResult(err)
		}
		if w.State == "revoked" {
			return errResult(library.Denied)
		}
		switch arg.Action {
		case "pause", "revoke":
			w.State = "paused"
			if arg.Action == "revoke" {
				w.State = "revoked"
			}
			if s.running != nil && len(w.History) > 0 && w.History[len(w.History)-1].Job == s.running.id {
				s.running.cancel()
			}
		case "resume":
			_, pol, e := s.watchTerms(w.Request)
			if w.State != "paused" || e != nil || pol != w.Policy || !now.Before(w.Request.Expires) || !w.Next.Before(w.Request.Expires) || len(w.History) >= watchSlots(w.Request) {
				return errResult(library.Denied)
			}
			w.State = "active"
		default:
			return errResult(library.Invalid)
		}
		if err := s.writeWatch(w, false); err != nil {
			return errResult(err)
		}
		return 200, M{"id": id, "state": w.State}
	}
	var in struct {
		Request WatchRequest
		Confirm string
	}
	if library.Decode(b, &in) != nil || in.Request.First.Before(now) || in.Request.Expires.After(now.Add(30*24*time.Hour)) {
		return errResult(library.Invalid)
	}
	v, pol, e := s.watchTerms(in.Request)
	if e != nil {
		return errResult(e)
	}
	if in.Confirm == "" {
		p.watchPreview = disclosure{digest: library.Digest([]any{library.ID("review"), pol}), policy: pol, until: now.Add(5 * time.Minute)}
		v["digest"] = p.watchPreview.digest
		v["expires"] = p.watchPreview.until
		return 200, v
	}
	if p.watchPreview.digest != in.Confirm || pol != p.watchPreview.policy || !now.Before(p.watchPreview.until) {
		return errResult(library.Conflict)
	}
	active, e := s.watches()
	if e != nil {
		return errResult(e)
	}
	n := 0
	for _, old := range active {
		if old.State == "revoked" || !now.Before(old.Request.Expires) {
			continue
		}
		if old.Request.Plan.Identity() == in.Request.Plan.Identity() {
			return errResult(library.Conflict)
		}
		n++
	}
	if n >= 8 {
		return errResult(library.Capacity)
	}
	w := Watch{ID: library.ID("watch"), Library: s.Store.Library, Request: in.Request, State: "active", Next: in.Request.First, Policy: pol, History: []WatchEvent{}}
	p.watchPreview = disclosure{}
	if err := s.writeWatch(w, true); err != nil {
		return errResult(err)
	}
	return 201, M{"id": w.ID, "state": w.State}
}

func watchSlots(r WatchRequest) int { return min(r.Attempts, r.Bytes/(1<<20)) }

// Called under the coordinator lock. A committed slot precedes all I/O.
// Loss of a worker leaves a visible interrupted slot, never a free retry.
func (s *Server) startWatch(w Watch, p *Principal) (int, M) {
	now := s.Store.Now().UTC()
	req := w.Request
	if !s.Watches || s.stopping || !s.mounted() || w.State != "active" || !now.Before(req.Expires) || !w.Next.Before(req.Expires) || len(w.History) >= watchSlots(req) || now.Before(w.Next) || p == nil && !req.Automatic {
		return errResult(library.Denied)
	}
	if s.running != nil {
		return errResult(library.Conflict)
	}
	if _, pol, e := s.watchTerms(req); e != nil || pol != w.Policy {
		return errResult(library.Denied)
	}
	q, e := s.Store.Question(req.Plan.Question)
	if e != nil {
		return errResult(e)
	}
	release, e := s.Store.Reserve(library.Growth{Saved: 65536, Journal: 131072})
	if e != nil {
		return errResult(e)
	}
	defer release()
	actor := "timer"
	if p != nil {
		actor = p.Actor
	}
	id := library.ID("job")
	history := append(w.History, WatchEvent{Scheduled: w.Next, Started: now, Job: id, Actor: actor, State: "running"})
	w.History = history
	w.Next = now.Add(time.Duration(req.Hours) * time.Hour)
	tx, e := s.Store.DB.Begin()
	if e != nil {
		return errResult(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec("insert into jobs values(?,'running','')", id); e == nil {
		var affected int64
		update, err := tx.Exec("update checkpoint set content=? where k=?", library.JSON(w), w.ID)
		if err == nil {
			affected, err = update.RowsAffected()
		}
		if err != nil || affected != 1 {
			return errResult(library.Damaged)
		}
		e = tx.Commit()
	}
	if e != nil {
		return errResult(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	active := &runningJob{id: id, actor: actor, cancel: cancel, done: make(chan struct{})}
	s.running = active
	if p != nil {
		p.abort = cancel
	}
	generation := s.generation
	exec := provider.Execution{Store: s.Store, Ledger: s.Ledger, Actor: w.ID, Connections: s.Connections, Automatic: true}
	exec.Guard = func(f func() error) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		current, err := s.watchByID(w.ID)
		if err != nil || current.State != "active" || current.Policy != w.Policy || s.stopping || !s.Watches || !s.mounted() || s.generation != generation || ctx.Err() != nil || !s.Store.Now().Before(req.Expires) {
			return library.Denied
		}
		if p != nil && !s.Store.Now().Before(p.Expiry) {
			return library.Denied
		}
		if f != nil {
			return f()
		}
		return nil
	}
	go func() {
		defer close(active.done)
		defer cancel()
		run, err := exec.Discover(ctx, req.Plan, q)
		s.mu.Lock()
		defer s.mu.Unlock()
		if p != nil {
			p.abort = nil
		}
		s.running = nil
		cur, e := s.watchByID(w.ID)
		if e != nil || !s.mounted() || len(cur.History) == 0 {
			s.jobError = id
			return
		}
		row := &cur.History[len(cur.History)-1]
		if row.Job != id {
			s.jobError = id
			return
		}
		row.State = "failed"
		if err == nil {
			row.State = run.Status
			row.Run = run.ID
		} else if ctx.Err() != nil {
			row.State = "cancelled"
		}
		for _, c := range run.Sources {
			row.Attempts += c.Attempts
			row.Bytes += c.Bytes
		}
		if (err != nil || row.State == "failed") && cur.State == "active" {
			cur.State = "paused"
		}
		if e = s.writeWatch(cur, false); e != nil {
			s.jobError = id
			return
		}
		state := "complete"
		if err != nil {
			state = row.State
		}
		if _, e = s.Store.DB.Exec("update jobs set state=?,run=? where id=?", state, row.Run, id); e != nil {
			s.jobError = id
		}
	}()
	return 202, M{"job": id, "state": "running", "status_url": "/v1/jobs/" + id}
}

func (s *Server) dueWatches() {
	if !s.Watches || s.running != nil || s.stopping {
		return
	}
	ws, e := s.watches()
	if e != nil {
		return
	}
	for _, w := range ws {
		if w.State != "active" {
			continue
		}
		if n := len(w.History); n > 0 && w.History[n-1].State == "running" {
			w.History[n-1].State = "interrupted"
			w.State = "paused"
		} else if !s.Store.Now().Before(w.Request.Expires) {
			w.State = "expired"
		} else if len(w.History) >= watchSlots(w.Request) || !w.Next.Before(w.Request.Expires) {
			w.State = "exhausted"
		} else if w.Request.Automatic && !s.Store.Now().Before(w.Next) {
			if status, _ := s.startWatch(w, nil); status == 202 {
				return
			}
			w.State = "paused"
		} else {
			continue
		}
		_ = s.writeWatch(w, false)
	}
}
