// SPDX-License-Identifier: Apache-2.0
package policy

import "time"

// Share checks a completed physical transfer against another authorized
// consumer's limits. Resolve charged sizes from this ledger, never from
// the consumer. Only the initiating transfer changes installation totals.
// Each participating run counts the work against its own route and pool.
func (l *Ledger) Share(a Request, sender string, receipts []string) error {
	if len(receipts) < 1 || len(receipts) > 3 || sender == "" || a.Run == "" || !a.Free || a.Bytes <= 0 || a.Credits < 0 || !a.Max.Valid() || a.RouteCap < 1 || a.Probe || a.File && (!a.Confirmed || !a.Manual || len(receipts) != 1) {
		return deny("unauthorized join")
	}
	return l.change(func(s *state, t time.Time) error {
		now := t.UnixMilli()
		origin, ok := s.Runs[sender]
		if !ok || s.Hold > now || a.Start.After(t) || !t.Before(a.Start.Add(time.Minute)) || a.Start.UTC().Format(time.DateOnly) != s.Day {
			return deny("run window")
		}
		r, ok := s.Runs[a.Run]
		if !ok {
			if len(s.Runs) >= 512 {
				return deny("run capacity")
			}
			r = Run{Start: a.Start.UnixMilli(), Routes: map[string]int{}}
		}
		if r.Start != a.Start.UnixMilli() || r.Routes == nil {
			return deny("run window")
		}
		// The initiating transfer already consumed one or more provider
		// requests. At the exact daily ceiling their own views still fit.
		u := s.Providers[a.Route]
		for _, rule := range []Rule{s.Operator.Routes[a.Route], s.Preferences[a.Route]} {
			if rule.Disabled {
				return deny("source disabled")
			}
			if rule.Daily > 0 && u.Attempts+u.Files > rule.Daily {
				return deny("provider day")
			}
			if rule.PerRun > 0 {
				a.RouteCap = min(a.RouteCap, rule.PerRun)
			}
			if rule.Bytes > 0 {
				a.Bytes = min(a.Bytes, rule.Bytes)
			}
		}
		p := s.Operator.clamp(s.Limits.Clamp(a.Max))
		pool, cap := Allocation(a.Route, a.Feed)
		if r.Viewed == nil {
			r.Viewed = map[string]bool{}
		}
		seen := map[string]bool{}
		for _, id := range receipts {
			ticket, ok := origin.Closed[id]
			if !ok || seen[id] || ticket.ID != id || ticket.Run != sender || ticket.Day != s.Day || ticket.Route != a.Route || ticket.Host != a.Host || ticket.File != a.File || ticket.Auto == a.Manual || ticket.Credits != a.Credits || ticket.Bytes < 0 || ticket.Bytes > a.Bytes {
				return deny("receipt mismatch")
			}
			seen[id] = true
			if a.File {
				if s.Total.Files > p.Downloads || ticket.Bytes > p.FileBytes {
					return deny("file limit")
				}
			} else {
				if s.Total.Attempts > p.Daily || s.Total.Bytes > p.DailyBytes || s.Total.Credits > p.Credits {
					return deny("daily limit")
				}
				if !a.Manual && (s.Total.Auto > p.Daily-48 || s.Total.AutoBytes > p.DailyBytes-12*MiB) {
					return deny("protected manual reserve")
				}
			}
			if sender != a.Run && !r.Viewed[id] {
				r.Viewed[id] = true
				if !a.File {
					r.Used.Attempts++
					r.Used.Bytes += ticket.Bytes
					r.Routes["pool/"+pool]++
				}
				r.Routes[a.Route]++
			}
			if !a.File && (r.Used.Attempts > p.Attempts || r.Used.Bytes > p.Bytes || r.Routes["pool/"+pool] > cap) {
				return deny("run limit")
			}
			if r.Routes[a.Route] > a.RouteCap {
				return deny("route cap")
			}
		}
		s.Runs[a.Run] = r
		return nil
	})
}

// CachedView checks processing rights and per-view byte ceilings. There is no
// provider request to charge. A disabled operation cannot serve cached data.
func (l *Ledger) CachedView(a Request, bytes int) error {
	if a.File || a.Probe || !a.Free || a.Run == "" || !a.Max.Valid() || bytes <= 0 {
		return deny("unavailable view")
	}
	return l.change(func(s *state, t time.Time) error {
		if s.Hosts[a.Host].Blocked || a.Start.After(t) || !t.Before(a.Start.Add(time.Minute)) {
			return deny("run window")
		}
		p := s.Operator.clamp(s.Limits.Clamp(a.Max))
		r := s.Runs[a.Run]
		if r.Start != 0 && r.Start != a.Start.UnixMilli() {
			return deny("run window")
		}
		if bytes > min(a.Bytes, p.Bytes-r.Used.Bytes) {
			return deny("view size")
		}
		for _, rule := range []Rule{s.Operator.Routes[a.Route], s.Preferences[a.Route]} {
			if rule.Disabled || rule.Bytes > 0 && bytes > rule.Bytes {
				return deny("disallowed view")
			}
		}
		return nil
	})
}
