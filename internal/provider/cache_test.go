// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func cacheFixture(t *testing.T) (*Broker, *fakeTime, Grant, Template, *MetadataCache) {
	t.Helper()
	b, c, g := harness(t)
	g.Generation = "anonymous"
	tm := fixtureTemplate(t, "crossref", "resolve")
	g = grant(tm, g)
	cache := &MetadataCache{}
	cache.Constrain(library.Defaults(true), library.Footprint{Pressure: "normal"}, c.t)
	return b, c, g, tm, cache
}
func TestCacheRevalidation(t *testing.T) {
	b, c, g, tm, pages := cacheFixture(t)
	load := func(ctx context.Context, run string) Response {
		g.Run = run
		g.Start = c.t
		g.Expiry = c.t.Add(time.Minute)
		return b.Call(ctx, g, tm)
	}
	ctx := pages.Attach(t.Context(), g.Actor, g.Library, "exercise", false)
	refresh := pages.Attach(t.Context(), g.Actor, g.Library, "exercise", true)
	v := load(t.Context(), "off")
	if v.Coverage.Cache != "not cached" || pages.bytes != 0 {
		t.Fatal("default cache")
	}
	v = load(ctx, "first")
	if v.Coverage.HTTP != 200 || !strings.HasPrefix(v.Coverage.Cache, "stored") || v.Coverage.Attempts != 1 || len(v.Page.Items) != 1 {
		t.Fatal("miss", v.Coverage)
	}
	v.Page.Items[0].Title = "changed"
	c.t = c.t.Add(12 * time.Second)
	hit := load(ctx, "again")
	if hit.Coverage.Cache != "fresh · age 12s" || hit.Coverage.Request != "" || hit.Coverage.Fingerprint != library.Digest(tm) || hit.Coverage.Attempts != 0 || len(hit.Receipts) != 0 || hit.Page.Items[0].Title == "changed" {
		t.Fatal("hit", hit.Coverage)
	}
	re := load(refresh, "manual")
	if re.Coverage.HTTP != 304 || re.Coverage.Attempts != 1 || re.Coverage.Bytes != 0 || len(re.Receipts) != 1 || len(re.Page.Items) != 1 || re.Coverage.Cache != "revalidated · age 12s" {
		t.Fatal("revalidation", re.Coverage)
	}
	snapshot, e := b.Ledger.Status()
	if e != nil || snapshot.Used.Attempts != 3 {
		t.Fatal(snapshot.Used, e)
	}
	b.Transport = Fixture{Failures: map[string]int{tm.Host: 429}}
	gap := load(refresh, "outage")
	if gap.Coverage.Attempts != 1 || len(gap.Page.Items) != 0 || gap.Coverage.Status != "throttled" || !strings.Contains(gap.Coverage.Cache, "unverified") {
		t.Fatal("stale served", gap.Coverage)
	}
	c.t = c.t.Add(2 * time.Hour)
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("If-None-Match") != "" {
			t.Error("expired validator")
		}
		res, e := (Fixture{}).RoundTrip(r)
		res.StatusCode = 304
		return res, e
	})
	missing := load(refresh, "missing")
	if missing.Coverage.Status != "partial" || missing.Coverage.Attempts != 1 || len(missing.Page.Items) != 0 || pages.bytes != 0 {
		t.Fatal("stale replay")
	}
}

