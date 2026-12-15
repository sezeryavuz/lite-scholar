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
	"time"
)

type Grant struct {
	expectedHash, approvedObject                   string
	feed                                           library.FeedStamp
	releaseModified                                time.Time
	Rights, Freshness                              string
	Actor, Project, Library, Run, Generation, Plan string
	Start, Expiry                                  time.Time
	Limits                                         policy.Limits
	Manual, Probe, File, ReviewedContact           bool
}
type Response struct {
	HasBalance bool
	// A local hit carries the original capture time and cannot attest to a new status check.
	CacheCapture string
	Original     []byte
	Page         Page
	Coverage     library.Coverage
	Receipts     []string
}
type Broker struct {
	Ledger       *policy.Ledger
	Now          func() time.Time
	Wait         func(context.Context, time.Duration) error
	Transport    http.RoundTripper
	Authorize    func(Grant, Template, *http.Request) bool
	contextLimit int
	local        Flights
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
	if e != nil || library.Digest(t) != library.Digest(canonical) || g.Plan != library.Digest(t) || g.Actor == "" || g.Library == "" || g.Project == "" || g.Generation == "" || g.Start.IsZero() || g.File != t.File || !g.allowsFile(t) || g.Probe && g.File || g.ReviewedContact && t.Query.Provider != "crossref_polite" || b.Transport == nil || b.Authorize == nil || !b.Now().Before(g.Expiry) || ctx.Err() != nil {
		return fail
	}
	v := b.request(ctx, g, t, fail)
	if g.Probe {
		// A reachability test may encounter private echoes in otherwise
		// valid fields. Expose only the outcome and the local charges.
		c := v.Coverage
		return Response{Receipts: v.Receipts, Coverage: library.Coverage{Status: c.Status, Source: t.Query.Provider, Operation: t.Query.Op, Attempts: c.Attempts, Credits: c.Credits, Bytes: c.Bytes, HTTP: c.HTTP, Checkpoint: "unchanged", Cache: "not cached", Receipts: v.Receipts}}
	}
	return v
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
func (b *Broker) perform(ctx context.Context, g Grant, t Template, cached cachePlan) (out Response) {
	c := &out.Coverage
	c.Source = t.Query.Provider
	c.Request = t.URL()
	if _, live := b.Transport.(dispatch); live && scholarly(t.Query.Provider) {
		// Keep the exact reviewed plan privately. Coverage needs only its fingerprint.
		c.Request = ""
	}
	c.Operation = t.Query.Op
	c.Connector = Version
	c.Fingerprint = library.Digest(t)
	c.Loss = t.Loss
	c.Cache = "not cached"
	if cached.stale {
		c.Cache = "expired or invalid · new request required"
	}
	if cached.validator != "" {
		c.Cache = "previous page unverified" + cached.age(b.Now())
	}
	c.Page = t.Query.Page + 1
	c.Started = b.Now().UTC().Format(time.RFC3339Nano)
	defer func() { c.Finished = b.Now().UTC().Format(time.RFC3339Nano); c.Receipts = out.Receipts }()
	c.From = t.Query.From
	c.To = t.Query.To
	c.Status = "unavailable"
	c.Checkpoint = "unchanged"
	tries := 3
	if _, connected := b.Transport.(dispatch); connected || g.File || g.Probe || t.Query.Op == "feed" {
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
			delay := time.Second*time.Duration(1<<(i-1)) + stagger(b.Now(), i)
			if b.Now().Add(delay+5*time.Second).After(expiry) || pause(ctx, delay) != nil {
				return
			}
		}
		a := t.Admission(g)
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
		if v.Recovery {
			tries = i + 1
		}
		out.Receipts = append(out.Receipts, v.ID)
		duration := min(time.UnixMilli(v.Deadline).Sub(b.Now()), expiry.Sub(b.Now()))
		one, cancel := context.WithTimeout(ctx, duration)
		req, createErr := http.NewRequestWithContext(one, http.MethodGet, t.URL(), nil)
		if createErr == nil {
			defer func() { clear(req.Header) }()
		}
		if createErr != nil || !b.authorized(ctx, g, t, req) || !validDestination(req, t, g) || one.Err() != nil {
			cancel()
			b.Ledger.Settle(v.ID, policy.Result{Status: "cancelled"})
			c.Status = "denied"
			return
		}
		if t.Query.Provider == "github" {
			publicProjectHeaders(req)
			if t.Query.Op == "releases" && t.Query.Page == 0 && !g.releaseModified.IsZero() && !g.releaseModified.After(b.Now()) {
				req.Header.Set("If-Modified-Since", g.releaseModified.UTC().Format(http.TimeFormat))
			}
		}
		if t.Query.Op == "feed" && !g.Probe && req.Header.Get("Agent") == "" && req.Header.Get("Authorization") == "" {
			for k, v := range conditionHeaders(g.feed, b.Now()) {
				req.Header.Set(k, v[0])
			}
		}
		conditional := cached.valid(b.Now()) && req.Header.Get("Authorization") == "" && req.Header.Get("Agent") == ""
		if conditional {
			req.Header.Set("If-None-Match", cached.validator)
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
			if failure, ok := err.(wireIssue); ok {
				c.Reason = "transport · " + failure.Error() + " · reserved bytes retained"
			}
			if !b.authorized(ctx, g, t, nil) || one.Err() != nil && ctx.Err() != nil {
				x.Status = "cancelled"
				retry = false
			}
		} else {
			// Only allowlisted rate information survives. Never log the response or follow Location.
			now := b.Now()
			c.HTTP = res.StatusCode
			policyMismatch := false
			if t.Query.Provider == "openalex" {
				policyMismatch = !openAlexUnits(res.Header, v.Credits, &x, now)
				c.Credits += x.ExtraCredits
				out.HasBalance = !policyMismatch && x.Remaining != nil && *x.Remaining > 0
			}
			if t.Query.Provider == "github" {
				policyMismatch = !gitHubWindow(res.Header, now, &x)
			} else if reset, ok := singleHeader(res.Header, "X-RateLimit-Reset"); !ok || reset != "" {
				sec, e := strconv.ParseUint(reset, 10, 32)
				if e != nil || !ok || sec == 0 {
					policyMismatch = true
					x.ClearBalance = true
				} else {
					x.Reset = now.Add(time.Duration(sec) * time.Second)
				}
			}
			if t.Query.Provider == "crossref" || t.Query.Provider == "crossref_polite" {
				if !crossrefWindow(res.Header, now, &x) {
					policyMismatch = true
				}
			} else {
				if s := res.Header.Get("X-Rate-Limit-Interval"); s != "" {
					if d, e := time.ParseDuration(s); e == nil && d > t.Cadence {
						x.Pause = later(x.Pause, now.Add(d))
					}
				}
				if res.Header.Get("X-Concurrency-Limit") == "0" || res.Header.Get("X-Rate-Limit-Limit") == "0" {
					if stop := now.Add(time.Minute); stop.After(x.Pause) {
						x.Pause = stop
					}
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
			if t.Query.Provider == "stack" && e == nil && (res.StatusCode == 200 || bytes.HasPrefix(bytes.TrimSpace(data), []byte("{"))) {
				if !stackWindow(data, now, &x) || res.StatusCode == 200 && x.RequestsLeft == nil {
					policyMismatch = true
				}
			}
			// A late throttle still binds later callers, even if this one
			// was cancelled while the response arrived.
			if res.StatusCode == 429 || t.Query.Provider == "github" && res.StatusCode == 403 && (res.Header.Get("Retry-After") != "" || x.RequestsLeft != nil && *x.RequestsLeft == 0) {
				x.Throttled = true
				x.Final = true
				x.Pause = later(later(x.Pause, x.Reset), retryAfter(now, res.Header.Get("Retry-After")))
			}
			switch {
			case !b.authorized(ctx, g, t, nil) || one.Err() != nil || now.After(time.UnixMilli(v.Deadline)):
				x.Status = "cancelled"
				c.Reason = "deadline, policy or consent expired"
			case x.Throttled:
				x.Status = "throttled"
				c.Reason = strconv.Itoa(res.StatusCode) + " · retry after " + x.Pause.UTC().Format(time.RFC3339Nano)
			case policyMismatch:
				x.Status = "invalid"
				c.Reason = "cost, balance or rate information differs from approved policy"
			case res.StatusCode == 401 || res.StatusCode == 403:
				x.Status = "denied"
				c.Reason = "authorization"
			case res.StatusCode == 304:
				x.Status = "partial"
				c.Reason = "not modified · retained snapshot required"
				if t.Query.Op == "feed" && e == nil && len(data) == 0 && verifiedUnchanged(t, g.feed, req, res.Header, now) {
					c.Feed = copyValue(&g.feed)
					c.Validator = feedValidator(t, g.feed)
				} else if req.Header.Get("If-Modified-Since") != "" && e == nil && len(data) == 0 {
					c.Validator = releaseValidator(t, res.Header, now)
				}
				if conditional && e == nil && len(data) == 0 && b.Ledger.CachedView(a, cached.bytes) == nil && cached.revalidated(res.Header, now) {
					out.Page = cached.view
					x.Status = out.Page.Status
					c.Observed = len(out.Page.Items)
					c.Total = out.Page.Total
					c.Validator = library.Hash([]byte(cached.validator))
					c.Cache = "revalidated" + cached.age(now)
					c.Reason = ""
				}
			case res.StatusCode >= 500:
				if pause := nextDelay(res.Header, now); pause.After(x.Pause) {
					x.Pause = pause
				}
				retry = true
				c.Reason = "HTTP · provider unavailable"
			case res.StatusCode != 200:
				x.Status = "denied"
				c.Reason = "unexpected status"
			case e != nil:
				x.Status = "invalid"
				c.Reason = "decoded or wire limit"
			default:
				parseTemplate := t
				_, parseTemplate.connected = b.Transport.(dispatch)
				p, err := g.parseVerified(parseTemplate, data)
				if wire, ok := b.Transport.(dispatch); ok && wire.reflects(data, p) {
					err = library.Denied
				}
				if err != nil {
					x.Status = "invalid"
					c.Reason = "schema or rights"
					if parseTemplate.connected && scholarly(t.Query.Provider) {
						c.Reason = scholarlyReason(parseTemplate, err)
						if v, ok := err.(*scholarlyIssue); ok {
							c.Total = v.total
							c.Observed, c.Skipped = v.rejected, v.rejected
						}
						if errors.Is(err, library.Denied) {
							x.Status = "denied"
						}
					}
				}
				if err == nil {
					x.Status = p.Status
					c.Reason = p.Warning
					c.Next = p.Next
					c.Observed = len(p.Items) + p.Omitted
					c.Skipped = p.Omitted
					if t.Query.Provider == "oai_demo" {
						instituteReceipt(t, c, p.Items)
					}
					if t.Query.Op == "feed" {
						feedReceipt(c, parseTemplate, p.Items)
					}
					if t.Query.Provider == "pubmed" && t.Query.Op == "search" {
						c.Translated = p.Translation
						for _, row := range p.Items {
							c.Selection = append(c.Selection, row.ID)
						}
					}
					c.Total = p.Total
					out.Page = p
					if t.File {
						out.Original = data
					}
					if c.Next != "" {
						validUntil := b.Now().Add(5 * time.Minute)
						if p.Expires != "" {
							until, e := time.Parse(time.RFC3339, p.Expires)
							if e != nil || !until.After(b.Now()) {
								x.Status, c.Reason = "partial", "resumption token expired · restart the date window"
								c.Next = ""
								out.Page.Next = ""
							} else if until.Before(validUntil) {
								validUntil = until
							}
						}
						if c.Next != "" {
							c.NextExpiry = validUntil.UTC().Format(time.RFC3339)
						}
					}
					if t.Query.Provider == "github" && t.Query.Op == "releases" {
						c.Validator = releaseValidator(t, res.Header, now)
					} else if t.Query.Op == "feed" {
						if (x.Status == "ok" || x.Status == "empty") && !stampFeedResponse(c, res.Header, data, now, g.feed) {
							x.Status, c.Reason = "invalid", "same strong feed validator with different body"
							c.FeedKeys = nil
							c.Observed, c.Skipped = 0, 0
							out.Page = Page{}
						}
					} else if et := res.Header.Get("ETag"); len(et) > 0 && len(et) <= 128 && !strings.ContainsAny(et, "\r\n") {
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
		if cached.cache != nil && res != nil {
			if res.StatusCode == 200 && err == nil && req.Header.Get("Authorization") == "" && req.Header.Get("Agent") == "" && (x.Status == "ok" || x.Status == "empty") && b.authorized(ctx, g, t, nil) {
				if cached.save(out.Page, res.Header, b.Now()) {
					c.Cache = "stored · age 0s"
				} else {
					c.Cache = "not cached"
				}
			} else if res.StatusCode == 401 || res.StatusCode == 403 || x.Status == "invalid" || res.StatusCode == 200 || res.StatusCode == 304 && x.Status == "partial" || strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store") {
				cached.forget()
				c.Cache = "not cached"
			}
		}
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
	return now.Add(time.Minute + stagger(now, 0))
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

// Recheck the complete target after resolving a handle. The fixture gate
// permits no credentials except the two explicitly bound probe headers.
func validDestination(r *http.Request, t Template, g Grant) bool {
	if r == nil || r.URL == nil || r.URL.Opaque != "" || r.URL.User != nil || r.URL.Host != t.Host || r.URL.String() != t.URL() || r.URL.Scheme != "https" || r.Host != t.Host || r.Method != http.MethodGet || r.Body != nil || r.GetBody != nil || r.ContentLength != 0 || r.RequestURI != "" || len(r.Trailer) != 0 || len(r.TransferEncoding) != 0 {
		return false
	}
	if len(r.Header) == 0 {
		return !g.ReviewedContact
	}
	if !g.Probe || t.Query.Op != "resolve" || len(r.Header) != 1 {
		return false
	}
	var name string
	switch t.Query.Provider {
	case "crossref_polite":
		if !g.ReviewedContact {
			return false
		}
		name = "Agent"
	case "openalex":
		name = "Authorization"
	default:
		return false
	}
	vals := r.Header.Values(name)
	if len(vals) != 1 {
		return false
	}
	value := vals[0]
	// Parse the single authentication scheme separately. Both fixture
	// headers then have the same marker and payload constraints.
	if name == "Authorization" {
		scheme, body, ok := strings.Cut(value, " ")
		if !ok || scheme != "Bearer" {
			return false
		}
		value = body
	}
	payload, ok := strings.CutPrefix(value, "fixture-")
	return ok && len(payload) >= 8 && len(payload) <= 92 && strings.IndexFunc(payload, func(c rune) bool { return c < 33 || c > 126 }) == -1
}
