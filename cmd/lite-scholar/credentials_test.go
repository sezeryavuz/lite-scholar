// SPDX-License-Identifier: Apache-2.0
package main

import (
	"strings"
	"testing"
)

func TestProtectedRuntime(t *testing.T) {
	root := "/run/credentials/scholar.service"
	line := "12 11 0:33 / " + root + " ro,nosuid,nodev,noexec - ramfs ramfs rw"
	if !protectedMount(root, []byte(line)) {
		t.Fatal("expected ramfs")
	}
	for _, bad := range []string{line + "\n" + line, strings.Replace(line, "ramfs", "tmpfs", 1), strings.Replace(line, " ro,", " rw,", 1), strings.Replace(line, "noexec", "exec", 1)} {
		if protectedMount(root, []byte(bad)) {
			t.Error("accepted unsafe mount")
		}
	}
	t.Setenv("CREDENTIALS_DIRECTORY", t.TempDir())
	if _, err := runtimeInput("example", "opencitations"); err == nil {
		t.Fatal("ordinary directory")
	}
}