func TestCacheNoImplicitReuse(t *testing.T) {
	b, c, g, tm, pages := cacheFixture(t)
	ctx := pages.Attach(t.Context(), g.Actor, g.Library, "exercise", false)
	v := b.Call(ctx, g, tm)
	if v.Coverage.Status != "ok" || pages.bytes == 0 {
		t.Fatal(v.Coverage)
	}
	if len(pages.Report("wrong", c.t)) != 0 {
		t.Fatal("cache activity leak")
	}
	first := planCache(ctx, g, tm, c.t)
	if !first.valid(c.t) {
		t.Fatal("fixture validator")
	}
	for _, v := range []context.Context{
		pages.Attach(t.Context(), "other", g.Library, "exercise", false),
		pages.Attach(t.Context(), g.Actor, "other", "exercise", false),
		pages.Attach(t.Context(), g.Actor, g.Library, "edition-2", false),
	} {
		if planCache(v, g, tm, c.t).valid(c.t) {
			t.Fatal("scope mixup")
		}
	}
	for _, change := range []func(*Grant){
		func(x *Grant) { x.Actor = "other" }, func(x *Grant) { x.Generation = "keyed" },
		func(x *Grant) { x.Project = "other" }, func(x *Grant) { x.Probe = true }, func(x *Grant) { x.Rights = "changed" },
		func(x *Grant) { x.File = true }, func(x *Grant) { x.Manual = false },
	} {
		x := g
		change(&x)
		if planCache(ctx, x, tm, c.t).valid(c.t) {
			t.Fatal("access change")
		}
	}
	old := pages.entries[first.key].fields
	old[0] ^= 1
	if v = b.Call(ctx, g, tm); v.Coverage.HTTP != 200 || v.Coverage.Attempts != 1 || len(v.Page.Items) != 1 {
		t.Fatal("corrupt projection survived")
	}
	for _, cell := range old {
		if cell != 0 {
			t.Fatal("dropped projection not cleared")
		}
	}
	if err := b.Ledger.SetRoute("crossref", true, 0); err != nil {
		t.Fatal(err)
	}
	blocked := b.Call(ctx, g, tm)
	if blocked.Coverage.Attempts != 0 || len(blocked.Page.Items) != 0 || blocked.Coverage.Status != "partial" {
		t.Fatal("disabled source reused")
	}
	pages.Clear()
	if first.valid(c.t) || pages.bytes != 0 {
		t.Fatal("stale plan")
	}
}

func TestCacheDirectivesAndProjection(t *testing.T) {
	b, c, g, tm, pages := cacheFixture(t)
	ctx := pages.Attach(t.Context(), g.Actor, g.Library, "exercise", false)
	plan := planCache(ctx, g, tm, c.t)
	page := b.Call(t.Context(), g, tm).Page
	h := http.Header{}
	h.Set("ETag", fmt.Sprintf("\"ls-%064d\"", 1))
	h.Set("Cache-Control", "public, max-age=7200")
	for _, bad := range []string{"no-store", "no-cache", "public, private, max-age=60", "public, max-age=0", "max-age=2000", "public,max-age=60,max-age=3650", "public,max-age=-4", "public,max-age=60, no-store"} {
		x := h.Clone()
		x.Set("Cache-Control", bad)
		if plan.save(page, x, c.t) {
			t.Fatal("directive admitted", bad)
		}
	}
	for name, value := range map[string]string{"Vary": "Authorization", "Set-Cookie": "id=drop", "Age": "7201", "Date": "invalid", "Expires": c.t.Add(-time.Hour).Format(http.TimeFormat), "ETag": "opaque"} {
		x := h.Clone()
		x.Set(name, value)
		if plan.save(page, x, c.t) {
			t.Fatal("unsupported metadata", name)
		}
	}
	bad := page
	bad.Text = []byte("cannot persist")
	if plan.save(bad, h, c.t) {
		t.Fatal("body cached")
	}
	bad = page
	bad.Items[0].External = "unexpected"
	if plan.save(bad, h, c.t) {
		t.Fatal("extra fields cached")
	}
	page.Items[0].External = ""
	h.Set("Age", "1800")
	h.Set("Expires", c.t.Add(time.Hour).Format(http.TimeFormat))
	if !plan.save(page, h, c.t) || pages.Report(g.Actor, c.t.Add(time.Hour-time.Second))["crossref"].Entries != 1 || len(pages.Report(g.Actor, c.t.Add(time.Hour))) != 0 {
		t.Fatal("shortest lifetime")
	}
}

