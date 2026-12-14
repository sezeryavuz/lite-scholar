// SPDX-License-Identifier: Apache-2.0
// Report direct shared-library imports of a freshly built, trusted native
// package. Never run this on a paper, a submitted archive or an arbitrary image.
package main

import (
	"debug/elf"
	"debug/macho"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

var mismatch = errors.New("unexpected native target")

type link struct {
	Libraries []string `json:"libraries"`
	Paths     []string `json:"paths"`
}

func libraries(path string, shared bool) (link, error) {
	var l link
	switch runtime.GOOS {
	case "darwin":
		f, e := macho.Open(path)
		if e != nil {
			return l, e
		}
		defer f.Close()
		if runtime.GOARCH != "arm64" || f.Cpu != macho.CpuArm64 || (shared && f.Type != macho.TypeDylib) || (!shared && f.Type != macho.TypeExec) {
			return l, mismatch
		}
		for _, entry := range f.Loads {
			if r, ok := entry.(*macho.Rpath); ok {
				l.Paths = append(l.Paths, r.Path)
			}
		}
		l.Libraries, e = f.ImportedLibraries()
		return l, e
	case "linux":
		f, e := elf.Open(path)
		if e != nil {
			return l, e
		}
		defer f.Close()
		target := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}
		cpu, ok := target[runtime.GOARCH]
		if !ok || f.Machine != cpu || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || (f.Type != elf.ET_DYN && (shared || f.Type != elf.ET_EXEC)) {
			return l, mismatch
		}
		for _, k := range []elf.DynTag{elf.DT_RUNPATH, elf.DT_RPATH} {
			paths, err := f.DynString(k)
			if err != nil {
				return l, err
			}
			l.Paths = append(l.Paths, paths...)
		}
		l.Libraries, e = f.ImportedLibraries()
		return l, e
	}
	return l, mismatch
}

func inspect(dir string) error {
	ext := "so"
	if runtime.GOOS == "darwin" {
		ext = "dylib"
	}
	library := "libpdfium." + ext
	result := map[string]link{}
	for _, name := range []string{"lite-scholar", "lite-pdf", library} {
		p := filepath.Join(dir, name)
		st, e := os.Lstat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 64<<20 {
			return mismatch
		}
		l, e := libraries(p, name == library)
		if e != nil || len(l.Libraries) == 0 {
			return mismatch
		}
		slices.Sort(l.Libraries)
		result[name] = l
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func main() {
	if len(os.Args) != 2 || inspect(os.Args[1]) != nil {
		fmt.Fprintln(os.Stderr, "Native import inventory failed. Check the coordinator, helper, library and target.")
		os.Exit(1)
	}
}
