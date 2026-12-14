// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

func TestReceiptSurvivesCleanupAndRestart(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	start := time.Now().UTC().Add(time.Minute).Truncate(time.Second).Add(800 * time.Millisecond)
	now := start
	clock := func() time.Time { return now }
	st.Now = clock
	c.app.Ledger.Now = clock
	const path = "searches/q1/runs"
	const key = "retry-after-restart"
	const body = `{"mode":"local","revision":3}`
	original := c.do(path, key, body)
	if original.Code != 202 {
		t.Fatal("initial request", original.Code)
	}
	revision := st.Revision()
	export := library.Export{Run: "s1", Audience: "local", Revision: revision}
	before, err := st.Bundle(export)
	if err != nil {
		t.Fatal(err)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if e := st.DB.QueryRow("select count(*) from " + table).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	counts := map[string]int{}
	for _, table := range []string{"run", "event", "edition", "jobs", "question"} {
		counts[table] = count(table)
	}
	if count("receipt") != 1 || counts["jobs"] != 1 {
		t.Fatal("expected one job")
	}
	file := filepath.Join(st.Root, "staging", "transfer-orphan")
	if err = os.WriteFile(file, []byte("temporary"), 0600); err != nil {
		t.Fatal(err)
	}
	now = start.Add(23 * time.Hour)
	c.app.Maintain()
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("abandoned transfer retained")
	}
	if count("receipt") != 1 {
		t.Fatal("premature receipt expiry")
	}
	c.app.Ledger.Close()
	st.Close()
	st, err = library.Open(st.Root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Now = clock
	ledger, err := policy.Open(st.Root, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	c.app = New(st, ledger, origin)
	if c.do(path, key, body).Code != 401 {
		t.Fatal("session survived restart")
	}
	c.token = c.app.issue(Principal{Actor: "api", Role: "reviewer", Library: st.Library, Expiry: now.Add(2 * time.Hour), Scopes: []string{"search:local"}})
	for _, elapsed := range []time.Duration{23 * time.Hour, 24*time.Hour - time.Nanosecond} {
		now = start.Add(elapsed)
		c.app.Maintain()
		w := c.do(path, key, `{ "revision":3, "mode":"local" }`)
		if w.Code != 202 || w.Body.String() != original.Body.String() {
			t.Fatal("receipt replay", elapsed, w.Code)
		}
		if conflict := c.do(path, key, `{"mode":"local","revision":4}`); conflict.Code != 409 {
			t.Fatal("different payload", conflict.Code)
		}
	}
	now = start.Add(24*time.Hour + time.Second)
	c.app.Maintain()
	if count("receipt") != 0 {
		t.Fatal("receipt still present")
	}
	for name, want := range counts {
		if n := count(name); n != want {
			t.Fatal(name, n, want)
		}
	}
	after, err := st.Bundle(export)
	if err != nil || st.Revision() != revision || !bytes.Equal(library.Canonical(before), library.Canonical(after)) {
		t.Fatal("saved data changed", err)
	}
	if next := c.do(path, key, body); next.Code != 202 || next.Body.String() == original.Body.String() || count("jobs") != 2 {
		t.Fatal("new request after expiry", next.Code)
	}
}
