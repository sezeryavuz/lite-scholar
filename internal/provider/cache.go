// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// The optional session cache stores a bounded projection of complete,
// owned fixture pages. No HTTP body, headers, credential or query is kept.
type MetadataCache struct {
	mu           sync.Mutex
	entries      map[string]*cacheEntry
	bytes, limit int64
	hours        int
	epoch, order uint64
}
type cacheEntry struct {
	owner, provider     string
	validator, checksum string
	stored, expires     time.Time
	fields              []byte
	cost                int64
	last                uint64
}
type CacheInfo struct {
	Entries int   `json:"entries"`
	Bytes   int64 `json:"bytes"`
	Oldest  int64 `json:"oldest_seconds"`
}
type cacheScope struct {
	cache                           *MetadataCache
	epoch                           uint64
	owner, library, mode, partition string
}
type sessionCacheKey struct{}

// Attach grants no source access. Authorization still applies to every view.
// Refresh and gap recovery never substitute a cache hit for a dispatch.
func (c *MetadataCache) Attach(ctx context.Context, owner, libraryID, partition string, refresh bool) context.Context {
	if owner == "" || libraryID == "" || partition == "" {
		return ctx
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	mode := "reuse"
	if refresh {
		mode = "revalidate"
	}
	return context.WithValue(ctx, sessionCacheKey{}, cacheScope{c, c.epoch, library.Hash([]byte(owner)), libraryID, mode, partition})
}

func (c *MetadataCache) remove(key string) {
	if e := c.entries[key]; e != nil {
		c.bytes -= e.cost
		clear(e.fields)
		delete(c.entries, key)
	}
}
func (c *MetadataCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	for k := range c.entries {
		c.remove(k)
	}
}
func (c *MetadataCache) prune(now time.Time, extra int64) {
	for k, e := range c.entries {
		if now.Before(e.stored) || !now.Before(e.expires) || now.Sub(e.stored) >= time.Duration(c.hours)*time.Hour {
			c.remove(k)
		}
	}
	for len(c.entries) > 0 && c.bytes+extra > c.limit {
		var oldest string
		for k, e := range c.entries {
			if oldest == "" || e.last < c.entries[oldest].last {
				oldest = k
			}
		}
		c.remove(oldest)
	}
}

// Constrain accounts for any separately allocated cache files on the
// volume. A stricter pressure class or an unreadable inventory opts out.
func (c *MetadataCache) Constrain(profile library.Profile, space library.Footprint, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hard := library.Defaults(profile.Version == "hosted-small/1")
	c.limit = max(0, min(profile.Cache, hard.Cache)-max(0, space.Cache))
	c.hours = max(0, min(profile.CacheHours, hard.CacheHours))
	if space.Pressure != "normal" || c.hours == 0 {
		c.limit = 0
	}
	c.prune(now, 0)
}
func (c *MetadataCache) Report(owner string, now time.Time) map[string]CacheInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune(now, 0)
	scope := library.Hash([]byte(owner))
	out := map[string]CacheInfo{}
	for _, e := range c.entries {
		if e.owner != scope {
			continue
		}
		v := out[e.provider]
		v.Entries++
		v.Bytes += e.cost
		v.Oldest = max(v.Oldest, int64(now.Sub(e.stored)/time.Second))
		out[e.provider] = v
	}
	return out
}

type cachePlan struct {
	cacheScope
	key, provider, validator string
	stale                    bool
	view                     Page
	stored                   time.Time
	bytes                    int
}

