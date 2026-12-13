package provider

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Grant struct {
	Actor, Project, Library, Run, Generation, Plan string
	Start, Expiry                                  time.Time
	Limits                                         policy.Limits
	Manual, Probe, File                            bool
}
type Response struct {
	Original []byte
	Page     Page
	Coverage library.Coverage
	Receipts []string
}
type flight struct {
	done chan struct{}
	r    Response
}
type Broker struct {
	Ledger    *policy.Ledger
	Now       func() time.Time
	Wait      func(context.Context, time.Duration) error
	Transport http.RoundTripper
	Authorize func(Grant, Template, *http.Request) bool
	mu        sync.Mutex
	flights   map[string]*flight
}

type callerGate struct{}

// WithCallerCheck can only restrict an existing grant. A logout or a scope
// change applies to all later routes, including an unpaced fallback. It does
// not replace source, operation, plan and budget validation by the broker.
func WithCallerCheck(ctx context.Context, check func() bool) context.Context {
	if check == nil {
		check = func() bool { return false }
	}
	if parent, ok := ctx.Value(callerGate{}).(func() bool); ok {
		child := check
		check = func() bool { return parent() && child() }
	}
	return context.WithValue(ctx, callerGate{}, check)
}

func (b *Broker) authorized(ctx context.Context, g Grant, t Template, r *http.Request) bool {
	if check, ok := ctx.Value(callerGate{}).(func() bool); ok && !check() {
		return false
	}
	return ctx.Err() == nil && b.Now().Before(g.Expiry) && eligible(t, b.Now()) && b.Authorize != nil && b.Authorize(g, t, r)
}

// The settings view is advisory. Enforce the same operation policy on
// admission, every dispatch and every response, including joined consumers.
func eligible(t Template, now time.Time) bool {
	d, e := Describe(t.Query.Provider, now)
	if e == nil {
		for _, op := range d.Operations {
			if t.Query.Op == op.Name {
				return op.Fixture && op.State != "local"
			}
		}
	}
	return false
}

