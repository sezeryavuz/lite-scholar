package provider

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func scheduledExample(t *testing.T) (*library.Store, *policy.Ledger, *fakeTime, library.Subscription) {
	t.Helper()
	sc := Scenario{Sources: []string{"crossref", "openalex", "trt", "mit", "datacite", "pmc"}, Copy: true, Bilingual: true}
	st, l, clock, q := simulator(t, sc.Sources)
	q.Previous = q.ID
	q.ID = ""
	q.Protocol = map[string]string{"bilingual": "true"}
	q, err := st.Save(q)
	if err != nil {
		t.Fatal(err)
	}
	base, err := sc.Discover(t.Context(), st, l, q, clock.now, clock.advance)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := l.Status()
	req := ScheduleRequest{Run: base.ID, Period: "daily", Zone: "Europe/Istanbul", Hour: 8, Attempts: 7}
	preview, e := req.Preview(st, l, "one", clock.now())
	if e != nil || len(preview.Proposed.Excluded) != 1 || len(preview.Templates) != 12 || preview.Proposed.Next.Hour() != 5 {
		t.Fatal(e, preview.Proposed, len(preview.Templates))
	}
	after, _ := l.Status()
	if before.Used != after.Used {
		t.Fatal("preview consumed an attempt")
	}
	tr := false
	for _, x := range preview.Templates {
		if x.File {
			t.Fatal("file in schedule")
		}
		if x.Query.Language == "tr" {
			tr = true
		}
	}
	if !tr {
		t.Fatal("missing Turkish variant")
	}
	v, err := st.Register(preview.Proposed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.Register(preview.Proposed); err == nil {
		t.Fatal("duplicate grant")
	}
	return st, l, clock, v
}

func TestScheduledManualFloor(t *testing.T) {
	st, l, clock, sub := scheduledExample(t)
	before, _ := l.Status()
	if _, e := Step(t.Context(), st, l, sub.ID, "stranger", time.Time{}, nil, clock.advance); e == nil {
		t.Fatal("wrong actor")
	}
	if _, e := Step(t.Context(), st, l, sub.ID, "one", sub.Next.Add(-1), nil, clock.advance); e == nil {
		t.Fatal("too early")
	}
	if _, e := Step(t.Context(), st, l, sub.ID, "one", sub.Expires, nil, clock.advance); e == nil {
		t.Fatal("expired")
	}
	for day := 0; day < 14; day++ {
		run, e := Step(t.Context(), st, l, sub.ID, "one", time.Time{}, nil, clock.advance)
		if e != nil || run.Tick == nil || run.Question == "" || run.Tick.ID != sub.ID || run.Complete {
			t.Fatal(day, e)
		}
		if day == 0 {
			gaps := 0
			for _, c := range run.Sources {
				if (c.Source == "mit" || c.Source == "trt") && c.Status == "partial" && c.Attempts == 0 {
					due, err := time.Parse(time.RFC3339, strings.TrimPrefix(c.Reason, "spacing beyond deadline · next permitted "))
					if err != nil || !due.After(clock.now().Add(5*time.Hour)) || due.After(clock.now().Add(6*time.Hour)) {
						t.Fatal("wrong cooldown", c.Reason)
					}
					gaps++
				}
			}
			if gaps != 2 {
				t.Fatal("feed cooldown ignored")
			}
		}
		v, e := st.Subscription(sub.ID, "one")
		if e != nil || v.Last != run.ID || v.Flight != "" {
			t.Fatal("uncommitted", e)
		}
	}
	after, _ := l.Status()
	if after.Used.Auto != 96 || after.Automatic != 0 || after.Used.Files != before.Used.Files || after.Reset != before.Reset || after.Used.Attempts-before.Used.Attempts != 96 {
		t.Fatal(after.Used, before.Used)
	}
	if _, e := Step(t.Context(), st, l, sub.ID, "one", time.Time{}, nil, clock.advance); e == nil {
		t.Fatal("manual reserve")
	}
	t.Log("14 simulated occurrences · 96 automated starts · 0 file transfers · UTC window unchanged")
}
func TestScheduleRevokeInFlight(t *testing.T) {
	st, l, c, v := scheduledExample(t)
	c.t = c.t.Add(time.Minute)
	interrupted := false
	hook := func(ctx context.Context, d time.Duration) error {
		if !interrupted {
			interrupted = true
			if _, e := st.ControlSubscription(v.ID, "one", "revoke"); e != nil {
				t.Fatal(e)
			}
		}
		return c.advance(ctx, d)
	}
	r, e := Step(t.Context(), st, l, v.ID, "one", v.Next.AddDate(0, 0, 10), nil, hook)
	after, _ := l.Status()
	current, _ := st.Subscription(v.ID, "one")
	if e != nil || !interrupted || after.Used.Auto != 1 || current.State != "revoked" || current.Grant != "" || current.Flight != "" || r.Complete || current.Next.Sub(v.Next) != 11*24*time.Hour {
		t.Fatal("revocation", e, after.Used, current)
	}
	if _, e := st.ControlSubscription(v.ID, "one", "resume"); e == nil {
		t.Fatal("revived")
	}
}
func TestScheduleInterrupted(t *testing.T) {
	st, l, c, v := scheduledExample(t)
	tick, _, e := st.StartTick(v, v.Next, 48)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := st.StartTick(v, v.Next, 48); e == nil {
		t.Fatal("duplicate admission")
	}
	root := st.Root
	st.Close()
	st, e = library.Open(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	st.Now = c.now
	u, _ := st.Subscription(v.ID, "one")
	if st.Authorized(v, tick) || u.State != "paused" || u.Flight != "" || !u.Next.After(v.Next) {
		t.Fatal("restart", u)
	}
	if _, e = Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance); e == nil {
		t.Fatal("ran while paused")
	}
	if _, e = st.ControlSubscription(v.ID, "one", "resume"); e != nil {
		t.Fatal(e)
	}
	c.t = v.ValidUntil
	if _, e = Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance); e == nil {
		t.Fatal("wall expiry")
	}
}