func planCache(ctx context.Context, g Grant, t Template, now time.Time) cachePlan {
	scope, ok := ctx.Value(sessionCacheKey{}).(cacheScope)
	id := t.Query.Provider
	if !ok || scope.library != g.Library || g.Plan != library.Digest(t) || g.Generation != "anonymous" || g.Probe || g.File || !g.Manual || g.ReviewedContact ||
		(id != "crossref" && id != "openalex") || (t.Query.Op != "resolve" && t.Query.Op != "search") || t.Query.Page != 0 || t.Query.Cursor != "" {
		return cachePlan{}
	}
	p, ok := Lookup(id)
	if !ok || p.Access != "anonymous" || (p.Retention != "open" && p.Retention != "facts") || !eligible(t, now) {
		return cachePlan{}
	}
	rule := ScopeDigest([]string{id}, now)
	if rule == "" {
		return cachePlan{}
	}
	k := library.Digest([]any{"facts/1", scope.owner, scope.partition, g.Actor, g.Project, g.Library, g.Rights, g.Generation, g.Plan, rule})
	plan := cachePlan{cacheScope: scope, key: k, provider: id}
	c := scope.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit <= 0 || scope.epoch != c.epoch {
		return cachePlan{}
	}
	e := c.entries[k]
	if e == nil {
		return plan
	}
	c.prune(now, 0)
	if e = c.entries[k]; e == nil || e.checksum != library.Hash(e.fields) || json.Unmarshal(e.fields, &plan.view) != nil {
		c.remove(k)
		plan.stale = true
		return plan
	}
	c.order++
	e.last = c.order
	plan.validator, plan.stored, plan.bytes = e.validator, e.stored, len(e.fields)
	return plan
}
func (p cachePlan) valid(now time.Time) bool {
	if p.cache == nil || p.validator == "" {
		return false
	}
	c := p.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune(now, 0)
	e := c.entries[p.key]
	return c.epoch == p.epoch && e != nil && e.validator == p.validator && e.stored.Equal(p.stored) && library.Hash(e.fields) == e.checksum
}
func (p cachePlan) forget() {
	if c := p.cache; c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.epoch == p.epoch {
			c.remove(p.key)
		}
	}
}
func (p cachePlan) age(now time.Time) string {
	return " · age " + strconv.FormatInt(max(0, int64(now.Sub(p.stored)/time.Second)), 10) + "s"
}

var fixtureValidator = regexp.MustCompile(`^"(ls-[0-9a-f]{64}|[0-9a-f]{32}|[0-9a-f]{64})"$`)

