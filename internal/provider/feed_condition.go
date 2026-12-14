// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Validators identify a single authorized sample. Retain checksums and a
// normalized timestamp only. Never save an opaque tag or replay a provider
// supplied string as a request header.
var feedHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func fixtureTag(sum string) string { return `"ls-feed-` + sum + `"` }

func feedHeaders(h http.Header, now time.Time) (library.FeedStamp, bool) {
	var out library.FeedStamp
	if len(h.Values("Vary")) > 0 || len(h.Values("Set-Cookie")) > 0 {
		return out, false
	}
	cc := strings.ToLower(strings.Join(h.Values("Cache-Control"), ","))
	if strings.Contains(cc, "private") || strings.Contains(cc, "no-store") {
		return out, false
	}
	tag, ok := singleHeader(h, "ETag")
	if !ok {
		return out, false
	}
	date, ok := singleHeader(h, "Last-Modified")
	if !ok || tag == "" && date == "" {
		return out, false
	}
	if tag != "" {
		// Only strong quoted ASCII tags are eligible. An unrecognized shape
		// cannot supply conditional authority.
		if len(tag) < 3 || len(tag) > 128 || tag[0] != '"' || tag[len(tag)-1] != '"' || strings.IndexFunc(tag[1:len(tag)-1], func(c rune) bool { return c < 33 || c > 126 || c == '"' || c == '\\' }) >= 0 {
			return out, false
		}
		out.Tag = library.Hash([]byte(tag))
	}
	if date != "" {
		at, e := time.Parse(http.TimeFormat, date)
		if e != nil || at.After(now) || at.Format(http.TimeFormat) != date {
			return out, false
		}
		out.Modified = at.UTC().Format(time.RFC3339)
	}
	return out, true
}

func conditionHeaders(stamp library.FeedStamp, now time.Time) http.Header {
	head := http.Header{}
	if !feedHash.MatchString(stamp.Body) {
		return head
	}
	if stamp.Tag == library.Hash([]byte(fixtureTag(stamp.Body))) {
		head.Set("If-None-Match", fixtureTag(stamp.Body))
	}
	if stamp.Modified != "" {
		at, e := time.Parse(time.RFC3339, stamp.Modified)
		if e != nil || at.After(now) || stamp.Modified != at.UTC().Format(time.RFC3339) {
			return http.Header{}
		}
		head.Set("If-Modified-Since", at.UTC().Format(http.TimeFormat))
	}
	return head
}
func feedValidator(t Template, stamp library.FeedStamp) string {
	return library.Digest([]any{"feed-check/1", library.Digest(t), stamp})
}

// A 304 has no body of its own. Bind the response to the request, the
// publisher's validators, the prior byte digest and the whole authorized
// projection. No match means a coverage gap, never a fresh empty result.
func stampFeedResponse(c *library.Coverage, h http.Header, data []byte, now time.Time, prior library.FeedStamp) bool {
	stamp, ok := feedHeaders(h, now)
	if !ok {
		return true
	}
	stamp.Body = library.Hash(data)
	if prior.Tag != "" && prior.Tag == stamp.Tag && prior.Body != stamp.Body {
		return false
	}
	c.Feed = &stamp
	return true
}
func verifiedUnchanged(t Template, prior library.FeedStamp, req *http.Request, h http.Header, now time.Time) bool {
	required := conditionHeaders(prior, now)
	if len(required) == 0 || prior.State == "" || t.Query.Op != "feed" || req.URL.String() != t.URL() || req.Header.Get("Authorization") != "" || req.Header.Get("Agent") != "" {
		return false
	}
	for _, name := range []string{"If-None-Match", "If-Modified-Since"} {
		value, ok := singleHeader(req.Header, name)
		if !ok || required.Get(name) != value {
			return false
		}
	}
	returned, ok := feedHeaders(h, now)
	return ok && prior.Tag == returned.Tag && prior.Modified == returned.Modified
}

type feedSample struct {
	source library.Coverage
	obs    []library.Observation
	hits   []library.Hit
}