func TestLateIndexAndTies(t *testing.T) {
	st, l, c, v := scheduledExample(t)
	first, e := Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance)
	if e != nil {
		t.Fatal(e)
	}
	cross := func(r library.Run) library.Progress {
		for _, w := range r.Windows {
			if w.Basis == "index" {
				return w
			}
		}
		t.Fatal("missing index")
		return library.Progress{}
	}
	old := cross(first)
	if old.Through != "2026-12-13" || len(old.Ties) != 2 || old.Hi != "2026-12-13T06:00:00Z" {
		t.Fatal(old)
	}
	c.t = c.t.Add(24 * time.Hour)
	interrupted, e := Step(t.Context(), st, l, v.ID, "one", time.Time{}, []string{"crossref"}, c.advance)
	if e != nil || cross(interrupted).Gap == "" {
		t.Fatal("missed outage", e)
	}
	last, e := st.Progress(first.Lineage, old.Route)
	if e != nil || last.Run != first.ID {
		t.Fatal("advanced over failure", e, last)
	}
	c.t = c.t.Add(24 * time.Hour)
	recovered, e := Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance)
	if e != nil {
		t.Fatal(e)
	}
	found := cross(recovered)
	if found.Previous != first.ID || found.From != "2026-12-11" || found.Through != "2026-12-15" || len(found.Ties) != 3 {
		t.Fatal(found)
	}
	changes, e := st.Compare(interrupted, recovered)
	if e != nil {
		t.Fatal(e)
	}
	late := 0
	for _, x := range changes {
		if x.Kind == "older newly found" {
			late++
		}
	}
	if late != 1 {
		t.Fatal("late deposit", changes)
	}
	t.Log("One late deposit, 48-hour overlap, all three high-water identifiers saved")
}

func TestChangedPolicyNeedsAnotherReview(t *testing.T) {
	st, l, c, v := scheduledExample(t)
	policyBefore := registry
	t.Cleanup(func() { registry = policyBefore })
	registry = strings.Replace(registry, "No abstracts or Plus", "Changed terms", 1)
	if v.Policy == "" || v.Policy == ScopeDigest(v.Allowed, c.t) {
		t.Fatal("changed policy went unnoticed")
	}
	initial, _ := l.Status()
	if _, e := Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance); e == nil {
		t.Fatal("silently reused grant")
	}
	after, _ := l.Status()
	reloaded, e := st.Subscription(v.ID, "one")
	if e != nil || initial.Used != after.Used || reloaded.Next != v.Next || reloaded.Flight != "" {
		t.Fatal("shifted counters", e)
	}
	registry = policyBefore
	if _, e = Step(t.Context(), st, l, v.ID, "one", time.Time{}, nil, c.advance); e != nil {
		t.Fatal("same policy", e)
	}
}