// The only admitted HTTP cache dialect is the authored fixture dialect.
// Unsupported directives and ambiguous freshness metadata prohibit reuse.
func freshUntil(h http.Header, now time.Time) time.Time {
	if len(h.Values("Cache-Control")) != 1 || len(h.Values("ETag")) != 1 || !fixtureValidator.MatchString(h.Get("ETag")) || h.Get("Vary") != "" || len(h.Values("Set-Cookie")) > 0 || h.Get("Pragma") != "" {
		return time.Time{}
	}
	positive := false
	var ttl time.Duration
	for _, field := range strings.Split(strings.ToLower(h.Get("Cache-Control")), ",") {
		item := strings.TrimSpace(field)
		switch item {
		case "public":
			positive = true
		case "must-revalidate":
		default:
			raw, ok := strings.CutPrefix(item, "max-age=")
			n, err := strconv.ParseUint(raw, 10, 31)
			if !ok || err != nil || n == 0 || ttl != 0 {
				return time.Time{}
			}
			ttl = time.Duration(n) * time.Second
		}
	}
	if !positive || ttl == 0 {
		return time.Time{}
	}
	var age time.Duration
	for _, name := range []string{"Age", "Date", "Expires"} {
		if len(h.Values(name)) > 1 {
			return time.Time{}
		}
	}
	if raw := h.Get("Age"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 31)
		if err != nil {
			return time.Time{}
		}
		age = time.Duration(n) * time.Second
	}
	if raw := h.Get("Date"); raw != "" {
		at, err := http.ParseTime(raw)
		if err != nil || at.After(now) {
			return time.Time{}
		}
		age = max(age, now.Sub(at))
	}
	end := now.Add(ttl - age)
	if raw := h.Get("Expires"); raw != "" {
		at, err := http.ParseTime(raw)
		if err != nil {
			return time.Time{}
		}
		if at.Before(end) {
			end = at
		}
	}
	return end
}
func (p cachePlan) save(page Page, h http.Header, now time.Time) bool {
	if p.cache == nil {
		return false
	}
	p.forget()
	end := freshUntil(h, now)
	if !now.Before(end) || page.Status != "ok" && page.Status != "empty" || len(page.Text) > 0 || page.Next != "" || page.Warning != "" || page.Locations != nil || page.Omitted != 0 || page.Expires != "" || page.Translation != "" {
		return false
	}
	src, ok := Lookup(p.provider)
	if !ok {
		return false
	}
	deadline, err := time.Parse(time.DateOnly, src.Expires)
	if err != nil || !now.Before(deadline) {
		return false
	}
	if deadline.Before(end) {
		end = deadline
	}
	// Each member below needs an explicit disclosure decision. Reject
	// unrepresented data instead of changing a page on replay.
	projection := Page{Status: page.Status, Total: page.Total}
	for _, r := range page.Items {
		x := Record{ID: r.ID, Title: r.Title, Type: r.Type, DOI: r.DOI, Date: r.Date, Updated: r.Updated, Language: r.Language, Version: r.Version, Link: r.Link, Status: r.Status}
		if p.provider == "openalex" {
			x.Work = cachedWork(r.Work)
			x.References = r.References
			x.Related = r.Related
		} else if p.provider == "crossref" {
			x.Crossref = cachedDeposit(r.Crossref)
			x.References = r.References
			x.OtherTitles = r.OtherTitles
		}
		if library.Digest(r) != library.Digest(x) {
			return false
		}
		projection.Items = append(projection.Items, x)
	}
	fields := library.JSON(projection)
	cost := int64(len(fields) + 1024)
	c := p.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.epoch != p.epoch || cost > c.limit || c.hours == 0 || len(fields) > library.MiB {
		return false
	}
	maxAge := time.Duration(c.hours) * time.Hour
	if src.Retention == "facts" {
		maxAge = min(maxAge, 24*time.Hour)
	}
	if hard := now.Add(maxAge); hard.Before(end) {
		end = hard
	}
	if c.entries == nil {
		c.entries = map[string]*cacheEntry{}
	}
	c.remove(p.key)
	c.prune(now, cost)
	c.order++
	c.entries[p.key] = &cacheEntry{owner: p.owner, provider: p.provider, stored: now, expires: end, last: c.order, validator: h.Get("ETag"), fields: fields, checksum: library.Hash(fields), cost: cost}
	c.bytes += cost
	return true
}

func (p cachePlan) revalidated(h http.Header, now time.Time) bool {
	end := freshUntil(h, now)
	if !p.valid(now) || !now.Before(end) || h.Get("ETag") != p.validator {
		p.forget()
		return false
	}
	c := p.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[p.key]
	if e == nil || e.validator != p.validator || !e.stored.Equal(p.stored) || p.epoch != c.epoch {
		return false
	}
	if end.Before(e.expires) {
		e.expires = end
	}
	return true
}

func (p cachePlan) hit(t Template, now time.Time) Response {
	when := now.UTC().Format(time.RFC3339Nano)
	// A cache read discloses no terms. Keep the route fingerprint only.
	c := library.Coverage{Source: p.provider, Operation: t.Query.Op, Connector: Version,
		Fingerprint: library.Digest(t), Loss: t.Loss, Cache: "fresh" + p.age(now), Page: t.Query.Page + 1,
		Started: when, Finished: when, From: t.Query.From, To: t.Query.To, Status: p.view.Status,
		Validator: library.Hash([]byte(p.validator)), Observed: len(p.view.Items), Total: p.view.Total, Checkpoint: "unchanged"}
	return Response{Coverage: c, Page: p.view, CacheCapture: p.stored.UTC().Format(time.RFC3339Nano)}
}