func (b *Broker) Call(ctx context.Context, g Grant, t Template) Response {
	fail := Response{Coverage: library.Coverage{Status: "denied", Source: t.Query.Provider, Reason: "unapproved operation", Checkpoint: "unchanged"}}
	if !eligible(t, b.Now()) {
		fail.Coverage.Reason = "unavailable operation or expired policy"
		return fail
	}
	canonical, e := Translate(t.Query)
	if e != nil || library.Digest(t) != library.Digest(canonical) || g.Plan != library.Digest(t) || g.Actor == "" || g.Library == "" || g.Project == "" || g.Generation == "" || g.Start.IsZero() || g.File != t.File || g.Probe && g.File || b.Transport == nil || b.Authorize == nil || !b.Now().Before(g.Expiry) || ctx.Err() != nil {
		return fail
	}
	k := library.Digest(g)
	b.mu.Lock()
	if b.flights == nil {
		b.flights = map[string]*flight{}
	}
	if f := b.flights[k]; f != nil {
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return fail
		case <-f.done:
			if !b.Now().Before(g.Expiry) || !b.authorized(ctx, g, t, nil) {
				return fail
			}
			return f.r
		}
	}
	f := &flight{done: make(chan struct{})}
	b.flights[k] = f
	b.mu.Unlock()
	f.r = b.perform(ctx, g, t)
	b.mu.Lock()
	delete(b.flights, k)
	close(f.done)
	b.mu.Unlock()
	return f.r
}
func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func (b *Broker) perform(ctx context.Context, g Grant, t Template) (out Response) {
	c := &out.Coverage
	c.Source = t.Query.Provider
	c.Request = t.URL()
	c.Operation = t.Query.Op
	c.Connector = Version
	c.Fingerprint = library.Digest(t)
	c.Loss = t.Loss
	c.Cache = "not cached"
	c.Page = t.Query.Page + 1
	c.Started = b.Now().UTC().Format(time.RFC3339Nano)
	defer func() { c.Finished = b.Now().UTC().Format(time.RFC3339Nano); c.Receipts = out.Receipts }()
	c.From = t.Query.From
	c.To = t.Query.To
	c.Status = "unavailable"
	c.Checkpoint = "unchanged"
	tries := 3
	if g.File || g.Probe {
		tries = 1
	}
	pause := b.Wait
	if pause == nil {
		pause = wait
	}
	expiry := g.Start.Add(60 * time.Second)
	if g.Expiry.Before(expiry) {
		expiry = g.Expiry
	}
	for i := 0; i < tries; i++ {
		if i != 0 {
			delay := time.Second*time.Duration(1<<(i-1)) + 137*time.Millisecond
			if b.Now().Add(delay+5*time.Second).After(expiry) || pause(ctx, delay) != nil {
				return
			}
		}
		a := policy.Request{Run: g.Run, Host: t.Host, Route: t.Query.Provider, Start: g.Start, Max: g.Limits, RouteCap: t.Cap, Bytes: t.MaxBytes, Credits: t.Credits, Interval: t.Cadence, Manual: g.Manual, Feed: t.Query.Op == "feed", File: g.File, Confirmed: g.File, Probe: g.Probe, Free: true}
		if g.Probe {
			a.Bytes = min(a.Bytes, 64<<10)
			a.RouteCap = 1
		}
		var v policy.Ticket
		for {
			if ctx.Err() != nil || !b.authorized(ctx, g, t, nil) || !b.Now().Before(expiry) {
				c.Status = "denied"
				c.Reason = "cancelled, expired or permission withdrawn"
				return
			}
			duration := 5 * time.Second
			if t.File {
				duration = time.Millisecond
			}
			if b.Now().Add(duration).After(expiry) {
				c.Status = "partial"
				c.Reason = "deadline"
				return
			}
			var e error
			v, e = b.Ledger.Reserve(a)
			if e == nil {
				break
			}
			var block policy.Block
			if errors.As(e, &block) && block.Reason == "spacing" {
				next := time.UnixMilli(block.Until)
				if next.Add(duration).After(expiry) {
					c.Status = "partial"
					c.Reason = "spacing beyond deadline · next permitted " + next.UTC().Format(time.RFC3339)
					return
				}
				if pause(ctx, next.Sub(b.Now())) != nil {
					c.Status = "partial"
					c.Reason = "cancelled or permission withdrawn"
					return
				}
				continue
			}
			c.Status = "partial"
			c.Reason = "admission"
			if block.Reason != "" {
				c.Reason = block.Reason
			}
			return
		}
		out.Receipts = append(out.Receipts, v.ID)
		duration := min(time.UnixMilli(v.Deadline).Sub(b.Now()), expiry.Sub(b.Now()))
		one, cancel := context.WithTimeout(ctx, duration)
		req, createErr := http.NewRequestWithContext(one, http.MethodGet, t.URL(), nil)
		if createErr != nil || !b.authorized(ctx, g, t, req) || one.Err() != nil {
			cancel()
			b.Ledger.Settle(v.ID, policy.Result{Status: "cancelled"})
			c.Status = "denied"
			return
		}
		c.Attempts++
		c.Credits += v.Credits
		res, err := b.Transport.RoundTrip(req)
		x := policy.Result{Status: "unavailable", Final: i == tries-1, Probe: g.Probe, Bytes: -1}
		retry := err != nil
		if err != nil || res == nil || res.Body == nil {
			// A dispatched attempt with no reliable body length keeps the entire
			// reservation. Display the same conservative debit in the receipt.
			if res != nil && res.Body != nil {
				res.Body.Close()
			}
			c.Bytes += v.Bytes
			c.Reason = "transport failure · reserved bytes retained"
			if !b.authorized(ctx, g, t, nil) || one.Err() != nil && ctx.Err() != nil {
				x.Status = "cancelled"
				retry = false
			}
		} else {
			// Only allowlisted rate information survives. Never log the response or follow Location.
			now := b.Now()
			c.HTTP = res.StatusCode
			priceMismatch := false
			if t.Query.Provider == "openalex" {
				if raw := res.Header.Get("X-RateLimit-Remaining-USD"); raw != "" {
					if n, ok := credits(raw); ok {
						x.Remaining = &n
					} else {
						x.ClearBalance = true
						priceMismatch = true
					}
				}
				if raw := res.Header.Get("X-RateLimit-Cost-USD"); raw != "" {
					n, ok := credits(raw)
					_, fraction, _ := strings.Cut(raw, ".")
					if !ok || n != v.Credits || len(fraction) > 4 && strings.Trim(fraction[4:], "0") != "" {
						priceMismatch = true
						x.ClearBalance = true
					}
					if ok && n > v.Credits {
						x.ExtraCredits = n - v.Credits
						c.Credits += x.ExtraCredits
					}
				}
			}
			if sec, e := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 32); e == nil && sec > 0 {
				x.Reset = now.Add(time.Duration(sec) * time.Second)
			}
			if s := res.Header.Get("X-Rate-Limit-Interval"); s != "" {
				if d, e := time.ParseDuration(s); e == nil && d > t.Cadence {
					x.Pause = now.Add(d)
				}
			}
			if res.Header.Get("X-Concurrency-Limit") == "0" || res.Header.Get("X-Rate-Limit-Limit") == "0" {
				if stop := now.Add(time.Minute); stop.After(x.Pause) {
					x.Pause = stop
				}
			}
			data, e := bounded(res, v.Bytes)
			res.Body.Close()
			now = b.Now()
			x.Bytes = len(data)
			if e != nil {
				x.Bytes = v.Bytes
			}
			c.Bytes += x.Bytes
			switch {
			case !b.authorized(ctx, g, t, nil) || one.Err() != nil || now.After(time.UnixMilli(v.Deadline)):
				x.Status = "cancelled"
				c.Reason = "deadline, policy or consent expired"
			case res.StatusCode == 429:
				x.Status = "throttled"
				if proposed := retryAfter(now, res.Header.Get("Retry-After")); proposed.After(x.Pause) {
					x.Pause = proposed
				}
				if x.Reset.After(x.Pause) {
					x.Pause = x.Reset
				}
				c.Reason = "429 · retry after " + x.Pause.UTC().Format(time.RFC3339)
				x.Final = true
			case priceMismatch:
				x.Status = "invalid"
				c.Reason = "cost or balance differs from approved policy"
			case res.StatusCode == 401 || res.StatusCode == 403:
				x.Status = "denied"
				c.Reason = "authorization"
			case res.StatusCode == 304:
				x.Status = "partial"
				c.Reason = "not modified · retained snapshot required"
			case res.StatusCode >= 500:
				if pause := nextDelay(res.Header, now); pause.After(x.Pause) {
					x.Pause = pause
				}
				retry = true
			case res.StatusCode != 200:
				x.Status = "denied"
				c.Reason = "unexpected status"
			case e != nil:
				x.Status = "invalid"
				c.Reason = "decoded or wire limit"
			default:
				p, err := Parse(t, data)
				if err != nil {
					x.Status = "invalid"
					c.Reason = "schema or rights"
				}
				if err == nil {
					x.Status = p.Status
					c.Reason = p.Warning
					c.Next = p.Next
					c.Observed = len(p.Items)
					c.Total = p.Total
					out.Page = p
					if t.File {
						out.Original = data
					}
					if c.Next != "" {
						c.NextExpiry = b.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339)
					}
					if et := res.Header.Get("ETag"); len(et) > 0 && len(et) <= 128 && !strings.ContainsAny(et, "\r\n") {
						c.Validator = library.Hash([]byte(et))
					}

				}
			}
		}
		cancel()
		if e := b.Ledger.Settle(v.ID, x); e != nil {
			c.Status = "partial"
			c.Reason = "unsettled"
			out.Page = Page{}
			out.Original = nil
			return
		}
		c.Status = x.Status
		if !retry {
			return
		}
	}
	return
}
func retryAfter(now time.Time, s string) time.Time {
	if n, e := strconv.ParseUint(s, 10, 32); e == nil {
		return now.Add(max(time.Second, time.Duration(n)*time.Second))
	}
	if t, e := http.ParseTime(s); e == nil && t.After(now) {
		return t
	}
	return now.Add(61 * time.Second)
}
func credits(s string) (int, bool) {
	a, b, decimal := strings.Cut(s, ".")
	if a == "" || decimal && b == "" || len(s) > 32 {
		return 0, false
	}
	for _, c := range a + b {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	if len(b) > 4 {
		b = b[:4]
	}
	n, e := strconv.ParseUint(a+b+strings.Repeat("0", 4-len(b)), 10, 31)
	return int(n), e == nil
}
func bounded(res *http.Response, n int) ([]byte, error) {
	if res.ContentLength > int64(n) {
		return nil, library.Invalid
	}
	wire, e := io.ReadAll(io.LimitReader(res.Body, int64(n)+1))
	if e != nil || len(wire) > n {
		return nil, library.Invalid
	}
	switch res.Header.Get("Content-Encoding") {
	case "", "identity":
		return wire, nil
	case "gzip":
		z, e := gzip.NewReader(bytes.NewReader(wire))
		if e != nil {
			return nil, library.Invalid
		}
		defer z.Close()
		decoded, e := io.ReadAll(io.LimitReader(z, int64(n)+1))
		if e != nil || len(decoded) > n {
			return nil, library.Invalid
		}
		return decoded, nil
	default:
		return nil, library.Invalid
	}
}
