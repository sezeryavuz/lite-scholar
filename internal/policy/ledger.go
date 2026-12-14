// Package policy mediates every simulated outbound operation. It has no live transport.
package policy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const MiB = 1 << 20

type Limits struct {
	Attempts   int `json:"attempts"`
	Bytes      int `json:"bytes"`
	Daily      int `json:"daily"`
	DailyBytes int `json:"daily_bytes"`
	Downloads  int `json:"downloads"`
	FileBytes  int `json:"file_bytes"`
	Credits    int `json:"credits"`
}

func Default() Limits { return Limits{48, 12 * MiB, 144, 36 * MiB, 2, 25 * MiB, 500} }
func (l Limits) Valid() bool {
	return l.Attempts >= 0 && l.Bytes >= 0 && l.Daily >= 0 && l.DailyBytes >= 0 && l.Downloads >= 0 && l.FileBytes >= 0 && l.Credits >= 0
}
func (l Limits) Clamp(o Limits) Limits {
	return Limits{min(l.Attempts, o.Attempts), min(l.Bytes, o.Bytes), min(l.Daily, o.Daily), min(l.DailyBytes, o.DailyBytes), min(l.Downloads, o.Downloads), min(l.FileBytes, o.FileBytes), min(l.Credits, o.Credits)}
}

type Usage struct {
	Attempts, Bytes, Auto, AutoBytes, Files, FileBytes, Credits int
}
type Host struct {
	// A provider's request count and its included monetary units have
	// different reset windows. An exhausted pool binds all callers.
	RequestsLeft       *int  `json:",omitempty"`
	RequestsReset      int64 `json:",omitempty"`
	Recovering         bool  `json:",omitempty"`
	Last               int64
	LastStatus         string
	Next, Pause, Reset int64
	Remaining          *int
	Failed             int
	Blocked            bool
	Active             string
}

func (h *Host) expire(now int64) {
	if h.Remaining != nil && h.Reset != 0 && h.Reset <= now {
		h.Remaining = nil
		h.Reset = 0
	}
	if h.RequestsLeft != nil && h.RequestsReset > 0 && h.RequestsReset <= now {
		h.RequestsLeft = nil
		h.RequestsReset = 0
	}
}

type Run struct {
	Start  int64
	Used   Usage
	Routes map[string]int
	Closed map[string]Ticket `json:",omitempty"`
	Viewed map[string]bool   `json:",omitempty"`
}
type state struct {
	Operator    Bound
	Preferences map[string]Rule
	Providers   map[string]Usage
	Day         string
	Last        int64
	Hold        int64
	Limits      Limits
	Total       Usage
	Hosts       map[string]Host
	Runs        map[string]Run
	Active      map[string]Ticket
}
type Ledger struct {
	db  *sql.DB
	Now func() time.Time
}

