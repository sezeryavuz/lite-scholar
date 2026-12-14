// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"time"
)

func TestFeedUnchanged(t *testing.T) {
	sc := Scenario{Sources: []string{"mit"}}
	st, l, c, q := simulator(t, sc.Sources)
	a, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !a.Complete || len(a.Hits) != 1 {
		t.Fatal("first", e)
	}
	sc.Base = a.ID
	c.t = c.t.Add(6 * time.Hour)
	b, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || !b.Complete || b.Sources[0].HTTP != 304 || b.Sources[0].Attempts != 1 || b.Sources[0].Bytes != 0 || len(b.Observations) != 1 || b.Observations[0].ID != a.Observations[0].ID {
		t.Error("missing conditional receipt or original capture")
	}
}

func TestFeedValidators(t *testing.T) {
	tm := fixtureTemplate(t, "mit", "feed")
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	date := now.Add(-3 * time.Hour).Format(http.TimeFormat)
	sum := library.Hash([]byte("sample"))
	tag := fixtureTag(sum)
	original := http.Header{"Etag": {tag}, "Last-Modified": {date}}
	for i, edit := range []func(http.Header){
		func(h http.Header) { h.Del("ETag"); h.Del("Last-Modified") },
		func(h http.Header) { h.Add("ETag", tag) },
		func(h http.Header) { h.Add("Last-Modified", date) },
		func(h http.Header) { h.Set("Cache-Control", "max-age=20, private") },
		func(h http.Header) { h.Add("Cache-Control", "PUBLIC"); h.Add("Cache-Control", "NO-STORE") },
		func(h http.Header) { h.Set("Set-Cookie", "CANARY") },
		func(h http.Header) { h.Set("Vary", "*") },
		func(h http.Header) { h.Set("Last-Modified", now.Add(time.Second).Format(http.TimeFormat)) },
		func(h http.Header) { h.Set("Last-Modified", "2026-12-08") },
		func(h http.Header) { h.Set("ETag", `W/"weak"`) },
		func(h http.Header) { h.Set("ETag", "test\r\n") },
		func(h http.Header) { h.Set("ETag", `"unterminated`) },
		func(h http.Header) { h.Set("ETag", `"`+strings.Repeat("d", 129)+`"`) },
	} {
		test := original.Clone()
		edit(test)
		if _, ok := feedHeaders(test, now); ok {
			t.Error("invalid condition", i)
		}
	}
	c := library.Coverage{}
	if !stampFeedResponse(&c, original, []byte("sample"), now, library.FeedStamp{}) || c.Feed == nil {
		t.Fatal("missing validator")
	}
	prior := *c.Feed
	prior.State = library.Hash([]byte("selected"))
	req, e := http.NewRequest("GET", tm.URL(), nil)
	if e != nil {
		t.Fatal(e)
	}
	req.Header = conditionHeaders(prior, now)
	if req.Header.Get("If-None-Match") != tag || req.Header.Get("If-Modified-Since") != date || !verifiedUnchanged(tm, prior, req, original, now) {
		t.Fatal("conditional read")
	}
	changed := original.Clone()
	changed.Set("ETag", `"other"`)
	if verifiedUnchanged(tm, prior, req, changed, now) || verifiedUnchanged(fixtureTemplate(t, "trt", "feed"), prior, req, original, now) {
		t.Error("cross-feed or changed tag")
	}
	if stampFeedResponse(&library.Coverage{}, original, []byte("changed"), now, prior) {
		t.Error("contradictory strong validator")
	}
	for _, k := range []string{"If-None-Match", "If-Modified-Since", "Authorization", "Agent"} {
		extra := req.Clone(t.Context())
		extra.Header.Add(k, "unapproved")
		if verifiedUnchanged(tm, prior, extra, original, now) {
			t.Error("unexpected request header", k)
		}
	}
	opaque := original.Clone()
	opaque.Set("ETag", `"opaque-CANARY"`)
	c = library.Coverage{}
	if !stampFeedResponse(&c, opaque, []byte("sample"), now, library.FeedStamp{}) || c.Feed == nil {
		t.Fatal("date unavailable")
	}
	conditions := conditionHeaders(*c.Feed, now)
	if len(conditions) != 1 || conditions.Get("If-Modified-Since") != date || strings.Contains(string(library.JSON([]any{c, conditions})), "CANARY") {
		t.Error("disclosed opaque response value")
	}
	if len(conditionHeaders(*c.Feed, now.Add(-4*time.Hour))) > 0 {
		t.Error("validator before modification")
	}
}

