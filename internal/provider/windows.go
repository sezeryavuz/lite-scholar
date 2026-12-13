package provider

import (
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func routeKey(t Template) (string, string) {
	q := t.Query
	basis := q.Clock
	if basis == "" {
		switch {
		case q.Op == "feed":
			basis = "latest"
		case q.From != "" && q.Provider == "hn_search":
			basis = "creation"
		case q.Provider == "openaire":
			// Only publication years are exposed. A completed page does not
			// establish a daily watermark or rule out a late index event.
			basis = "sample"
		case q.From != "" && q.Op == "search":
			basis = "publication"
		default:
			basis = "sample"
		}
	}
	q.Page = 0
	q.Cursor = ""
	q.From = ""
	q.To = ""
	q.Clock = basis
	return library.Digest([]any{Version, q}), basis
}

// The synthetic calendar uses the last closed UTC day as a frozen upper
// bound. The installation ledger always uses its own trusted clock.
func (sc Scenario) rolling(templates []Template) ([]Template, error) {
	if !sc.Scheduled || sc.due.IsZero() {
		return templates, nil
	}
	var out, older []Template
	upper := sc.due.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	for _, t := range templates {
		q := t.Query
		if q.Op != "search" && !(q.Provider == "stack" && q.Op == "title") && !(q.Provider == "oai_demo" && q.Op == "pages") {
			out = append(out, t)
			continue
		}
		q.To = upper.Format(time.DateOnly)
		q.From = upper.AddDate(0, 0, -29).Format(time.DateOnly)
		switch q.Provider {
		case "crossref", "datacite", "zenodo", "stack", "oai_demo":
			if q.Provider == "crossref" {
				q.Clock = "index"
			} else if q.Provider == "oai_demo" {
				q.Clock = "datestamp"
			} else if q.Clock == "publication" && q.Provider == "zenodo" {
				q.From = upper.AddDate(0, 0, -6).Format(time.DateOnly)
				break
			} else {
				q.Clock = "updated"
			}
			key, _ := routeKey(Template{Query: q})
			if sc.progress != nil {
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
		case "openaire":
			// Two previous publication years plus the last closed UTC day.
			// The API can only filter by year. Do not claim an index watermark.
			q.From = upper.AddDate(-2, 0, 0).Format("2006") + "-01-01"
		case "openalex":
			q.Clock = "publication"
			backup := q
			backup.Clock = "older"
			days := 30 + 30*(upper.YearDay()%12)
			backup.To = upper.AddDate(0, 0, -days).Format(time.DateOnly)
			backup.From = upper.AddDate(0, 0, -days-29).Format(time.DateOnly)
			extra, e := Translate(backup)
			if e != nil {
				return nil, e
			}
			older = append(older, extra)
		case "hn_search":
			q.Clock = "creation"
			q.Op = "newest"
			q.From = upper.AddDate(0, 0, -6).Format(time.DateOnly)
		default:
			out = append(out, t)
			continue
		}
		updated, e := Translate(q)
		if e != nil {
			return nil, e
		}
		out = append(out, updated)
	}
	return sc.orderLongCadence(append(out, older...)), nil
}

// Keep source order and both reviewed requests. A closed search window
// on one host does not advance either language on another. Each language
// has its own clock, checkpoints and gaps.
func (sc Scenario) orderLongCadence(templates []Template) []Template {
	if !sc.Scheduled || !sc.Bilingual || len(sc.lastAttempt) == 0 {
		return templates
	}
	for i := 1; i < len(templates); i++ {
		left, right := templates[i-1], templates[i]
		l, r := left.Query, right.Query
		if left.Cadence < time.Minute || right.Cadence < time.Minute || l.Provider != r.Provider || l.Op != r.Op || l.Language != "en" || r.Language != "tr" || l.Clock != r.Clock || left.Host != right.Host {
			continue
		}
		first, _ := routeKey(left)
		if sc.lastAttempt[l.Provider] == first {
			templates[i-1], templates[i] = right, left
		}
	}
	return templates
}
