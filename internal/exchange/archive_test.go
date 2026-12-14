// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func studyFixture(t *testing.T) []byte {
	t.Helper()
	db, e := library.Open(filepath.Join(t.TempDir(), "study"), false)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	run, e := db.Example()
	if e != nil {
		t.Fatal(e)
	}
	b, e := db.Bundle(library.Export{Run: run.ID, Revision: db.Revision(), Audience: "local"})
	if e != nil {
		t.Fatal(e)
	}
	return library.Canonical(b)
}

func TestVerifyArchive(t *testing.T) {
	source := studyFixture(t)
	archive, meta, e := Archive(source, "ris")
	if e != nil {
		t.Fatal(e)
	}
	for _, expected := range []string{"", library.Hash(archive)} {
		summary, err := VerifyArchive(archive, expected)
		if err != nil || summary["matched_external_digest"] != (expected != "") || summary["format"] != "ris" ||
			summary["sidecar_sha256"] != meta["sidecar_sha256"] || summary["export_sha256"] != library.Hash(source) ||
			summary["coverage_complete"] != false || summary["members"] != 4 || summary["quote_digests"] != 1 {
			t.Fatal("summary", err)
		}
		if bytes.Contains(library.JSON(summary), []byte("temperature")) {
			t.Error("content in summary")
		}
	}
	if _, e := VerifyArchive(archive, library.Hash(source)); e == nil {
		t.Error("wrong external hash")
	}
	if _, _, e := Archive(source, "zip"); e == nil {
		t.Error("unknown selection")
	}
	if _, _, e := Archive(make([]byte, maxCitationExport+1), "csl"); e != library.Capacity {
		t.Error("export cap")
	}
	if _, e := studyArchive("references.ris", make([]byte, maxStudyArchive), nil, nil); e != library.Capacity {
		t.Error("ZIP overhead")
	}

	check := func(name string, b []byte) {
		t.Helper()
		if _, e := VerifyArchive(b, library.Hash(b)); e == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	check("empty", nil)
	check("prefix", append([]byte("data"), archive...))
	check("truncated", archive[:len(archive)-1])
	check("suffix", append(slices.Clone(archive), 0))
	check("oversize", make([]byte, maxStudyArchive+1))
	end := len(archive) - 22
	cd := int(binary.LittleEndian.Uint32(archive[end+16:]))
	for i, offset := range []int{0, 4, 8, 38, cd - 35, cd + 8, cd + 10, cd + 20, cd + 24, cd + 42, cd + 46, end, end + 4, end + 8, end + 10, end + 12, end + 16, end + 20} {
		b := slices.Clone(archive)
		b[offset] ^= 1
		if _, e := VerifyArchive(b, ""); e == nil {
			t.Errorf("modified byte %d", i)
		}
	}
	contents := map[string][]byte{}
	files, e := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range files.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		if r.Close() != nil || e != nil {
			t.Fatal("test fixture")
		}
		contents[f.Name] = b
	}
	for _, name := range []string{"references.ris", "references.ris.json"} {
		// Regenerate ordinary ZIP checksums and SHA256SUMS for altered
		// members. They still disagree with the approved evidence file.
		original := contents[name]
		contents[name] = append(slices.Clone(original), ' ')
		wrong, e := studyArchive("references.ris", source, contents["references.ris"], contents["references.ris.json"])
		if e != nil {
			t.Fatal(e)
		}
		check("substituted member", wrong)
		contents[name] = original
	}
	for _, variant := range []string{"unchanged", "extra", "name", "order", "checksum", "compression", "link"} {
		var out bytes.Buffer
		zw := zip.NewWriter(&out)
		for i, file := range files.File {
			h := file.FileHeader
			h.Extra = nil
			data := contents[h.Name]
			if i == 0 && variant == "compression" {
				h.Method = zip.Deflate
			}
			if i == 1 {
				if variant == "name" {
					h.Name = "../outside"
				}
				if variant == "order" {
					h.Name = "evidence.json"
				}
				if variant == "link" {
					h.SetMode(fs.ModeSymlink | 0600)
				}
			}
			if i == 3 && variant == "checksum" {
				data = bytes.Repeat([]byte("0"), len(data))
			}
			f, e := zw.CreateHeader(&h)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = f.Write(data); e != nil {
				t.Fatal(e)
			}
		}
		if variant == "extra" {
			if _, e = zw.Create("extra.txt"); e != nil {
				t.Fatal(e)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if variant == "unchanged" {
			if !bytes.Equal(out.Bytes(), archive) {
				t.Error("test repacking changed the archive")
			}
			continue
		}
		check(variant, out.Bytes())
	}
}
