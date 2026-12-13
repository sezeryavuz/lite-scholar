// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestProjectRefreshRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"github"}}
	st, l, c, q := simulator(t, sc.Sources)
	one, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || one.FixturePhase != "initial" || !one.Complete || one.Observations[0].Fields["project_state"] != "public" {
		t.Fatal("initial", e)
	}
	sc.Base = one.ID
	sc.Offline = sc.Sources
	c.t = c.t.Add(3 * time.Minute)
	failed, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || failed.FixturePhase != "refresh" || failed.Complete {
		t.Fatal("unexpected complete outage", e)
	}
	sc.Base, sc.Offline, sc.Resume = failed.ID, nil, true
	c.t = c.t.Add(5 * time.Minute)
	resumed, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil || resumed.FixturePhase != "refresh" || !resumed.Complete || len(resumed.Observations) != 1 || resumed.Observations[0].Fields["project_state"] != "archived" {
		t.Fatal("refresh recovery replayed the first observation", e, resumed.Status)
	}
}
func TestProjectInitialRecovery(t *testing.T) {
	sc := Scenario{Sources: []string{"github"}, Offline: []string{"github"}}
	st, l, c, q := simulator(t, sc.Sources)
	for i := 0; i < 3; i++ {
		if i == 2 {
			sc.Offline = nil
		}
		r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
		if e != nil || r.FixturePhase != "initial" || r.Complete != (i == 2) {
			t.Fatal("incorrect sample", i, e)
		}
		if i == 2 && (len(r.Observations) != 1 || r.Observations[0].Fields["project_state"] != "public") {
			t.Fatal("unexpected refresh")
		}
		sc.Base, sc.Resume = r.ID, true
		c.t = c.t.Add(6 * time.Minute)
	}
}
func TestProjectUnknownPhase(t *testing.T) {
	sc := Scenario{Sources: []string{"github"}}
	st, l, c, q := simulator(t, sc.Sources)
	r, e := sc.Discover(t.Context(), st, l, q, c.now, c.advance)
	if e != nil {
		t.Fatal(e)
	}
	sc.Resume, sc.Base = true, r.ID
	for _, tc := range []struct {
		phase, base string
		err         error
	}{
		{"", "", nil}, {"", "old", library.Conflict}, {"missing", "", library.Damaged},
	} {
		r.FixturePhase, r.Base = tc.phase, tc.base
		if _, e = st.DB.Exec("update run set content=? where id=?", library.JSON(r), r.ID); e != nil {
			t.Fatal(e)
		}
		if _, e = sc.ForRecovery(st); e != tc.err {
			t.Error("unknown phase", e)
		}
	}
	if status, e := l.Status(); e != nil || status.Used.Attempts != 1 {
		t.Error("recovery added a request")
	}
}
