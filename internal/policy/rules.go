package policy

import (
	"regexp"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Bound is an installation policy loaded by the operator, independent of
// browser preferences. An omitted limit inherits the product ceiling.
type Bound struct {
	Limits *Limits         `json:"limits,omitempty"`
	Routes map[string]Rule `json:"routes,omitempty"`
}
type Rule struct {
	Disabled  bool `json:"disabled,omitempty"`
	PerRun    int  `json:"per_run,omitempty"`
	SpacingMS int  `json:"spacing_ms,omitempty"`
	Bytes     int  `json:"bytes,omitempty"`
	Daily     int  `json:"daily,omitempty"`
}

var validName = regexp.MustCompile("^[a-z][a-z0-9_]{0,39}$")

func (b Bound) Valid() bool {
	if b.Limits != nil && !b.Limits.Valid() {
		return false
	}
	for name, r := range b.Routes {
		if !validName.MatchString(name) || r.PerRun < 0 || r.SpacingMS < 0 || r.SpacingMS > 86400000 || r.Daily < 0 || r.Bytes < 0 {
			return false
		}
	}
	return true
}
func (b Bound) clamp(l Limits) Limits {
	if b.Limits != nil {
		l = l.Clamp(*b.Limits)
	}
	return l.Clamp(Default())
}
func (l *Ledger) SetOperator(b Bound) error {
	if !b.Valid() {
		return library.Invalid
	}
	return l.change(func(s *state, _ time.Time) error { s.Operator = b; return nil })
}
func (l *Ledger) SetRoute(id string, disabled bool, interval int) error {
	if !validName.MatchString(id) || interval < 0 || interval > 86400000 {
		return library.Invalid
	}
	return l.change(func(s *state, _ time.Time) error {
		if s.Preferences == nil {
			s.Preferences = map[string]Rule{}
		}
		s.Preferences[id] = Rule{Disabled: disabled, SpacingMS: interval}
		return nil
	})
}
func (l *Ledger) ResetPreferences() error {
	return l.change(func(s *state, _ time.Time) error { s.Limits = Default(); s.Preferences = nil; return nil })
}

// Allocation returns the shared per-run pool. It grants no access.
func Allocation(route string, feed bool) (string, int) {
	if feed {
		return "feeds", 3
	}
	switch route {
	case "openalex", "openalex_key":
		return "works", 8
	case "crossref", "crossref_polite":
		return "doi", 8
	case "hn_search":
		return "topic", 4
	case "hn_official":
		return "context", 16
	case "discourse_demo", "nasa", "mit", "trt", "tubitak", "w3c":
		return "feeds", 3
	case "pmc_id", "pmc_cloud", "arxiv", "pubmed", "trdizin", "datacite", "zenodo", "europepmc", "unpaywall", "opencitations", "github", "stack", "openml", "doaj", "oai_demo", "openaire":
		return "flexible", 9
	}
	return route, 48
}

// Spacing is the operation's effective cadence before host cooldowns.
// Polite queries allow up to three starts per second after a separate
// choice. Round up to whole milliseconds. A plain request cannot opt in.
func Spacing(a Request, operator, preference Rule) time.Duration {
	base := a.Interval
	if a.ReviewedContact && a.Route == "crossref_polite" && a.Host == "api.crossref.org" && a.Interval == time.Second && preference.SpacingMS > 0 {
		base = 334 * time.Millisecond
	}
	return max(base, time.Duration(max(operator.SpacingMS, preference.SpacingMS))*time.Millisecond)
}

func apply(a *Request, rule Rule, usage Usage) error {
	if rule.Disabled {
		return deny("source disabled")
	}
	if rule.PerRun > 0 {
		a.RouteCap = min(a.RouteCap, rule.PerRun)
	}
	if rule.Daily > 0 && usage.Attempts+usage.Files >= rule.Daily {
		return deny("provider day")
	}
	if rule.Bytes > 0 {
		a.Bytes = min(a.Bytes, rule.Bytes)
	}
	return nil
}
