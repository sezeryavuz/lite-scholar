package provider

import (
	"context"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

type ScheduleRequest struct {
	Run      string `json:"run,omitempty"`
	Period   string `json:"period,omitempty"`
	Zone     string `json:"zone,omitempty"`
	Hour     int    `json:"hour"`
	Days     int    `json:"days,omitempty"`
	Attempts int    `json:"attempts,omitempty"`
}

type SchedulePreview struct {
	Proposed       library.Subscription `json:"proposed,omitempty"`
	Templates      []Template           `json:"templates,omitempty"`
	AutoRemaining  int                  `json:"automatic_attempts_left"`
	BytesRemaining int                  `json:"automatic_bytes_left"`
}

func scheduleScenario(v library.Subscription, q library.Question) Scenario {
	project := ""
	if slices.Contains(v.Allowed, "github") {
		project = q.Protocol["project"]
	}
	stack := ""
	if slices.Contains(v.Allowed, "stack") {
		stack = q.Protocol["stack"]
	}
	forum := ""
	if slices.Contains(v.Allowed, "discourse_demo") {
		forum = q.Protocol["forum"]
	}
	collection := ""
	if slices.Contains(v.Allowed, "oai_demo") {
		collection = q.Protocol["collection"]
	}
	academic := ""
	if slices.Contains(v.Allowed, "openalex") || slices.Contains(v.Allowed, "crossref") {
		academic = q.Protocol["academic"]
	}
	return Scenario{Academic: academic, Collection: collection, Forum: forum, Stack: stack, Project: project, Sources: v.Allowed, Base: v.Last, Scheduled: true, Bilingual: q.Protocol["bilingual"] == "true", TwoPages: q.Protocol["two_pages"] == "true", AttemptLimit: v.Attempts}
}

func (req ScheduleRequest) Preview(st *library.Store, l *policy.Ledger, actor string, now time.Time) (SchedulePreview, error) {
	var out SchedulePreview
	zone, err := time.LoadLocation(req.Zone)
	if err != nil || req.Zone == "" || req.Zone == "Local" || req.Hour < 0 || req.Hour > 23 || req.Attempts < 1 || req.Attempts > 48 || req.Days < 0 || req.Days > 30 || req.Period != "daily" && req.Period != "weekly" {
		return out, library.Invalid
	}
	if req.Days == 0 {
		req.Days = 30
	}
	r, err := st.Run(req.Run)
	if err != nil || r.Mode != "simulation" || r.Manual != nil || r.Tick != nil || actor == "" {
		return out, library.Denied
	}
	q, err := st.Question(r.Question)
	if err != nil {
		return out, err
	}
	state, err := l.Status()
	if err != nil || state.Hold > now.UnixMilli() {
		return out, library.Denied
	}
	// A fixed, separate calendar keeps the example repeatable. This never
	// changes the installation clock, receipt lifetimes or daily counters.
	next := time.Date(2026, 12, 14, req.Hour, 0, 0, 0, zone)
	v := library.Subscription{Owner: actor, Library: st.Library, Lineage: r.Lineage, SourceRun: r.ID, Last: r.ID, Zone: req.Zone, Period: req.Period, Attempts: min(req.Attempts, state.Limits.Attempts), Next: next.UTC(), Expires: next.AddDate(0, 0, req.Days).UTC(), ValidUntil: now.UTC().Add(time.Duration(req.Days) * 24 * time.Hour)}
	for _, source := range q.Sources {
		p, ok := Lookup(source)
		validUntil, err := time.Parse(time.DateOnly, p.Expires)
		reason := ""
		switch {
		case !ok || err != nil || !v.Expires.Before(validUntil) || !now.Before(validUntil) || p.Retention == "blocked":
			reason = "profile expired or blocked"
		case state.Operator.Routes[source].Disabled || state.Preferences[source].Disabled:
			reason = "switched off"
		case source == "openalex" && q.Protocol["academic"] == "location" || source == "crossref" && q.Protocol["academic"] == "notice":
			reason = "individual locations and notice targets require manual review"
		case source == "pmc" || source == "pmc_cloud" || source == "pmc_id":
			reason = "files and locations require manual review"
		case source == "hn_official" || source == "opencitations" || source == "github" && q.Protocol["project"] == "pin" || source == "stack" && q.Protocol["stack"] == "answers":
			reason = "context needs separate consent"
		case p.Access != "anonymous":
			reason = "requires contact, key or eligibility review"
		}
		if reason != "" {
			v.Excluded = append(v.Excluded, source+" · "+reason)
			continue
		}
		if validUntil.Before(v.ValidUntil) {
			v.ValidUntil = validUntil
		}
		v.Allowed = append(v.Allowed, source)
	}
	v.Policy = ScopeDigest(v.Allowed, now)
	if len(v.Allowed) == 0 || v.Policy == "" {
		return out, library.Denied
	}
	sc := scheduleScenario(v, q)
	sc.due = v.Next
	sc.progress = func(key string) (library.Progress, error) { return st.Progress(v.Lineage, key) }
	plan, err := sc.Preview()
	if err != nil {
		return out, err
	}
	return SchedulePreview{v, plan, state.Automatic, state.AutomaticBytes}, nil
}

func Step(ctx context.Context, st *library.Store, l *policy.Ledger, id, actor string, at time.Time, outages []string, sleep func(context.Context, time.Duration) error) (library.Run, error) {
	var empty library.Run
	v, err := st.Subscription(id, actor)
	if err != nil {
		return empty, err
	}
	r, err := st.Run(v.Last)
	if err != nil || v.Lineage != r.Lineage || r.Mode != "simulation" || v.Policy == "" || v.Policy != ScopeDigest(v.Allowed, st.Now()) {
		return empty, library.Denied
	}
	q, err := st.Question(r.Question)
	if err != nil {
		return empty, err
	}
	state, err := l.Status()
	if err != nil || state.Hold > st.Now().UnixMilli() || state.Automatic < 1 || state.AutomaticBytes < 1 {
		return empty, library.Denied
	}
	if at.IsZero() {
		at = v.Next
	}
	sc := scheduleScenario(v, q)
	sc.Offline = outages
	sc.due = at
	// Try the other approved variant after a tick that could fund only one
	// start on that host. Ignore unrelated runs, replays and manual priorities.
	if sc.Bilingual {
		sc.lastAttempt, err = scheduledAttempts(st, v, r)
		if err != nil {
			return empty, err
		}
	}
	sc.progress = func(key string) (library.Progress, error) { return st.Progress(v.Lineage, key) }
	if _, err = sc.Preview(); err != nil {
		return empty, err
	}
	for _, id := range v.Allowed {
		p, ok := Lookup(id)
		if !ok || p.Access != "anonymous" || p.Retention == "blocked" || at.UTC().Format(time.DateOnly) >= p.Expires || !slices.Contains(q.Sources, id) {
			return empty, library.Denied
		}
	}
	tick, n, err := st.StartTick(v, at, state.Automatic)
	if err != nil {
		return empty, err
	}
	sc.tick = &tick
	sc.AttemptLimit = n
	sc.excluded = v.Excluded
	sc.allowed = func() bool { return st.Authorized(v, tick) && v.Policy == ScopeDigest(v.Allowed, st.Now()) }
	return sc.Discover(ctx, st, l, q, st.Now, sleep)
}

// A step that never started a request must not reset priority. An approved
// calendar contains at most 30 daily occurrences, including empty steps.
func scheduledAttempts(st *library.Store, v library.Subscription, r library.Run) (map[string]string, error) {
	pending := map[string]bool{}
	for _, id := range v.Allowed {
		if IntervalMS(id) >= 60000 {
			pending[id] = true
		}
	}
	out := map[string]string{}
	for i := 0; i < 30 && len(pending) > 0 && r.Tick != nil && r.Tick.ID == v.ID; i++ {
		if r.Lineage != v.Lineage || r.Mode != "simulation" {
			return nil, library.Damaged
		}
		for _, c := range r.Sources {
			if pending[c.Source] && !c.Preserved && c.Attempts > 0 && c.Route != "" {
				out[c.Source] = c.Route
				delete(pending, c.Source)
			}
		}
		if len(pending) == 0 || r.Base == "" || r.Base == v.SourceRun {
			break
		}
		var err error
		if r, err = st.Run(r.Base); err != nil {
			return nil, err
		}
	}
	return out, nil
}