func Open(root string, now func() time.Time) (*Ledger, error) {
	path := filepath.Join(root, "admission.sqlite")
	fi, stat := os.Lstat(path)
	fresh := os.IsNotExist(stat)
	if !fresh && (stat != nil || !library.SingleFile(fi) || fi.Size() == 0) {
		return nil, library.Damaged
	}
	u := url.URL{Scheme: "file", Path: path}
	db, e := sql.Open("sqlite3", u.String()+"?_synchronous=FULL&_txlock=immediate&_busy_timeout=5000")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	l := &Ledger{db, now}
	if fresh {
		if _, e = db.Exec(`create table if not exists ledger(id integer primary key,body blob);create table if not exists receipts(id text primary key,at integer,host text,bytes integer,units integer,status text)`); e != nil {
			db.Close()
			return nil, e
		}
		initial := state{Limits: Default(), Hosts: map[string]Host{}, Active: map[string]Ticket{}, Runs: map[string]Run{}}
		if _, e = db.Exec("insert or ignore into ledger values(1,?)", library.JSON(initial)); e != nil {
			db.Close()
			return nil, e
		}
	} else {
		var count int
		if db.QueryRow("select count(*) from ledger where id=1").Scan(&count) != nil || count != 1 {
			db.Close()
			return nil, library.Damaged
		}
	}
	e = l.change(func(s *state, t time.Time) error {
		// Restart loses leases, never the worst-case reservations.
		for id, a := range s.Active {
			h := s.Hosts[a.Host]
			h.Active = ""
			s.Hosts[a.Host] = h
			delete(s.Active, id)
		}
		return nil
	})
	if e != nil {
		db.Close()
		return nil, e
	}
	return l, nil
}
func (l *Ledger) Close() { l.db.Close() }
func (l *Ledger) change(fn func(*state, time.Time) error) error {
	tx, e := l.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var b []byte
	var s state
	if tx.QueryRow("select body from ledger where id=1").Scan(&b) != nil || json.Unmarshal(b, &s) != nil {
		return library.Damaged
	}
	if !s.valid() {
		return library.Damaged
	}
	t := l.Now().UTC()
	day := t.Format(time.DateOnly)
	if s.Last > t.UnixMilli() {
		return errors.New("clock rollback")
	}
	if day != s.Day {
		s.Day = day
		s.Total = Usage{}
		s.Providers = nil
		s.Runs = map[string]Run{}
	}
	if s.Providers == nil {
		s.Providers = map[string]Usage{}
	}
	for k, h := range s.Hosts {
		if h.RequestsLeft != nil && (*h.RequestsLeft < 0 || h.RequestsReset <= 0) {
			return library.Damaged
		}
		h.expire(t.UnixMilli())
		s.Hosts[k] = h
	}
	for k, r := range s.Runs {
		if t.UnixMilli()-r.Start > 120000 {
			delete(s.Runs, k)
		}
	}
	s.Last = t.UnixMilli()
	before := make(map[string]Ticket)
	for id, v := range s.Active {
		before[id] = v
	}
	if e = fn(&s, t); e != nil {
		return e
	}
	for id, v := range s.Active {
		if _, ok := before[id]; !ok {
			if _, e = tx.Exec("insert into receipts values(?,?,?,?,?,?)", id, s.Last, v.Host, v.Bytes, v.Credits, "reserved"); e != nil {
				return e
			}
		}
	}
	for id := range before {
		if _, ok := s.Active[id]; !ok {
			if _, e = tx.Exec("update receipts set status='closed' where id=?", id); e != nil {
				return e
			}
		}
	}
	if _, e = tx.Exec("delete from receipts where at<?", s.Last-48*3600000); e != nil {
		return e
	}
	if _, e = tx.Exec("update ledger set body=? where id=1", library.JSON(s)); e != nil {
		return e
	}
	return tx.Commit()
}
func (l *Ledger) Set(p Limits) error {
	if !p.Valid() {
		return library.Invalid
	}
	return l.change(func(s *state, t time.Time) error { s.Limits = p.Clamp(Default()); return nil })
}
func (l *Ledger) Hold(until time.Time) error {
	return l.change(func(s *state, t time.Time) error { s.Hold = max(s.Hold, until.UnixMilli()); return nil })
}

type Status struct {
	Providers      map[string]Usage `json:"sources,omitempty"`
	Operator       Bound            `json:"operator"`
	Preferences    map[string]Rule  `json:"preferences,omitempty"`
	Automatic      int              `json:"automatic_attempts_left"`
	AutomaticBytes int              `json:"automatic_bytes_left"`
	FileBytes      int              `json:"file_bytes_left"`
	Used           Usage            `json:"used,omitempty"`
	Limits         Limits           `json:"limits,omitempty"`
	Remaining      Limits           `json:"remaining,omitempty"`
	Reset          string           `json:"reset,omitempty"`
	Hosts          map[string]Host  `json:"hosts,omitempty"`
	Hold           int64            `json:"hold,omitempty"`
}

