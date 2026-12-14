// SPDX-License-Identifier: Apache-2.0
package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const maxCitationExport = 4 * library.MiB
const maxStudyArchive = 16 * library.MiB

// The optional archive wraps the same approved evidence bytes. Format
// selection stays outside the study itself, including its manifest.
type exportSelection struct {
	library.Export
	Format string `json:"format,omitempty"`
}

type exportArtifact struct {
	bundle       library.Bundle
	digest       string
	zip          []byte
	bibliography M
}

func prepareExport(store *library.Store, x exportSelection) (exportArtifact, error) {
	var a exportArtifact
	suffix := map[string]string{"bibtex": "bib", "ris": "ris", "csl": "csl.json"}[x.Format]
	if x.Format != "" && suffix == "" {
		return a, library.Invalid
	}
	b, e := store.Bundle(x.Export)
	if e != nil {
		return a, e
	}
	a.bundle = b
	body := library.Canonical(b)
	a.digest = library.Hash(body)
	if x.Format == "" {
		return a, nil
	}
	// Bound all additional work and keep the normal export available.
	if len(body) > maxCitationExport {
		return a, library.Capacity
	}
	rows, trail, e := exchange.Evidence(body, a.digest)
	if e != nil {
		return a, e
	}
	refs, details, e := exchange.EncodeWithTrail(x.Format, rows, trail)
	if e != nil {
		return a, e
	}
	companion := library.Canonical(details)
	filename := "references." + suffix
	archive, e := studyArchive(filename, body, refs, companion)
	if e != nil {
		return a, e
	}
	a.bibliography = M{
		"format": x.Format, "count": len(rows), "coverage_complete": trail.Complete,
		"losses": details.Losses, "export_sha256": a.digest, "file_sha256": details.File,
		"sidecar_sha256": library.Hash(companion), "archive_bytes": len(archive),
	}
	a.zip = archive
	a.digest = library.Hash(archive)
	return a, nil
}

func studyArchive(name string, body, refs, companion []byte) ([]byte, error) {
	if len(body)+len(refs)+len(companion) > maxStudyArchive {
		return nil, library.Capacity
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var sums bytes.Buffer
	// Fixed names, order, time and permissions. Do not include paths or
	// system timestamps. Stored members need no compression dictionary.
	add := func(name string, data []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
		h.SetMode(0600)
		w, e := zw.CreateHeader(h)
		if e != nil {
			return e
		}
		_, e = w.Write(data)
		return e
	}
	for i, n := range []string{"evidence.json", name, name + ".json"} {
		data := [3][]byte{body, refs, companion}[i]
		if add(n, data) != nil {
			return nil, library.Damaged
		}
		fmt.Fprintf(&sums, "%s  %s\n", library.Hash(data), n)
	}
	if add("SHA256SUMS", sums.Bytes()) != nil || zw.Close() != nil {
		return nil, library.Damaged
	}
	if buf.Len() > maxStudyArchive {
		return nil, library.Capacity
	}
	return buf.Bytes(), nil
}
