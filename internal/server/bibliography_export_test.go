// SPDX-License-Identifier: Apache-2.0
package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type checkedArchive struct {
	ID, Digest   string
	Confirmed    bool
	Bibliography struct {
		Count  int
		Format string
		Losses []string
		Export string `json:"export_sha256"`
		Side   string `json:"sidecar_sha256"`
		File   string `json:"file_sha256"`
		Size   int    `json:"archive_bytes"`
	}
}

func TestStudyArchive(t *testing.T) {
	for _, audience := range []string{"local", "share"} {
		for _, format := range []string{"bibtex", "ris", "csl"} {
			t.Run(audience+"/"+format, func(t *testing.T) { checkArchive(t, audience, format) })
		}
	}
}

func checkArchive(t *testing.T, audience, format string) {
	t.Helper()
	c := setup(t)
	db := c.app.Store
	in := M{"run": "s1", "revision": db.Revision(), "audience": audience, "format": format}
	body := string(library.JSON(in))
	first := c.do("exports", "format-selection", body)
	var x checkedArchive
	if first.Code != 200 || json.Unmarshal(first.Body.Bytes(), &x) != nil {
		t.Fatal("preview", first.Code)
	}
	preview := x.Bibliography
	if x.ID == "" || x.Confirmed || preview.Format != format || preview.Count != 10 || len(preview.Losses) < 3 ||
		strings.Contains(first.Body.String(), "temperature") {
		t.Fatal("incomplete preview")
	}
	path := "exports/" + x.ID
	if get := c.do(path, "", ""); get.Code != 200 || !bytes.Equal(get.Body.Bytes(), first.Body.Bytes()) {
		t.Fatal("unconfirmed access")
	}
	delete(in, "format")
	if w := c.do("exports", "format-selection", string(library.JSON(in))); w.Code != 409 {
		t.Fatal("changed selection", w.Code)
	}
	if w := c.do(path+"/confirm", "wrong-digest", string(library.JSON(M{"digest": preview.Export}))); w.Code != 409 {
		t.Fatal("wrong digest", w.Code)
	}
	if get := c.do(path, "", ""); !bytes.Equal(get.Body.Bytes(), first.Body.Bytes()) {
		t.Fatal("file exposed after mismatch")
	}
	confirm := string(library.JSON(M{"digest": x.Digest}))
	r := c.do(path+"/confirm", "right-digest", confirm)
	var receipt checkedArchive
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &receipt) != nil || !receipt.Confirmed || receipt.Digest != x.Digest {
		t.Fatal("confirmation", r.Code)
	}
	if retry := c.do("exports", "format-selection", body); !bytes.Equal(retry.Body.Bytes(), first.Body.Bytes()) {
		t.Fatal("preview changed")
	}
	if retry := c.do(path+"/confirm", "right-digest", confirm); !bytes.Equal(retry.Body.Bytes(), r.Body.Bytes()) {
		t.Fatal("confirmation changed")
	}
	got := c.do(path, "", "")
	data := got.Body.Bytes()
	if got.Code != 200 || got.Header().Get("Content-Type") != "application/zip" || len(data) != preview.Size ||
		library.Hash(data) != x.Digest || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("archive", got.Code)
	}
	if again := c.do(path, "", ""); !bytes.Equal(data, again.Body.Bytes()) {
		t.Fatal("unstable archive")
	}
	if summary, err := exchange.VerifyArchive(data, x.Digest); err != nil || summary["sha256"] != x.Digest || summary["format"] != format || summary["export_sha256"] != preview.Export {
		t.Fatal("verifier", err)
	}
	source, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(source.File) != 4 {
		t.Fatal("archive members", e)
	}
	name := "references." + map[string]string{"bibtex": "bib", "ris": "ris", "csl": "csl.json"}[format]
	expected := []string{"evidence.json", name, name + ".json", "SHA256SUMS"}
	var sums bytes.Buffer
	content := map[string][]byte{}
	for i, entry := range source.File {
		if entry.Name != expected[i] || entry.Method != zip.Store || entry.Mode().Perm() != 0600 || entry.Modified.Year() != 1980 {
			t.Fatal("member headers")
		}
		f, e := entry.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(f)
		if f.Close() != nil || e != nil {
			t.Fatal("member checksum")
		}
		if i < 3 {
			if library.Hash(b) != []string{preview.Export, preview.File, preview.Side}[i] {
				t.Fatal("preview hash", i)
			}
			fmt.Fprintf(&sums, "%s  %s\n", library.Hash(b), entry.Name)
		} else if !bytes.Equal(sums.Bytes(), b) {
			t.Fatal("checksum file")
		}
		content[entry.Name] = b
	}
	canonical, e := db.Bundle(library.Export{Run: "s1", Revision: db.Revision(), Audience: audience})
	if e != nil || !bytes.Equal(library.Canonical(canonical), content["evidence.json"]) {
		t.Fatal("primary file changed")
	}
	side, e := exchange.ReadSidecar(content[name+".json"], preview.Side)
	if e != nil || side.Evidence.Audience != audience || !slices.Equal(side.Losses, preview.Losses) {
		t.Fatal("companion")
	}
	if rows, e := exchange.Decode(format, content[name], side); e != nil || len(rows) != 10 {
		t.Fatal("bibliography")
	}
	if audience == "share" {
		for _, needle := range []string{"Does shade reduce", "Gölgeleme açık", "trial-A", "a-v2", "reviewer\":"} {
			if bytes.Contains(data, []byte(needle)) {
				t.Fatal("private data")
			}
		}
	}
	p := c.app.sessions[library.Hash([]byte(c.token))]
	other := client{c.app, c.app.issue(Principal{Actor: "other", Role: p.Role, Library: p.Library, Expiry: p.Expiry, Scopes: p.Scopes})}
	if w := other.do(path, "", ""); w.Code != 404 || bytes.Contains(w.Body.Bytes(), []byte("temperature")) {
		t.Fatal("wrong owner")
	}
	saved := p.Scopes
	p.Scopes = []string{"records:read", "export:create"}
	if w := c.do(path, "", ""); w.Code != 403 || w.Header().Get("Content-Type") == "application/zip" {
		t.Fatal("permission reduction")
	}
	p.Scopes = saved
	if e := db.Revoke("e2"); e != nil {
		t.Fatal(e)
	}
	for _, req := range [][3]string{{path, "", ""}, {"exports", "format-selection", body}, {path + "/confirm", "right-digest", confirm}} {
		if w := c.do(req[0], req[1], req[2]); w.Code != 409 || bytes.Contains(w.Body.Bytes(), []byte("temperature")) {
			t.Fatal("withdrawal", w.Code)
		}
	}
}

