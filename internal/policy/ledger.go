// Package policy mediates every simulated outbound operation. It has no live transport.
package policy

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/url"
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
	Next, Pause, Reset int64
	Remaining          *int
	Failed             int
	Blocked            bool
	Active             string
}
type Run struct {
	Start  int64
	Used   Usage
	Routes map[string]int
}
type state struct {
	Day    string
	Last   int64
	Hold   int64
	Limits Limits
	Total  Usage
	Hosts  map[string]Host
	Runs   map[string]Run
	Active map[string]Ticket
}
type Ledger struct {
	db  *sql.DB
	Now func() time.Time
}

func Open(root string, now func() time.Time) (*Ledger, error) {
	path := filepath.Join(root, "admission.sqlite")
	u := url.URL{Scheme: "file", Path: path}
	db, e := sql.Open("sqlite3", u.String()+"?_synchronous=FULL&_txlock=immediate&_busy_timeout=5000")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	l := &Ledger{db, now}
	if _, e = db.Exec(`create table if not exists ledger(id integer primary key,body blob);create table if not exists receipts(id text primary key,at integer,host text,bytes integer,units integer,status text)`); e != nil {
		db.Close()
		return nil, e
	}
	initial := state{Limits: Default(), Hosts: map[string]Host{}, Active: map[string]Ticket{}, Runs: map[string]Run{}}
	if _, e = db.Exec("insert or ignore into ledger values(1,?)", library.JSON(initial)); e != nil {
		db.Close()
		return nil, e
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
	t := l.Now().UTC()
	day := t.Format(time.DateOnly)
	if s.Last > t.UnixMilli() {
		return errors.New("clock rollback")
	}
	if day != s.Day {
		s.Day = day
		s.Total = Usage{}
		s.Runs = map[string]Run{}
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
	Used      Usage           `json:"used,omitempty"`
	Limits    Limits          `json:"limits,omitempty"`
	Remaining Limits          `json:"remaining,omitempty"`
	Reset     string          `json:"reset,omitempty"`
	Hosts     map[string]Host `json:"hosts,omitempty"`
	Hold      int64           `json:"hold,omitempty"`
}

func (l *Ledger) Status() (v Status, e error) {
	e = l.change(func(s *state, t time.Time) error {
		u, p := s.Total, s.Limits
		v = Status{u, p, Limits{p.Attempts, p.Bytes, max(0, p.Daily-u.Attempts), max(0, p.DailyBytes-u.Bytes), max(0, p.Downloads-u.Files), p.FileBytes, max(0, p.Credits-u.Credits)}, t.Truncate(24 * time.Hour).Add(24 * time.Hour).Format(time.RFC3339), s.Hosts, s.Hold}
		return nil
	})
	return
}

type Request struct {
	Run, Host, Route                     string
	Start                                time.Time
	Max                                  Limits
	RouteCap, Bytes, Credits             int
	Interval                             time.Duration
	Manual, File, Confirmed, Probe, Free bool
}
type Ticket struct {
	ID, Host, Run, Day string
	Bytes, Credits     int
	Auto, File         bool
	Deadline           int64
}
type Block struct {
	Reason string
	Until  int64
}

func (b Block) Error() string  { return b.Reason }
func deny(reason string) error { return Block{reason, 0} }
func (l *Ledger) Reserve(a Request) (v Ticket, e error) {
	if !a.Free || !a.Max.Valid() || a.Run == "" || a.Host == "" || a.Route == "" || a.Bytes <= 0 || a.Credits < 0 || a.Credits > 500 || a.Interval < time.Second || a.Start.IsZero() || a.File && (!a.Confirmed || !a.Manual || a.Probe) {
		return v, deny("unauthorized")
	}
	e = l.change(func(s *state, t time.Time) error {
		now := t.UnixMilli()
		h := s.Hosts[a.Host]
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
		p := s.Limits.Clamp(a.Max).Clamp(Default())
		if r.Routes[a.Route] >= a.RouteCap {
			return deny("route cap")
		}
		if h.Remaining != nil && h.Reset != 0 && h.Reset <= now {
			h.Remaining = nil
			h.Reset = 0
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
			u.Attempts++
			u.Bytes += a.Bytes
			r.Used.Attempts++
			r.Used.Bytes += a.Bytes
		}
		u.Credits += a.Credits
		if h.Remaining != nil {
			*h.Remaining -= a.Credits
		}
		r.Routes[a.Route]++
		v = Ticket{library.ID("receipt"), a.Host, a.Run, s.Day, a.Bytes, a.Credits, !a.Manual, a.File, deadline}
		h.Next = t.Add(a.Interval).UnixMilli()
		h.Active = v.ID
		s.Total = u
		s.Hosts[a.Host] = h
		s.Runs[a.Run] = r
		s.Active[v.ID] = v
		return nil
	})
	return
}

type Result struct {
	Bytes        int
	Status       string
	Remaining    *int
	Reset, Pause time.Time
	Final        bool
	Probe        bool
}

func (l *Ledger) Settle(id string, x Result) error {
	return l.change(func(s *state, t time.Time) error {
		a, ok := s.Active[id]
		if !ok {
			return deny("unknown lease")
		}
		h := s.Hosts[a.Host]
		h.Active = ""
		delete(s.Active, id)
		if a.Day == s.Day && x.Bytes >= 0 && x.Bytes <= a.Bytes {
			diff := a.Bytes - x.Bytes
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
		if x.Remaining != nil && *x.Remaining >= 0 && (h.Remaining == nil || *x.Remaining < *h.Remaining) {
			n := *x.Remaining
			h.Remaining = &n
		}
		h.Reset = max(h.Reset, x.Reset.UnixMilli())
		h.Pause = max(h.Pause, x.Pause.UnixMilli())
		switch x.Status {
		case "invalid", "denied":
			h.Blocked = true
		case "ok", "empty", "partial":
			h.Failed = 0
			if x.Probe {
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
	})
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
