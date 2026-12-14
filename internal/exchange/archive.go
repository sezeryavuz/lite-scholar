// SPDX-License-Identifier: Apache-2.0
package exchange

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const maxCitationExport = 4 * library.MiB
const maxStudyArchive = 16 * library.MiB

var extensions = map[string]string{"bibtex": "bib", "ris": "ris", "csl": "csl.json"}

func ArchiveFormat(format string) bool { return extensions[format] != "" }

// Archive packages an already selected, self-consistent export. No other
// study or database is consulted. Every byte is deterministic.
func Archive(body []byte, format string) ([]byte, map[string]any, error) {
	if !ArchiveFormat(format) {
		return nil, nil, library.Invalid
	}
	if len(body) > maxCitationExport {
		return nil, nil, library.Capacity
	}
	hash := library.Hash(body)
	rows, trail, e := Evidence(body, hash)
	if e != nil {
		return nil, nil, e
	}
	refs, details, e := EncodeWithTrail(format, rows, trail)
	if e != nil {
		return nil, nil, e
	}
	companion := library.Canonical(details)
	filename := "references." + extensions[format]
	archive, e := studyArchive(filename, body, refs, companion)
	if e != nil {
		return nil, nil, e
	}
	return archive, map[string]any{
		"format": format, "count": len(rows), "coverage_complete": trail.Complete,
		"losses": details.Losses, "export_sha256": hash, "file_sha256": details.File,
		"sidecar_sha256": library.Hash(companion), "archive_bytes": len(archive),
	}, nil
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

// This reader handles only our four stored members with no ZIP64 or
// comment. Bound the central directory before opening the reader.
func archiveEvidence(data []byte) ([]byte, string, error) {
	if len(data) < 22 || len(data) > maxStudyArchive || !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return nil, "", library.Damaged
	}
	end := data[len(data)-22:]
	if !bytes.HasPrefix(end, []byte("PK\x05\x06")) || binary.LittleEndian.Uint32(end[4:]) != 0 ||
		binary.LittleEndian.Uint16(end[8:]) != 4 || binary.LittleEndian.Uint16(end[10:]) != 4 ||
		binary.LittleEndian.Uint16(end[20:]) != 0 {
		return nil, "", library.Damaged
	}
	size := int64(binary.LittleEndian.Uint32(end[12:]))
	offset := int64(binary.LittleEndian.Uint32(end[16:]))
	if size < 4*46 || size > 1024 || offset+size != int64(len(data)-22) {
		return nil, "", library.Damaged
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(z.File) != 4 {
		return nil, "", library.Damaged
	}
	var format string
	for k, ext := range extensions {
		if z.File[1].Name == "references."+ext {
			format = k
		}
	}
	if format == "" {
		return nil, "", library.Damaged
	}
	names := [4]string{"evidence.json", z.File[1].Name, z.File[1].Name + ".json", "SHA256SUMS"}
	for i, f := range z.File {
		if f.Name != names[i] || !f.Mode().IsRegular() || f.Method != zip.Store || f.Flags != 8 ||
			f.CompressedSize64 != f.UncompressedSize64 || f.UncompressedSize64 > maxStudyArchive {
			return nil, "", library.Damaged
		}
	}
	entry := z.File[0]
	if entry.UncompressedSize64 > maxCitationExport {
		return nil, "", library.Damaged
	}
	r, e := entry.Open()
	if e != nil {
		return nil, "", library.Damaged
	}
	body, e := io.ReadAll(io.LimitReader(r, maxCitationExport+1))
	if r.Close() != nil || e != nil || uint64(len(body)) != entry.UncompressedSize64 {
		return nil, "", library.Damaged
	}
	return body, format, nil
}

// VerifyArchive opens only the bounded evidence member in memory. It
// regenerates the other members and compares the complete file, including
// all headers. Equality alone cannot authenticate the selected study.
func VerifyArchive(data []byte, expected string) (map[string]any, error) {
	if len(data) > maxStudyArchive {
		return nil, library.Damaged
	}
	hash := library.Hash(data)
	if expected != "" && hash != expected {
		return nil, library.Damaged
	}
	body, format, e := archiveEvidence(data)
	if e != nil {
		return nil, e
	}
	rebuilt, details, e := Archive(body, format)
	if e != nil || !bytes.Equal(data, rebuilt) {
		return nil, library.Damaged
	}
	summary, e := library.VerifyBytes(body, "")
	if e != nil {
		return nil, e
	}
	summary["sha256"] = hash
	summary["export_sha256"] = details["export_sha256"]
	summary["file_sha256"] = details["file_sha256"]
	summary["sidecar_sha256"] = details["sidecar_sha256"]
	summary["matched_external_digest"] = expected != ""
	summary["format"] = format
	summary["members"] = 4
	return summary, nil
}