func (c *MetadataCache) RemoveOwner(owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	scope := library.Hash([]byte(owner))
	for k, e := range c.entries {
		if e.owner == scope {
			c.remove(k)
		}
	}
}

// Discard binds a preview to the exact generation and set of owned entries.
// A different page with the same byte count must invalidate confirmation.
func (c *MetadataCache) Discard(owner, libraryID, confirm string, now time.Time) (int, int64, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune(now, 0)
	scope := library.Hash([]byte(owner))
	items := map[string]string{}
	var total int64
	for k, e := range c.entries {
		if e.owner != scope {
			continue
		}
		total += e.cost
		items[k] = library.Digest([]any{e.checksum, e.stored, e.expires, e.validator})
	}
	digest := library.Digest([]any{"discard/1", scope, libraryID, c.epoch, items})
	if confirm != "" {
		if digest != confirm {
			return 0, 0, "", library.Conflict
		}
		c.epoch++
		for k := range items {
			c.remove(k)
		}
	}
	return len(items), total, digest, nil
}

// Copy each approved bibliographic field explicitly. A future field must
// not silently enter the cache, even when added inside a nested object.
func cachedDeposit(d *DOIDeposit) *DOIDeposit {
	if d == nil {
		return nil
	}
	out := &DOIDeposit{
		Publication: d.Publication, Online: d.Online, Print: d.Print, Issued: d.Issued, Posted: d.Posted,
		Created: d.Created, Deposited: d.Deposited, DatePath: d.DatePath, Authors: d.Authors,
		Funders: d.Funders, ReferenceDOIs: d.ReferenceDOIs, MissingReferences: d.MissingReferences,
		Journal: d.Journal, Publisher: d.Publisher, Kind: d.Kind, OmittedLinks: d.OmittedLinks,
	}
	for _, pair := range []struct {
		source []DOIResource
		dst    *[]DOIResource
	}{{d.Licenses, &out.Licenses}, {d.Links, &out.Links}} {
		for _, link := range pair.source {
			if !library.SafeLink(link.URL) {
				return nil
			}
			*pair.dst = append(*pair.dst, DOIResource{URL: link.URL, Format: link.Format, Version: link.Version, Purpose: link.Purpose, Start: link.Start})
		}
	}
	// Updated deposits are rechecked explicitly. Exclude notices here.
	return out
}

func cachedLocation(v *WorkLocation) *WorkLocation {
	if v == nil || v.PDF != "" && !library.SafeLink(v.PDF) || v.Landing != "" && !library.SafeLink(v.Landing) {
		return nil
	}
	return &WorkLocation{ID: v.ID, DOI: v.DOI, Source: v.Source, Version: v.Version, License: v.License, Open: v.Open, Landing: v.Landing, PDF: v.PDF}
}

func cachedWork(w *OpenWork) *OpenWork {
	if w == nil || w.Retracted == "true" || w.Pulled == "true" {
		return nil
	}
	x := &OpenWork{RawID: w.RawID, RawDate: w.RawDate, Precision: w.Precision, Year: w.Year, Kind: w.Kind, PMID: w.PMID, PMCID: w.PMCID,
		RawPMID: w.RawPMID, RawPMCID: w.RawPMCID, AlternateTitle: w.AlternateTitle, AlternateDOI: w.AlternateDOI,
		PDF: w.PDF, TEI: w.TEI, Searchable: w.Searchable, Retracted: w.Retracted, Pulled: w.Pulled, AbstractIndex: w.AbstractIndex,
		Primary: cachedLocation(w.Primary), Best: cachedLocation(w.Best), LocationCount: w.LocationCount, Authors: w.Authors}
	for _, loc := range w.Locations {
		safe := cachedLocation(&loc)
		if safe == nil {
			return nil
		}
		x.Locations = append(x.Locations, *safe)
	}
	return x
}