func TestFeedRevalidationScope(t *testing.T) {
	sc := Scenario{Sources: []string{"mit"}}
	st, l, c, q := simulator(t, sc.Sources)
	a, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || a.Sources[0].Feed == nil {
		t.Fatal("original sample", e)
	}
	tm := fixtureTemplate(t, "mit", "feed")
	saved := feedHistory(tm, a)
	x := simulationState{now: c.now, store: st, feeds: map[string]feedSample{"mit": saved}, lists: map[string][]library.Hit{}}
	if x.feedCheck(tm).Body == "" {
		t.Fatal("missing approval")
	}
	for i, edit := range []func(*library.Run){
		func(v *library.Run) { v.Sources[0].Page = 2 },
		func(v *library.Run) { v.Sources[0].Next = "2" },
		func(v *library.Run) { v.Sources[0].Status = "partial" },
		func(v *library.Run) { v.Sources[0].Validator = "missing" },
		func(v *library.Run) { v.Sources[0].Feed.State = "other" },
		func(v *library.Run) { v.Sources[0].Feed.Modified = "different" },
		func(v *library.Run) { v.Sources[0].Feed.Body = "changed" },
		func(v *library.Run) { v.Sources[0].FeedKeys = nil },
		func(v *library.Run) { v.Sources[0].FeedKeys[0] = "other" },
		func(v *library.Run) { v.Sources[0].Fingerprint = "other" },
		func(v *library.Run) { v.Sources[0].Skipped++ },
		func(v *library.Run) { v.Sources = append(v.Sources, v.Sources[0]) },
		func(v *library.Run) { v.Hits = nil },
		func(v *library.Run) { v.Observations = nil },
		func(v *library.Run) { v.Observations[0].Fields["title"] = "tampered" },
		func(v *library.Run) { v.Observations[0].Native = "another-id" },
		func(v *library.Run) { v.Observations[0].Route = "other" },
	} {
		v, e := st.Run(a.ID)
		if e != nil {
			t.Fatal(e)
		}
		edit(&v)
		if feedHistory(tm, v).source.Feed != nil {
			t.Error("unsafe conditional", i)
		}
	}
	if feedHistory(fixtureTemplate(t, "trt", "feed"), a).source.Feed != nil {
		t.Error("cross-source revalidation")
	}
	sc.Base = a.ID
	version := q
	version.Previous, version.ID, version.Original = q.ID, "", "Revised public example"
	other, e := st.Save(version)
	if e != nil {
		t.Fatal(e)
	}
	c.t = c.t.Add(6 * time.Hour)
	fresh, e := sc.Discover(t.Context(), st, l, other, c.now, c.advance)
	if e != nil || fresh.Sources[0].HTTP != 200 || fresh.Observations[0].ID == a.Observations[0].ID {
		t.Fatal("cross-lineage reuse", e)
	}
	if e := st.Revoke(a.Hits[0].Edition); e != nil {
		t.Fatal(e)
	}
	response := library.Coverage{Status: "partial", HTTP: 304, Validator: a.Sources[0].Validator, Feed: a.Sources[0].Feed}
	if x.feedCheck(tm).Body != "" || x.reuseFeed(tm, response).Status != "partial" || len(x.run.Observations) != 0 || len(x.lists) > 0 {
		t.Fatal("reused revoked entry")
	}
	c.t = c.t.Add(6 * time.Hour)
	after, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || after.Complete || len(after.Hits) != 0 || after.Sources[0].HTTP == 304 {
		t.Error("withdrawn content restored", e)
	}
	// The simulated clock crossed UTC midnight before the third attempt.
	if state, e := l.Status(); e != nil || state.Used.Attempts != 1 || state.Used.Files != 0 || after.Sources[0].Attempts != 1 || fresh.Sources[0].Attempts != 1 || a.Sources[0].Attempts != 1 {
		t.Error("feed balance")
	}
}