func TestArchiveFailure(t *testing.T) {
	c := setup(t)
	db := c.app.Store
	in := M{"audience": "local", "revision": db.Revision(), "run": "s1"}
	for i, f := range []any{"zip", nil, "", "unknown", false, []string{"ris"}} {
		in["format"] = f
		if w := c.do("exports", fmt.Sprintf("bad-format-%d", i), string(library.JSON(in))); w.Code != 422 {
			t.Error("invalid format", w.Code)
		}
	}
	in["format"] = "bibtex"
	body := string(library.JSON(in))
	var p checkedArchive
	if w := c.do("exports", "before-withdrawal", body); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil {
		t.Fatal("preview")
	}
	if err := db.Revoke("e2"); err != nil {
		t.Fatal(err)
	}
	path := "exports/" + p.ID
	if w := c.do(path+"/confirm", "after-withdrawal", string(library.JSON(M{"digest": p.Digest}))); w.Code != 409 {
		t.Fatal("accepted withdrawal", w.Code)
	}
	var confirmed bool
	if err := db.DB.QueryRow("select confirmed from exports where id=?", p.ID).Scan(&confirmed); err != nil || confirmed {
		t.Fatal("stale approval persisted", err)
	}
	now := db.Now()
	db.Now = func() time.Time { return now.Add(6 * time.Hour) }
	if w := c.do(path, "", ""); w.Code != 410 || bytes.Contains(w.Body.Bytes(), []byte("temperature")) {
		t.Fatal("expiry", w.Code)
	}
}
