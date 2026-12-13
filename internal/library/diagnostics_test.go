// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRotatingDiagnostics(t *testing.T) {
	s := setup(t)
	if _, e := s.Example(); e != nil {
		t.Fatal(e)
	}
	before, e := s.Bundle(Export{Run: "s1", Audience: "local", Revision: s.Revision()})
	if e != nil {
		t.Fatal(e)
	}
	s.Profile = Defaults(true)
	dir := filepath.Join(s.Root, "diagnostics")
	secret := ID("untrusted")
	a := NewActivity("import/" + secret)
	if e = s.Diagnostic(a, 429); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "event-"+a.ID()))
	if e != nil || bytes.Contains(data, []byte(secret)) || !bytes.Contains(data, []byte("class=rate")) || !bytes.Contains(data, []byte("operation=write")) {
		t.Fatal("diagnostic contract", e)
	}
	v, e := s.Space()
	if e != nil || v.Diagnostics == 0 {
		t.Fatal(e)
	}
	unit := v.Diagnostics
	s.Profile.LogBytes = 2 * unit
	draft := filepath.Join(s.Root, "staging", "draft-temporary")
	if e = os.WriteFile(draft, []byte("work in progress"), 0600); e != nil {
		t.Fatal(e)
	}
	old := s.Now().Add(-9 * time.Hour)
	if e = os.Chtimes(draft, old, old); e != nil {
		t.Fatal(e)
	}
	release, e := s.Reserve(Growth{Journal: 32768, Staging: 4096})
	if e != nil {
		t.Fatal(e)
	}
	for _, status := range []int{200, 403, 409, 507, 500, 422} {
		if e = s.Diagnostic(NewActivity("simulate"), status); e != nil {
			t.Fatal(status, e)
		}
		if v, e := s.Space(); e != nil || v.Diagnostics > 2*unit || v.Pending == 0 {
			t.Fatal("rotation", v, e)
		}
	}
	if _, e := os.Stat(draft); e != nil {
		t.Fatal("rotating diagnostics removed active work")
	}
	release()
	now := s.Now()
	s.Now = func() time.Time { return now.Add(73 * time.Hour) }
	plan, e := s.Clean("")
	if e != nil || plan.ByClass["diagnostics"] != 2*unit {
		t.Fatal("expiry", plan, e)
	}
	if _, e = s.Clean(plan.Digest); e != nil {
		t.Fatal(e)
	}
	s.Profile.LogBytes = 0
	if e = s.Diagnostic(NewActivity("saveQuestion"), 201); e != nil {
		t.Fatal(e)
	}
	if list, e := os.ReadDir(dir); e != nil || len(list) != 0 {
		t.Fatal("diagnostics disabled")
	}
	if e = s.Diagnostic(Activity{}, 200); e != Invalid {
		t.Fatal("forged request")
	}
	if e = s.Diagnostic(NewActivity("context"), 999); e != Invalid {
		t.Fatal("status")
	}
	if kind := NewActivity("saveQuestion").operation; !strings.HasPrefix(kind, "save") {
		t.Fatal("missing action")
	}
	after, e := s.Bundle(before.Request)
	if e != nil || Digest(before) != Digest(after) {
		t.Fatal("saved data changed", e)
	}
}