func feedObservations(t Template, rows []library.Observation) []library.Observation {
	key := library.Digest(t)
	var selected []library.Observation
	for _, o := range rows {
		if o.Provider == t.Query.Provider && o.Route == key {
			selected = append(selected, o)
		}
	}
	return selected
}
func feedState(c library.Coverage, rows []library.Observation) string {
	return library.Digest([]any{c.Observed, c.Skipped, c.FeedKeys, rows})
}
func sealFeed(t Template, c *library.Coverage, rows []library.Observation) {
	if c.Feed == nil || c.Status != "ok" && c.Status != "empty" {
		return
	}
	c.Feed.State = feedState(*c, feedObservations(t, rows))
	c.Validator = feedValidator(t, *c.Feed)
}

func feedHistory(t Template, previous library.Run) feedSample {
	if t.Query.Op != "feed" || t.Query.Page != 0 || previous.Mode != "simulation" || previous.ID == "" {
		return feedSample{}
	}
	key := library.Digest(t)
	var sample feedSample
	for _, c := range previous.Sources {
		if c.Source != t.Query.Provider {
			continue
		}
		if sample.source.Feed != nil || c.Feed == nil || c.Fingerprint != key || c.Operation != "feed" || c.Page != 1 || c.Next != "" || c.Status != "ok" && c.Status != "empty" || c.Observed < 0 || c.Observed > 100 || c.Skipped < 0 || c.Skipped > c.Observed || len(c.FeedKeys) != c.Observed || (c.Status == "empty") != (c.Observed == 0) || c.Validator != feedValidator(t, *c.Feed) {
			return feedSample{}
		}
		sample.source = c
	}
	c := sample.source
	if c.Feed == nil {
		return feedSample{}
	}
	sample.obs = feedObservations(t, previous.Observations)
	if len(sample.obs) != c.Observed-c.Skipped || feedState(c, sample.obs) != c.Feed.State {
		return feedSample{}
	}
	hits := map[string]library.Hit{}
	for _, h := range previous.Hits {
		if h.Source == c.Source {
			hits[h.Edition] = h
		}
	}
	seen := map[string]bool{}
	for _, o := range sample.obs {
		h, ok := hits[o.Edition]
		if !ok || h.Native != o.Native || h.Edition == "" || seen[o.Edition] || !slices.Contains(c.FeedKeys, feedKey(t, o.Native)) {
			return feedSample{}
		}
		seen[o.Edition] = true
		sample.hits = append(sample.hits, h)
	}
	return sample
}

func (x *simulationState) feedCheck(t Template) library.FeedStamp {
	sample := x.feeds[t.Query.Provider]
	c := sample.source
	if c.Feed == nil || len(conditionHeaders(*c.Feed, x.now())) == 0 || len(sample.obs)+len(x.run.Observations) > 600 || c.Fingerprint != library.Digest(t) || c.Validator != feedValidator(t, *c.Feed) {
		return library.FeedStamp{}
	}
	for _, o := range sample.obs {
		m, e := x.store.Edition(o.Edition)
		if e != nil || !m.Rights.Discover || m.Source != t.Query.Provider || m.Native != o.Native || m.Title != o.Fields["title"] || m.Link != o.Fields["link"] || m.Date != o.Fields["date"] || m.Language != o.Fields["language"] || m.Work != feedWork(t, o.Native, o.Fields["parent"]) {
			return library.FeedStamp{}
		}
	}
	return *c.Feed
}

func (x *simulationState) reuseFeed(t Template, c library.Coverage) library.Coverage {
	sample := x.feeds[t.Query.Provider]
	original := sample.source
	if c.Status != "partial" || c.HTTP != 304 || c.Bytes != 0 || c.Feed == nil || c.Validator == "" || c.Validator != original.Validator || *c.Feed != x.feedCheck(t) {
		return c
	}
	// Only the receipt is new. Preserve the original observations, dates
	// and edition IDs for replay, while applying current rights and status.
	x.run.Observations = append(x.run.Observations, sample.obs...)
	route := routeFor(t.Query.Provider)
	x.lists[route] = append(x.lists[route], sample.hits...)
	c.Status, c.Reason, c.Cache = original.Status, "feed unchanged · retained original observations", "revalidated saved sample"
	c.Observed, c.Skipped = original.Observed, original.Skipped
	c.FeedKeys = slices.Clone(original.FeedKeys)
	return c
}