func TestCacheEvictionAndClock(t *testing.T) {
	b, c, g, tm, pages := cacheFixture(t)
	page := b.Call(t.Context(), g, tm).Page
	h := http.Header{}
	h.Set("ETag", fmt.Sprintf("\"ls-%064d\"", 2))
	h.Set("Cache-Control", "public, max-age=700000")
	profile := library.Defaults(true)
	space := library.Footprint{Pressure: "normal"}
	plan := func(k string) cachePlan {
		return planCache(pages.Attach(t.Context(), g.Actor, g.Library, k, false), g, tm, c.t)
	}
	save := func(k string) {
		t.Helper()
		if !plan(k).save(page, h, c.t) {
			t.Fatal("cache save", k)
		}
	}
	save("a")
	size := pages.bytes
	if size <= 0 || size > profile.Cache {
		t.Fatal("allowance")
	}
	// Allocate the rest of the shared cap to existing on-disk files.
	space.Cache = profile.Cache - 2*size
	pages.Constrain(profile, space, c.t)
	save("b")
	if !plan("a").valid(c.t) {
		t.Fatal("touch")
	}
	save("c")
	if plan("b").valid(c.t) || !plan("a").valid(c.t) || pages.bytes != 2*size {
		t.Fatal("LRU")
	}
	space.Cache = 0
	profile.Cache = size
	pages.Constrain(profile, space, c.t)
	if !plan("a").valid(c.t) || pages.bytes != size {
		t.Fatal("lowered")
	}
	c.t = c.t.Add(6*time.Hour - time.Second)
	if !plan("a").valid(c.t) {
		t.Fatal("early expiry")
	}
	c.t = c.t.Add(time.Second)
	if plan("a").valid(c.t) {
		t.Fatal("host expiry")
	}
	save("b")
	c.t = c.t.Add(-time.Second)
	if plan("b").valid(c.t) {
		t.Fatal("clock rollback")
	}
	local := library.Defaults(false)
	pages.Constrain(local, space, c.t)
	save("c")
	c.t = c.t.Add(24 * time.Hour)
	if plan("c").valid(c.t) {
		t.Fatal("facts retained too long")
	}
	save("b")
	local.Cache = 0
	pages.Constrain(local, space, c.t)
	if pages.bytes != 0 || plan("b").save(page, h, c.t) {
		t.Fatal("disabled")
	}
	space.Pressure = "warning"
	pages.Constrain(profile, space, c.t)
	if plan("b").save(page, h, c.t) {
		t.Fatal("space pressure")
	}
}

func TestCacheExactDiscardAndValidator(t *testing.T) {
	b, c, g, tm, pages := cacheFixture(t)
	ctx := pages.Attach(t.Context(), g.Actor, g.Library, "same", false)
	g.Run = "first"
	v := b.Call(ctx, g, tm)
	n, bytes, token, e := pages.Discard(g.Actor, g.Library, "", c.t)
	if n != 1 || bytes <= 0 || token == "" || e != nil {
		t.Fatal("inventory")
	}
	plan := planCache(ctx, g, tm, c.t)
	h := http.Header{}
	h.Set("Cache-Control", "public, max-age=7200")
	h.Set("ETag", fmt.Sprintf("\"ls-%064d\"", 11))
	if !plan.save(v.Page, h, c.t) {
		t.Fatal("changed page")
	}
	if _, _, _, e = pages.Discard(g.Actor, g.Library, token, c.t); e != library.Conflict || pages.bytes != bytes {
		t.Fatal("new contents cleared")
	}
	refresh := pages.Attach(t.Context(), g.Actor, g.Library, "same", true)
	g.Run = "check"
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		res, e := (Fixture{}).RoundTrip(r)
		res.StatusCode = 304
		res.ContentLength = 0
		res.Body = http.NoBody
		res.Header.Set("ETag", fmt.Sprintf("\"ls-%064d\"", 12))
		return res, e
	})
	v = b.Call(refresh, g, tm)
	if len(v.Page.Items) != 0 || v.Coverage.Status != "partial" || pages.bytes != 0 {
		t.Fatal("revalidated wrong page")
	}
}
func TestAnonymousOpenAccessCacheOnly(t *testing.T) {
	b, c, g, _, pages := cacheFixture(t)
	ctx := pages.Attach(t.Context(), g.Actor, g.Library, "exercise", false)
	tm := fixtureTemplate(t, "openalex", "resolve")
	g = grant(tm, g)
	one := b.Call(ctx, g, tm)
	if one.Coverage.Status != "ok" || pages.bytes == 0 {
		t.Fatal("singleton", one.Coverage)
	}
	search := fixtureTemplate(t, "openalex", "search")
	g = grant(search, g)
	got := b.Call(ctx, g, search)
	g.Run = "second"
	hit := b.Call(ctx, g, search)
	if got.Coverage.Credits != 10 || hit.Coverage.Credits != 0 || hit.Coverage.Attempts != 0 || len(hit.Page.Items) == 0 || hit.Coverage.Status != "ok" {
		t.Fatal("cached credit", got.Coverage, hit.Coverage)
	}
	if usage, e := b.Ledger.Status(); e != nil || usage.Used.Credits != 10 || usage.Used.Attempts != 2 {
		t.Fatal(usage.Used)
	}
	pages.RemoveOwner(g.Actor)
	if pages.bytes != 0 || len(pages.Report(g.Actor, c.t)) != 0 {
		t.Fatal("owner exit")
	}
}
