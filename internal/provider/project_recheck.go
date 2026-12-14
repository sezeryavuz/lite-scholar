// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func projectTemplates(sc Scenario) ([]Template, error) {
	q := Query{Provider: "github", ID: demoProject, Op: sc.Project}
	switch sc.Project {
	case "":
		q.ID, q.Op, q.Terms = "", "repositories", "environmental-sensors"
	case "issues":
		q.Terms = "sensor"
	case "since":
		q.From, q.To, q.Clock = "2026-12-01", "2026-12-10", "updated"
		if sc.Scheduled && !sc.due.IsZero() {
			upper := sc.due.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
			q.From, q.To = upper.AddDate(0, 0, -29).Format(time.DateOnly), upper.Format(time.DateOnly)
			if sc.progress != nil {
				key, _ := routeKey(Template{Query: q})
				last, e := sc.progress(key)
				if e != nil {
					return nil, e
				}
				if last.Through != "" {
					prev, e := time.Parse(time.DateOnly, last.Through)
					if e != nil || prev.After(upper) {
						return nil, library.Denied
					}
					q.From = prev.AddDate(0, 0, -2).Format(time.DateOnly)
				}
			}
		}
	case "releases":
	case "pin":
		if sc.Scheduled {
			return nil, library.Denied
		}
		q.Op = "releases"
	default:
		return nil, library.Invalid
	}
	initial, e := Translate(q)
	if e != nil {
		return nil, e
	}
	templates := []Template{initial}
	if sc.Project == "pin" {
		q.Op, q.Tag = "tag", demoTag
		templates = append(templates, mustTemplate(q))
	}
	return templates, nil
}

// Only revalidate one exact page of an authorized authored release. An empty
// 304 reply cannot on its own identify a release or resurrect a lost right.
// No raw response header, body or separate cache entry survives a run.
type releaseCheck struct {
	at          time.Time
	fingerprint string
	observation library.Observation
	hit         library.Hit
}

func (p releaseCheck) validator() string {
	if p.at.IsZero() {
		return ""
	}
	return library.Digest([]string{"release-page/1", p.fingerprint, p.at.UTC().Format(http.TimeFormat)})
}

func releaseValidator(t Template, h http.Header, now time.Time) string {
	if t.Query.Provider != "github" || t.Query.Op != "releases" || t.Query.Page != 0 || h.Get("Vary") != "" || len(h.Values("Set-Cookie")) != 0 {
		return ""
	}
	cc := strings.ToLower(strings.Join(h.Values("Cache-Control"), ","))
	if strings.Contains(cc, "no-store") || strings.Contains(cc, "private") {
		return ""
	}
	raw, ok := singleHeader(h, "Last-Modified")
	at, e := time.Parse(http.TimeFormat, raw)
	if !ok || e != nil || at.After(now) || at.Format(http.TimeFormat) != raw {
		return ""
	}
	return (releaseCheck{at: at, fingerprint: library.Digest(t)}).validator()
}

func releaseTime(t Template, previous library.Run) releaseCheck {
	key := library.Digest(t)
	if t.Query.Provider != "github" || t.Query.Op != "releases" || t.Query.Page != 0 {
		return releaseCheck{}
	}
	for _, c := range previous.Sources {
		if c.Fingerprint != key || c.Source != "github" || c.Operation != "releases" || c.Validator == "" || c.Status != "ok" || c.Next != "" || c.Observed != 1 {
			continue
		}
		for _, o := range previous.Observations {
			if o.Route != key || o.Provider != "github" || o.Kind != "releases" || o.Fields["project"] != t.Query.ID {
				continue
			}
			at, e := time.Parse(time.RFC3339, o.Updated)
			if e != nil || at.Nanosecond() != 0 {
				continue
			}
			check := releaseCheck{at: at.UTC(), fingerprint: key, observation: o}
			if check.validator() != c.Validator {
				continue
			}
			for _, hit := range previous.Hits {
				if hit.Edition == o.Edition && hit.Native == o.Native && hit.Source == "github" {
					check.hit = hit
					return check
				}
			}
		}
	}
	return releaseCheck{}
}

func (x *simulationState) checkRelease(t Template) time.Time {
	r := x.release
	if r.at.IsZero() || r.at.After(x.now()) || library.Digest(t) != r.fingerprint {
		return time.Time{}
	}
	m, e := x.store.Edition(r.hit.Edition)
	if e != nil || !m.Rights.Discover || m.Source != "github" || m.Native != r.hit.Native || m.Kind != "releases" || m.Version != r.observation.Fields["tag"] || m.Link != r.observation.Fields["link"] {
		return time.Time{}
	}
	return r.at
}

func (x *simulationState) reuseRelease(t Template, c library.Coverage) library.Coverage {
	r := x.release
	if c.Status != "partial" || c.Validator == "" || c.Validator != r.validator() || x.checkRelease(t).IsZero() {
		return c
	}
	x.lists["github"] = append(x.lists["github"], r.hit)
	x.run.Observations = append(x.run.Observations, r.observation)
	c.Status, c.Reason, c.Cache, c.Observed = "ok", "release list unchanged · retained original observation", "revalidated saved pointer", 1
	return c
}

func (x *simulationState) selectedRelease(q Query) (library.Edition, error) {
	var selected library.Edition
	for _, o := range x.run.Observations {
		if o.Provider != "github" || o.Kind != "releases" || o.Fields["tag"] != q.Tag || o.Fields["project"] != q.ID {
			continue
		}
		m, e := x.store.Edition(o.Edition)
		if e != nil || !m.Rights.Discover || m.Source != "github" || m.Kind != "releases" || m.Version != q.Tag || selected.ID != "" {
			return library.Edition{}, library.Denied
		}
		selected = m
	}
	if selected.ID == "" {
		return selected, library.Missing
	}
	return selected, nil
}

func (x *simulationState) bindTag(t Template, p Page) error {
	m, e := x.selectedRelease(t.Query)
	if e != nil || len(p.Items) != 1 || p.Status != "ok" {
		return library.Conflict
	}
	r := p.Items[0]
	if r.Project == nil || r.Project.Project != t.Query.ID || r.Project.Tag != t.Query.Tag || r.Link != m.Link {
		return library.Conflict
	}
	o := observation(t, m, r, 0, x.now())
	o.Kind = "tag"
	o.Reason = "selected release tag · " + r.Project.State
	x.run.Observations = append(x.run.Observations, o)
	return nil
}