func (l *Ledger) Status() (v Status, e error) {
	e = l.change(func(s *state, t time.Time) error { v = s.status(t); return nil })
	return
}
func (s *state) status(t time.Time) (v Status) {
	u, p := s.Total, s.Operator.clamp(s.Limits)
	v.Used = u
	v.Limits = p
	v.Providers = s.Providers
	v.Preferences = s.Preferences
	v.Operator = s.Operator
	v.Automatic = max(0, min(p.Daily-u.Attempts, p.Daily-48-u.Auto))
	v.AutomaticBytes = max(0, min(p.DailyBytes-u.Bytes, p.DailyBytes-12*MiB-u.AutoBytes))
	v.FileBytes = max(0, min(50*MiB-u.FileBytes, (p.Downloads-u.Files)*p.FileBytes))
	v.Remaining = Limits{p.Attempts, p.Bytes, max(0, p.Daily-u.Attempts), max(0, p.DailyBytes-u.Bytes), max(0, p.Downloads-u.Files), p.FileBytes, max(0, p.Credits-u.Credits)}
	v.Reset = t.Truncate(24 * time.Hour).Add(24 * time.Hour).Format(time.RFC3339)
	v.Hosts = s.Hosts
	v.Hold = s.Hold
	return
}

type Request struct {
	Run, Host, Route                           string
	Start                                      time.Time
	Max                                        Limits
	RouteCap, Bytes, Credits                   int
	Interval                                   time.Duration
	Manual, File, Confirmed, Probe, Free, Feed bool
	ReviewedContact                            bool
}
type Ticket struct {
	ID, Host, Run, Day, Route string
	Bytes, Credits            int
	Auto, File                bool
	Deadline                  int64
	Recovery                  bool `json:",omitempty"`
}
type Block struct {
	Reason string
	Until  int64
}

