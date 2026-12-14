// SPDX-License-Identifier: Apache-2.0
package library

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelectedOriginal(t *testing.T) {
	s := setup(t)
	original := []byte("Fictional archive original")
	input := Input{Meta: Edition{Title: "Field reports", Source: "archive", Native: "example-10", Version: "2", Rights: ExampleRights()}, Original: original, Text: []byte("A report.")}
	lookup := func(st *Store) (Edition, error) {
		return st.SelectedOriginal("archive", "example-10", "2", Hash(original))
	}
	if _, e := lookup(s); e != Missing {
		t.Fatal(e)
	}
	for _, h := range []string{"", strings.ToUpper(Hash(original)), strings.Repeat("g", 64)} {
		if _, e := s.SelectedOriginal("archive", "example-10", "2", h); e != Invalid {
			t.Fatal(e)
		}
	}
	foreign := input
	foreign.Meta.Source = "local"
	other, e := s.Import([]Input{foreign})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = lookup(s); e != Missing {
		t.Fatal("crossed source boundary", e)
	}
	a, e := s.Import([]Input{input})
	if e != nil {
		t.Fatal(e)
	}
	if v, e := lookup(s); e != nil || v.ID != a[0].ID {
		t.Fatal("wrong target", e)
	}
	if _, e := s.SelectedOriginal("archive", "example-10", "3", Hash(original)); e != Missing {
		t.Fatal("wrong version")
	}
	testLedger(t, s.Root)
	dir := t.TempDir()
	backup := filepath.Join(dir, "saved")
	digest, e := s.Backup(backup)
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(dir, "restored")
	if e = Restore(backup, root, digest, []string{a[0].ID}); e != nil {
		t.Fatal(e)
	}
	st, e := Open(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if _, e = lookup(st); e != Denied {
		t.Error("restored without acquisition block", e)
	}
	if _, e = st.Read(other[0].ID, true); e != nil {
		t.Error("lost separately retained bytes", e)
	}
	input.Meta.Title = "Alternate title"
	if _, e = s.Import([]Input{input}); e != nil {
		t.Fatal(e)
	}
	if _, e = lookup(s); e != Conflict {
		t.Error("ambiguous target", e)
	}
	if e = s.Revoke(a[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = lookup(s); e != Denied {
		t.Error("alternate acquisition bypassed denial")
	}
}

func TestOriginalRightsBeforeReuse(t *testing.T) {
	for _, reason := range []string{"expired", "not retrievable", "not discoverable"} {
		s := setup(t)
		at := s.Now()
		s.Now = func() time.Time { return at }
		r := ExampleRights()
		switch reason {
		case "expired":
			r.Until = at.Add(time.Hour).UTC().Format(time.RFC3339)
		case "not retrievable":
			r.Retrieve = false
		case "not discoverable":
			r.Discover = false
		}
		b := []byte("sample")
		if _, e := s.Import([]Input{{Meta: Edition{Title: "Ink", Source: "archive", Native: "example-10", Version: "2", Rights: r}, Original: b, Text: b}}); e != nil {
			t.Fatal(e)
		}
		at = at.Add(2 * time.Hour)
		if _, e := s.SelectedOriginal("archive", "example-10", "2", Hash(b)); e != Denied {
			t.Error(reason, e)
		}
	}
}
