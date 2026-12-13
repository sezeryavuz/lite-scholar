// SPDX-License-Identifier: Apache-2.0
package document

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Construct small, benign boundary cases with real object offsets and a
// matching page tree. No damaged third-party samples or network URLs.
func safetyPDF(pages int, size string, attachment bool) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var offsets []int
	add := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	extra := ""
	if attachment {
		extra = fmt.Sprintf(" /Names << /EmbeddedFiles << /Names [(notes.txt) %d 0 R] >> >>", pages+3)
	}
	add("<< /Type /Catalog /Pages 2 0 R" + extra + " >>")
	var kids strings.Builder
	for i := 0; i < pages; i++ {
		fmt.Fprintf(&kids, "%d 0 R ", i+3)
	}
	add(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String()))
	for range pages {
		add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 " + size + "] /Resources << >> >>")
	}
	if attachment {
		add(fmt.Sprintf("<< /Type /Filespec /F (notes.txt) /EF << /F %d 0 R >> >>", pages+4))
		add("<< /Type /EmbeddedFile /Length 4 >>\nstream\ntest\nendstream")
	}
	pos := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, n := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, pos)
	return b.Bytes()
}

func TestHelperBoundary(t *testing.T) {
	helper, _ := filepath.Abs("../../bin/lite-pdf")
	if _, e := os.Stat(helper); e != nil {
		if os.Getenv("REQUIRE_PDF") == "1" {
			t.Fatal(e)
		}
		t.Skip("build the isolated PDF reader first")
	}
	tmp := t.TempDir()
	sibling := filepath.Join(tmp, "lite-sibling.canary")
	if e := os.WriteFile(sibling, []byte("local test data"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, arg string
		input     []byte
		exit      int
	}{
		{"sibling", "check-sibling", nil, 0},
		{"empty page", "0", safetyPDF(1, "612 792", false), 0},
		{"page limit", "0", safetyPDF(200, "612 792", false), 0},
		{"too many pages", "0", safetyPDF(201, "612 792", false), 18},
		{"embedded file", "0", safetyPDF(1, "612 792", true), 17},
		{"huge dimensions", "1", safetyPDF(1, "15000 50000", false), 20},
		{"wrong page", "2", safetyPDF(1, "612 792", false), 18},
		{"bad selector", "abc", safetyPDF(1, "612 792", false), 1},
		{"truncated", "1", []byte("%PDF-1.7\n"), 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, helper, tc.arg)
			cmd.Env = []string{"LANG=C"}
			cmd.Dir = tmp
			cmd.Stdin = bytes.NewReader(tc.input)
			out, e := cmd.Output()
			if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || (e == nil) != (tc.exit == 0) {
				t.Fatal("reader outcome", tc.exit, e)
			}
			if bytes.Contains(out, []byte("local test data")) || tc.arg == "check-sibling" && string(out) != "PDFium containment active\n" {
				t.Fatal("reader boundary")
			}
			files, e := os.ReadDir(tmp)
			if e != nil || len(files) != 1 || files[0].Name() != "lite-sibling.canary" {
				t.Fatal("unexpected write")
			}
		})
	}
}
