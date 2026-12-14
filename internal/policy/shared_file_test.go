// SPDX-License-Identifier: Apache-2.0
package policy

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSharedLedger(t *testing.T) {
	root := t.TempDir()
	l, c, req := openClock(t, root)
	spend(t, l, req)
	l.Close()
	path := filepath.Join(root, "admission.sqlite")
	alias := filepath.Join(t.TempDir(), "other")
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Link(path, alias); e != nil {
		t.Fatal(e)
	}
	if l, e := Open(root, c.now); e == nil {
		l.Close()
		t.Fatal("shared admission database accepted")
	}
	if got, e := os.ReadFile(alias); e != nil || !bytes.Equal(got, raw) {
		t.Fatal("shared history changed")
	}
	if e = os.Remove(alias); e != nil {
		t.Fatal(e)
	}
	l, e = Open(root, c.now)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if view, e := l.Status(); e != nil || view.Used.Attempts != 1 {
		t.Fatal("lost debit", e)
	}
}
