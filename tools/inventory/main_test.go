// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNativeHeader(t *testing.T) {
	if !(runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" || runtime.GOOS == "linux" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")) {
		t.Skip("no native archive target")
	}
	app, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := libraries(app, false); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if inspect(dir) == nil {
		t.Fatal("empty inventory")
	}
	coordinator := filepath.Join(dir, "lite-scholar")
	if err := os.Symlink(app, coordinator); err != nil {
		t.Fatal(err)
	}
	if inspect(dir) != mismatch {
		t.Fatal("linked executable reached parser")
	}
	forged := filepath.Join(dir, "short")
	if err := os.WriteFile(forged, []byte("\x7fELF"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := libraries(forged, false); err == nil {
		t.Fatal("truncated header accepted")
	}
}
