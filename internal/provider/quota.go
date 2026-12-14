// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"crypto/sha256"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Derive bounded variation from the observation time. Virtual-clock replays
// with the same time have the same schedule. Never subtract provider waits.
func stagger(now time.Time, attempt int) time.Duration {
	b := sha256.Sum256(library.JSON([]int64{now.UnixNano(), int64(attempt)}))
	return time.Duration(1+int(b[0])%250) * time.Millisecond
}
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func singleHeader(h http.Header, name string) (string, bool) {
	vals := h.Values(name)
	if len(vals) == 0 {
		return "", true
	}
	return vals[0], len(vals) == 1 && vals[0] != ""
}

// The anonymous credit pool is separate from payable balances. If a service
// supplies two representations of an amount both must be valid and agree.
func openAlexUnits(h http.Header, approved int, x *policy.Result, now time.Time) bool {
	valid := true
	for _, kind := range []string{"Remaining", "Cost"} {
		field := "X-RateLimit-" + kind
		usd, ok := singleHeader(h, field+"-USD")
		if !ok {
			valid = false
		}
		if kind == "Cost" {
			field = "X-RateLimit-Credits-Used"
		}
		units, ok := singleHeader(h, field)
		if !ok {
			valid = false
		}
		value := -1
		if usd != "" {
			n, parsed := credits(usd)
			_, fraction, _ := strings.Cut(usd, ".")
			if !parsed || kind == "Cost" && len(fraction) > 4 && strings.Trim(fraction[4:], "0") != "" {
				valid = false
			}
			if parsed {
				value = n
			}
		}
		if units != "" {
			n, parsed := countValue(units)
			if !parsed || n > 1<<30 || value >= 0 && value != n {
				valid = false
			}
			if parsed && n <= 1<<30 {
				value = max(value, n)
			}
		}
		if value < 0 {
			continue
		}
		if kind == "Cost" {
			if value != approved {
				valid = false
			}
			x.ExtraCredits = max(0, value-approved)
		} else {
			x.Remaining = &value
			// Without a shorter observed window, recheck the balance at UTC midnight.
			x.Reset = now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
		}
	}
	if raw, ok := singleHeader(h, "X-RateLimit-Prepaid-Remaining-USD"); !ok || raw != "" && strings.Trim(raw, "0.") != "" {
		valid = false
	} else if raw != "" {
		if _, ok := credits(raw); !ok {
			valid = false
		}
	}
	if !valid {
		x.ClearBalance = true
	}
	return valid
}

func gitHubWindow(h http.Header, now time.Time, x *policy.Result) bool {
	raw, ok := singleHeader(h, "X-RateLimit-Remaining")
	if !ok {
		return false
	}
	expiry, ok := singleHeader(h, "X-RateLimit-Reset")
	if !ok {
		return false
	}
	if raw == "" && expiry == "" {
		return true
	}
	left, ok := countValue(raw)
	if !ok {
		return false
	}
	reset := now.Add(24 * time.Hour)
	if expiry != "" {
		n, err := strconv.ParseInt(expiry, 10, 64)
		if err != nil || n <= now.Unix() || n > now.Add(48*time.Hour).Unix() {
			return false
		}
		reset = time.Unix(n, 0).UTC()
	}
	x.RequestsLeft = &left
	x.RequestsReset = reset
	if left == 0 {
		x.Pause = later(x.Pause, reset)
	}
	return true
}

// Stack Exchange returns method backoff and shared quota in the response
// envelope, including some errors. A conservative day protects an anonymous
// client when an authoritative reset time is unavailable.
func stackWindow(data []byte, now time.Time, x *policy.Result) bool {
	var body any
	if !library.ValidJSONEscapes(data) || !library.JSONWithin(data, 2_000_000) || library.Decode(data, &body) != nil || dict(body) == nil {
		return false
	}
	m := dict(body)
	if value, present := m["backoff"]; present {
		sec, ok := stackNumber(value)
		if !ok || sec > 1<<31 {
			return false
		}
		x.Pause = later(x.Pause, now.Add(time.Duration(sec)*time.Second))
	}
	if value, present := m["quota_remaining"]; present {
		left, ok := stackNumber(value)
		if !ok {
			return false
		}
		if cap, present := m["quota_max"]; present {
			n, valid := stackNumber(cap)
			if !valid || left > n {
				return false
			}
		}
		left = min(left, 300)
		x.RequestsLeft = &left
		x.RequestsReset = now.Add(24 * time.Hour)
		if left == 0 {
			x.Pause = later(x.Pause, x.RequestsReset)
		}
	}
	return true
}

// Crossref returns a request count per interval. A contact preference
// can allow starts less than a second apart. Apply the observed cadence
// to the shared host as well, rounding waits up to whole milliseconds.
func crossrefWindow(h http.Header, now time.Time, x *policy.Result) bool {
	interval, ok := singleHeader(h, "X-Rate-Limit-Interval")
	if !ok {
		return false
	}
	count, ok := singleHeader(h, "X-Rate-Limit-Limit")
	if !ok {
		return false
	}
	concurrent, ok := singleHeader(h, "X-Concurrency-Limit")
	if !ok {
		return false
	}
	if concurrent != "" {
		n, valid := countValue(concurrent)
		if !valid {
			return false
		}
		if n == 0 {
			x.Pause = later(x.Pause, now.Add(time.Minute))
		}
	}
	if interval == "" && count == "" {
		return true
	}
	window := time.Second
	if interval != "" {
		d, e := time.ParseDuration(interval)
		if e != nil || d <= 0 {
			return false
		}
		window = d
	}
	starts := 1
	if count != "" {
		starts, ok = countValue(count)
		if !ok {
			return false
		}
		if starts == 0 {
			x.Pause = later(x.Pause, now.Add(max(time.Minute, window)))
			return true
		}
	}
	// Preserve the existing full pause for a longer provider interval.
	if window > time.Second {
		x.Pause = later(x.Pause, now.Add(window))
		return true
	}
	perStart := 1 + (window.Nanoseconds()-1)/int64(starts)
	milliseconds := 1 + (perStart-1)/int64(time.Millisecond)
	x.Pause = later(x.Pause, now.Add(time.Duration(milliseconds)*time.Millisecond))
	return true
}
