// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func readingExample() document.Transcription {
	return document.Transcription{
		Page: 3, Engine: "Tesseract 5.5.5", Language: "tur", DPI: 300, Crop: [4]int{0, 0, 800, 500},
		Source: library.Hash([]byte("synthetic pixels")), Model: library.Hash([]byte("synthetic pack")),
		Review: "visual review required", Quality: "suspect",
		Words: []document.Word{{Text: "Ölçüm", Box: [4]uint32{30, 40, 130, 68}, Confidence: 81}, {Text: "2", Box: [4]uint32{146, 40, 152, 68}}},
	}
}

func TestReadingBinding(t *testing.T) {
	base := scanRecord(readingExample())
	stamp := "2026-02-18T11:22:33Z"
	alias, correction := "test_reader", "Ölçüm −2 °C · A & B < 3\n"
	reviewed, err := base.compare(base.Source, base.Reading, alias, stamp, correction)
	if err != nil || reviewed.Reading != base.Reading || reviewed.Decision == "" || reviewed.Review != scanReview {
		t.Fatal("matching comparison")
	}
	if base.Review == scanReview || base.Corrected != "" || base.Decision != "" {
		t.Fatal("machine output replaced or approved")
	}
	for _, v := range []transcriptionReview{base, reviewed} {
		b := library.Canonical(v)
		state, e := base.check(b)
		if e != nil || state != v.Review || bytes.Contains(b, []byte("verified")) || !bytes.Contains(b, []byte("\"confidence\":0")) {
			t.Fatal("replay failed")
		}
	}
	original := library.Canonical(reviewed)
	for key, change := range map[string]func(*document.Transcription){
		"page":        func(v *document.Transcription) { v.Page++ },
		"crop":        func(v *document.Transcription) { v.Crop[2], v.Crop[3] = 400, 1000 },
		"language":    func(v *document.Transcription) { v.Language = "eng" },
		"orientation": func(v *document.Transcription) { v.Orientation = 90 },
		"resolution":  func(v *document.Transcription) { v.DPI = 600 },
		"source":      func(v *document.Transcription) { v.Source = library.Hash([]byte("different pixels")) },
		"model":       func(v *document.Transcription) { v.Model = library.Hash([]byte("other pack")) },
		"engine":      func(v *document.Transcription) { v.Engine = "other" },
		"word":        func(v *document.Transcription) { v.Words[1].Text = "-2" },
		"box":         func(v *document.Transcription) { v.Words[0].Box[1]++ },
		"confidence":  func(v *document.Transcription) { v.Words[0].Confidence-- },
		"quality":     func(v *document.Transcription) { v.Quality = "mapped" },
	} {
		t.Run(key, func(t *testing.T) {
			page := readingExample()
			change(&page)
			changed := scanRecord(page)
			if changed.Reading == base.Reading {
				t.Fatal("reading unchanged")
			}
			if _, err := changed.compare(base.Source, base.Reading, alias, stamp, correction); err == nil {
				t.Fatal("inherited review")
			}
			if _, err := changed.check(original); err == nil {
				t.Fatal("mismatched replay")
			}
		})
	}
	for _, alter := range []func(*transcriptionReview){
		func(v *transcriptionReview) { v.Reviewer = "another" },
		func(v *transcriptionReview) { v.Corrected = "2 °C" },
		func(v *transcriptionReview) { v.Review = base.Review },
		func(v *transcriptionReview) { v.Decision = "" },
	} {
		bad := reviewed
		alter(&bad)
		if _, err := base.check(library.Canonical(bad)); err == nil {
			t.Fatal("altered comparison")
		}
	}
	for _, buf := range [][]byte{
		append([]byte("{\"page\":3,"), original[1:]...),
		append([]byte("{\"verified\":true,"), original[1:]...),
		original[:len(original)-1], append(original, '\n'), bytes.Repeat([]byte("x"), 410000),
	} {
		if _, err := base.check(buf); err == nil {
			t.Fatal("noncanonical record")
		}
	}
	for _, body := range []string{"", "  \t\n", strings.Repeat("ğ", 32769), "−2\x00", "2\u202e−", "2\f"} {
		if _, err := base.compare(base.Source, base.Reading, alias, stamp, body); err == nil {
			t.Fatal("invalid transcription")
		}
	}
	for _, bad := range []string{"x", "reader name", "A", strings.Repeat("a", 32)} {
		if _, err := base.compare(base.Source, base.Reading, bad, stamp, correction); err == nil {
			t.Fatal("invalid alias")
		}
	}
	if _, err := base.compare(base.Source, "", alias, stamp, correction); err == nil {
		t.Fatal("missing reading")
	}
	if _, err := base.compare(base.Source, base.Reading, alias, "", correction); err == nil {
		t.Fatal("missing date")
	}
}

func TestScanInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "correction")
	if err := os.WriteFile(path, []byte("2 C"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	if b, err := scanInput(path, 3); err != nil || string(b) != "2 C" {
		t.Fatal("valid correction rejected")
	}
	for _, p := range []string{dir, path + "-link", path + "-missing"} {
		if _, err := scanInput(p, 100); err == nil {
			t.Fatal("unexpected file")
		}
	}
	if _, err := scanInput(path, 2); err == nil {
		t.Fatal("oversized input")
	}
}
