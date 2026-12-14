// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestStudyConversion(t *testing.T) {
	root := t.TempDir()
	db, err := library.Open(filepath.Join(root, "db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	study, err := db.Example()
	if err != nil {
		t.Fatal(err)
	}
	for _, audience := range []string{"local", "share"} {
		t.Run(audience, func(t *testing.T) {
			bundle, err := db.Bundle(library.Export{Run: study.ID, Revision: db.Revision(), Audience: audience})
			if err != nil {
				t.Fatal(err)
			}
			testStudyConversion(t, library.Canonical(bundle), audience)
		})
	}
}

func testStudyConversion(t *testing.T, input []byte, audience string) {
	root := t.TempDir()
	hash := library.Hash(input)
	if audience == "local" && hash != "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14" {
		t.Fatal("unexpected example")
	}
	run := func(b []byte, args []string, success bool) []byte {
		t.Helper()
		var buf bytes.Buffer
		e := convertStream(args, bytes.NewReader(b), &buf)
		if (e == nil) != success {
			t.Fatalf("expected success=%t, got %v", success, e)
		}
		if !success && buf.Len() > 0 {
			t.Error("wrote a result on failure")
		}
		return buf.Bytes()
	}
	args := []string{"--from", "evidence"}
	run(input, args, false)
	run(input, append(slices.Clone(args), "--source-sha256", library.Hash(nil)), false)
	args = append(args, "--source-sha256", hash)
	run(append(slices.Clone(input), ' '), args, false)
	var firstBody, firstSide []byte
	for i, target := range []string{"bibtex", "ris", "csl", "bibtex"} {
		args = append(args, "--to", target)
		preview := run(input, args, true)
		if !bytes.Equal(preview, run(input, args, true)) {
			t.Fatal("unstable preview")
		}
		if list, err := os.ReadDir(root); err != nil || len(list) != 2*i {
			t.Fatal("unexpected writes")
		}
		var p struct {
			Digest   string
			Count    int
			Export   string `json:"export_sha256"`
			Output   string `json:"file_sha256"`
			Side     string `json:"sidecar_sha256"`
			Complete bool   `json:"coverage_complete"`
			Links    int    `json:"edition_links"`
			Omitted  int    `json:"export_omissions"`
		}
		if json.Unmarshal(preview, &p) != nil || p.Count != 10 || p.Export != hash || p.Complete || p.Links == 0 ||
			audience == "share" && p.Omitted == 0 || audience == "local" && p.Links != 15 {
			t.Fatal("projection")
		}
		dest := filepath.Join(root, string(rune('a'+i))+"."+target)
		full := append(slices.Clone(args), "--out", dest, "--confirm", p.Digest)
		wrong := slices.Clone(full)
		wrong[len(wrong)-1] = library.Hash(preview)
		run(input, wrong, false)
		run(input, full, true)
		run(input, full, false)
		body, e := os.ReadFile(dest)
		if e != nil || library.Hash(body) != p.Output {
			t.Fatal("file")
		}
		raw, e := os.ReadFile(dest + ".json")
		if e != nil || library.Hash(raw) != p.Side {
			t.Fatal("companion")
		}
		for _, data := range [][]byte{preview, raw, body} {
			for _, private := range []string{"Does shade reduce", "Gölgeleme açık", library.Text[8:], "\\\"reviewer\\\"", "\\\"strategy\\\""} {
				if bytes.Contains(data, []byte(private)) {
					t.Fatal("private study content")
				}
			}
		}
		side, e := exchange.ReadSidecar(raw, p.Side)
		if e != nil {
			t.Fatal(e)
		}
		trail := side.Evidence
		if len(trail.Editions) != 10 || trail.SourceDigest != hash || trail.Audience != audience || trail.Complete || trail.Revision != 15 {
			t.Fatal("trail")
		}
		rel, quote, claim := false, false, false
		for _, v := range trail.Links {
			switch v.Event {
			case "rel0":
				rel = v.Action == "supersedes" && v.Edition == "e2" && v.Target == "e1"
			case "ev1":
				quote = v.Edition == "e2" && v.QuoteDigest == library.Hash([]byte(library.Text[8:]))
			case "c1":
				claim = slices.Equal(v.Cites, []string{"ev1"})
			}
		}
		if !rel || !quote || claim != (audience == "local") {
			t.Fatal("evidence link")
		}
		for _, ed := range trail.Editions {
			if ed.ID == "e2" && (ed.Key != "e2" || ed.Digest != library.Hash([]byte(library.Text)) || ed.Attribution == "" ||
				audience == "local" && (ed.Family != "wA" || ed.Alias != "a-v2") || audience == "share" && (ed.Family == "wA" || ed.Alias != "")) {
				t.Fatal("edition identity")
			}
		}
		if i == 0 {
			firstBody = body
			firstSide = raw
		}
		if i == 3 && (!bytes.Equal(firstBody, body) || !bytes.Equal(firstSide, raw)) {
			t.Fatal("changed round trip")
		}
		args = []string{"--from", target, "--sidecar", dest + ".json", "--sidecar-sha256", p.Side}
		run(append(slices.Clone(body), ' '), args, false)
		input = body
	}
}

func TestConversionBoundary(t *testing.T) {
	root := t.TempDir()
	private := filepath.Join(root, "private-marker")
	if err := os.Symlink("absent", private); err != nil {
		t.Fatal(err)
	}
	raw := `[{"id":"T","title":"Private Title","confidential-marker":"internal","type":"preprint"}]`
	var buf bytes.Buffer
	preview := []string{"--from", "csl", "--to", "ris"}
	if e := convertStream(preview, strings.NewReader(raw), &buf); e != nil || strings.Contains(buf.String(), "Private Title") || strings.Contains(buf.String(), "confidential-marker") || strings.Contains(buf.String(), "internal") {
		t.Fatal("preview", e)
	}
	var p struct{ Digest string }
	if json.Unmarshal(buf.Bytes(), &p) != nil {
		t.Fatal("preview")
	}
	for _, args := range [][]string{
		{"--from", "csl", "--from", "ris"}, {"--sidecar", private}, {"--sidecar", root}, {"--sidecar", private + "-missing"},
		{"--sidecar-sha256", library.Hash(nil)}, {"--private-marker"}, {private}, {"--confirm", ""},
		{"--from", "csl", "--to", "ris", "--confirm", p.Digest, "--out", private + "-copy"},
		{"--from", "csl", "--to", "bibtex", "--confirm", p.Digest, "--out", private + "-copy"},
	} {
		buf.Reset()
		e := convertStream(args, strings.NewReader(raw+"\n"), &buf)
		if e == nil || strings.Contains(e.Error(), "private-marker") || buf.Len() != 0 {
			t.Errorf("failure should be private, got %v", e)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
		t.Fatal("wrote a changed input")
	}
}