func (b Block) Error() string  { return b.Reason }
func deny(reason string) error { return Block{reason, 0} }
func (l *Ledger) Reserve(a Request) (v Ticket, e error) {
	e = l.change(func(s *state, t time.Time) error { return s.reserve(a, t, &v) })
	return
}
func (s *state) reserve(a Request, t time.Time, v *Ticket) error {
	if !a.Free || !a.Max.Valid() || a.Run == "" || a.Host == "" || a.Route == "" || a.Bytes <= 0 || a.Credits < 0 || a.Credits > 500 || a.Interval < time.Second || a.Start.IsZero() || a.File && (!a.Confirmed || !a.Manual || a.Probe) {
		return deny("unauthorized")
	}
	now := t.UnixMilli()
	h := s.Hosts[a.Host]
	provider := s.Providers[a.Route]
	// Only a bound contact and an explicit owner choice can select the
	// faster synthetic pool. Both pools still share the same host lease.
	a.Interval = Spacing(a, s.Operator.Routes[a.Route], s.Preferences[a.Route])
	if err := apply(&a, s.Operator.Routes[a.Route], provider); err != nil {
		return err
	}
	if err := apply(&a, s.Preferences[a.Route], provider); err != nil {
		return err
	}
	if h.Last != 0 {
		h.Next = max(h.Next, h.Last+a.Interval.Milliseconds())
	}
	if s.Hold > now {
		return deny("history unresolved")
	}
	if h.Blocked && !a.Probe {
		return deny("route paused")
	}
	if h.Active != "" || len(s.Active) >= 2 {
		return deny("concurrency")
	}
	if h.Pause > now {
		return Block{"cooldown", h.Pause}
	}
	if h.Next > now {
		return Block{"spacing", h.Next}
	}
	r, ok := s.Runs[a.Run]
	if !ok {
		r = Run{Start: a.Start.UnixMilli(), Routes: map[string]int{}}
	}
	if r.Start != a.Start.UnixMilli() || r.Start > now || a.Start.UTC().Format(time.DateOnly) != s.Day {
		return deny("run window")
	}
	duration := 5000
	if a.File {
		duration = int(r.Start + 60000 - now)
		if duration <= 0 {
			return deny("deadline")
		}
	}
	deadline := now + int64(duration)
	if deadline > r.Start+60000 || deadline > t.Truncate(24*time.Hour).Add(24*time.Hour).UnixMilli() {
		return deny("deadline")
	}
	u := s.Total
	p := s.Operator.clamp(s.Limits.Clamp(a.Max))
	pool, cap := Allocation(a.Route, a.Feed)
	if !a.File && r.Routes["pool/"+pool] >= cap {
		return deny("allocated pool")
	}
	if r.Routes[a.Route] >= a.RouteCap {
		return deny("route cap")
	}
	h.expire(now)
	if h.RequestsLeft != nil {
		if *h.RequestsLeft == 0 {
			return Block{"upstream requests exhausted", h.RequestsReset}
		}
		if h.RequestsReset > 0 && h.RequestsReset < deadline {
			return Block{"upstream window boundary", h.RequestsReset}
		}
	}
	if a.Credits > 0 && h.Reset > now && h.Reset < deadline {
		return Block{"upstream credit boundary", h.Reset}
	}
	if a.Credits > 0 && (h.Remaining == nil || *h.Remaining < a.Credits || p.Credits-u.Credits < a.Credits) {
		return deny("included balance")
	}
	if a.File {
		for _, other := range s.Active {
			if other.File {
				return deny("active download")
			}
		}
		if u.Files >= p.Downloads || a.Bytes > p.FileBytes || a.Bytes > 50*MiB-u.FileBytes {
			return deny("file limit")
		}
		provider.Files++
		provider.FileBytes += a.Bytes
		u.Files++
		u.FileBytes += a.Bytes
	} else {
		if a.Probe && r.Used.Attempts > 0 || r.Used.Attempts >= p.Attempts || a.Bytes > p.Bytes-r.Used.Bytes {
			return deny("run limit")
		}
		if u.Attempts >= p.Daily || a.Bytes > p.DailyBytes-u.Bytes {
			return deny("daily limit")
		}
		if !a.Manual {
			if u.Auto >= p.Daily-48 || a.Bytes > p.DailyBytes-12*MiB-u.AutoBytes {
				return deny("protected manual reserve")
			}
			u.Auto++
			u.AutoBytes += a.Bytes
		}
		provider.Attempts++
		provider.Bytes += a.Bytes
		r.Routes["pool/"+pool]++
		u.Attempts++
		u.Bytes += a.Bytes
		r.Used.Attempts++
		r.Used.Bytes += a.Bytes
	}
	if h.RequestsLeft != nil {
		*h.RequestsLeft--
	}
	u.Credits += a.Credits
	if h.Remaining != nil {
		*h.Remaining -= a.Credits
	}
	provider.Credits += a.Credits
	s.Providers[a.Route] = provider
	r.Routes[a.Route]++
	*v = Ticket{library.ID("receipt"), a.Host, a.Run, s.Day, a.Route, a.Bytes, a.Credits, !a.Manual, a.File, deadline, h.Recovering}
	h.Last = now
	h.Next = t.Add(a.Interval).UnixMilli()
	h.Active = v.ID
	s.Total = u
	s.Hosts[a.Host] = h
	s.Runs[a.Run] = r
	s.Active[v.ID] = *v
	return nil
}

type Result struct {
	RequestsLeft  *int
	RequestsReset time.Time
	Throttled     bool
	Bytes         int
	Status        string
	Remaining     *int
	ClearBalance  bool
	ExtraCredits  int
	Reset, Pause  time.Time
	Final         bool
	Probe         bool
}

