// SPDX-License-Identifier: Apache-2.0
package policy

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Forecast is an upper bound if this route runs alone. Competing routes
// share the installation totals. The ledger performs a new check at dispatch.
type Forecast struct {
	Pool     string `json:"pool"`
	Cap      int    `json:"pool_cap"`
	Spacing  int    `json:"spacing_ms"`
	Bytes    int    `json:"response_bytes"`
	Starts   int    `json:"starts"`
	Earliest string `json:"earliest,omitempty"`
	Last     string `json:"last,omitempty"`
	Stop     string `json:"stop"`
}

// Quote evaluates the exact admission and settlement functions against
// independent copies of one ledger snapshot. No lease or receipt is issued.
// Simulated zero-byte responses give the most optimistic time/attempt cap.
func (l *Ledger) Quote(requests []Request) (status Status, forecasts []Forecast, err error) {
	if len(requests) > 128 {
		return status, nil, library.Invalid
	}
	err = l.change(func(s *state, t time.Time) error {
		status = s.status(t)
		encoded := library.JSON(s)
		for _, a := range requests {
			var trial state
			if json.Unmarshal(encoded, &trial) != nil {
				return library.Damaged
			}
			forecasts = append(forecasts, trial.forecast(t, a))
		}
		return nil
	})
	return
}
func (s *state) forecast(t time.Time, a Request) (v Forecast) {
	a.Start = t
	a.Run = library.ID("estimate")
	v.Pool, v.Cap = Allocation(a.Route, a.Feed)
	if a.File {
		v.Pool, v.Cap = "confirmed file", 1
	}
	v.Spacing = int(Spacing(a, s.Operator.Routes[a.Route], s.Preferences[a.Route]).Milliseconds())
	v.Bytes = a.Bytes
	for _, rule := range []Rule{s.Operator.Routes[a.Route], s.Preferences[a.Route]} {
		if rule.Bytes > 0 {
			v.Bytes = min(v.Bytes, rule.Bytes)
		}
	}
	for v.Starts < 48 {
		var ticket Ticket
		if err := s.reserve(a, t, &ticket); err != nil {
			var block Block
			if !errors.As(err, &block) {
				v.Stop = "history unavailable"
				return
			}
			if block.Until > 0 && v.Starts == 0 {
				v.Earliest = time.UnixMilli(block.Until).UTC().Format(time.RFC3339Nano)
			}
			if block.Reason == "spacing" && block.Until > t.UnixMilli() {
				t = time.UnixMilli(block.Until).UTC()
				if t.Format(time.DateOnly) != s.Day {
					v.Stop = "UTC day boundary"
					return
				}
				continue
			}
			v.Stop = block.Reason
			return
		}
		v.Starts++
		v.Bytes = ticket.Bytes
		v.Last = t.Format(time.RFC3339Nano)
		if v.Starts == 1 {
			v.Earliest = v.Last
		}
		if a.File || a.Probe {
			v.Stop = "single confirmation"
			return
		}
		if s.settle(ticket.ID, Result{Status: "ok"}) != nil {
			v.Stop = "history unavailable"
			return
		}
	}
	v.Stop = "run limit"
	return
}