func (l *Ledger) Settle(id string, x Result) error {
	return l.change(func(s *state, t time.Time) error { return s.settle(id, x) })
}
func (s *state) settle(id string, x Result) error {
	a, ok := s.Active[id]
	if !ok {
		return deny("unknown lease")
	}
	h := s.Hosts[a.Host]
	h.Active = ""
	delete(s.Active, id)
	h.LastStatus = x.Status
	if a.Day == s.Day && x.Bytes >= 0 && x.Bytes <= a.Bytes {
		diff := a.Bytes - x.Bytes
		u := s.Providers[a.Route]
		if a.File {
			u.FileBytes -= diff
		} else {
			u.Bytes -= diff
		}
		s.Providers[a.Route] = u
		if a.File {
			s.Total.FileBytes -= diff
		} else {
			s.Total.Bytes -= diff
			if a.Auto {
				s.Total.AutoBytes -= diff
			}
			if r, ok := s.Runs[a.Run]; ok {
				r.Used.Bytes -= diff
				s.Runs[a.Run] = r
			}
		}
	}
	if x.ExtraCredits > 0 && a.Day == s.Day {
		s.Total.Credits += x.ExtraCredits
		u := s.Providers[a.Route]
		u.Credits += x.ExtraCredits
		s.Providers[a.Route] = u
	}
	if x.ClearBalance {
		h.Remaining = nil
		h.Blocked = true
	} else if x.Remaining != nil && *x.Remaining >= 0 && (h.Remaining == nil || *x.Remaining < *h.Remaining) {
		n := *x.Remaining
		h.Remaining = &n
	}
	if r, ok := s.Runs[a.Run]; ok && a.Day == s.Day {
		if r.Closed == nil {
			r.Closed = map[string]Ticket{}
		}
		if x.Bytes >= 0 && x.Bytes <= a.Bytes {
			a.Bytes = x.Bytes
		}
		if x.ExtraCredits > 0 {
			a.Credits += x.ExtraCredits
		}
		r.Closed[a.ID] = a
		s.Runs[a.Run] = r
	}
	if x.RequestsLeft != nil && *x.RequestsLeft >= 0 {
		if h.RequestsLeft == nil || *x.RequestsLeft < *h.RequestsLeft {
			n := *x.RequestsLeft
			h.RequestsLeft = &n
		}
		if x.RequestsReset.UnixMilli() <= s.Last {
			x.RequestsReset = time.UnixMilli(s.Last).Add(24 * time.Hour)
		}
		h.RequestsReset = max(h.RequestsReset, x.RequestsReset.UnixMilli())
	}
	if x.Throttled || x.Status == "throttled" {
		h.Recovering = true
	} else if x.Status == "ok" || x.Status == "empty" {
		h.Recovering = false
	}
	h.Reset = max(h.Reset, x.Reset.UnixMilli())
	h.Pause = max(h.Pause, x.Pause.UnixMilli())
	switch x.Status {
	case "invalid", "denied":
		h.Blocked = true
	case "ok", "empty", "partial":
		h.Failed = 0
		if x.Probe && x.Status != "partial" && !x.ClearBalance {
			h.Blocked = false
		}
	default:
		if x.Final {
			h.Failed++
			if h.Failed >= 3 {
				h.Blocked = true
			}
		}
	}
	s.Hosts[a.Host] = h
	return nil
}
func Fit(start, now, next time.Time, spacing time.Duration, remaining int) int {
	if next.Before(now) {
		next = now
	}
	end := start.Add(55 * time.Second)
	if next.After(end) || spacing <= 0 {
		return 0
	}
	return max(0, min(remaining, 1+int(end.Sub(next)/spacing)))
}
func (b Status) String() string {
	return fmt.Sprintf("%d attempts, %d bytes until %s", b.Remaining.Daily, b.Remaining.DailyBytes, b.Reset)
}

func (s *state) valid() bool {
	u := s.Total
	return s.Limits.Valid() && s.Operator.Valid() && s.Active != nil && s.Hosts != nil && s.Runs != nil && u.Attempts >= 0 && u.Bytes >= 0 && u.Files >= 0 && u.FileBytes >= 0 && u.Credits >= 0 && u.Auto >= 0 && u.Auto <= u.Attempts && u.AutoBytes >= 0 && u.AutoBytes <= u.Bytes
}

// Ready does not roll windows or write a receipt.
func (l *Ledger) Ready(ctx context.Context) bool {
	var raw []byte
	var s state
	return l.db.QueryRowContext(ctx, "select body from ledger where id=1").Scan(&raw) == nil && json.Unmarshal(raw, &s) == nil && s.valid() && s.Last <= l.Now().UnixMilli()
}
