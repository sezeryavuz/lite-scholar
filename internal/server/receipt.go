// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const uploadLimit = 65 * library.MiB

// Only the two documented file operations may use the large body limit.
// Require a single usable MIME boundary before reading any file bytes.
func uploadBoundary(r *http.Request) string {
	if len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Content-Encoding")) > 1 {
		return ""
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return ""
	}
	media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "multipart/form-data" {
		return ""
	}
	boundary := params["boundary"]
	if multipart.NewWriter(io.Discard).SetBoundary(boundary) != nil {
		return ""
	}
	return boundary
}

// Parse each part once while the coordinator lock is released. Return
// only the metadata and exact file bytes. The caller clears both buffers
// even after a cancelled read or a failed authorization recheck.
func readUpload(r io.Reader, boundary string, length int64) (metadata, file []byte, err error) {
	parts := multipart.NewReader(r, boundary)
	for range 2 {
		p, e := parts.NextRawPart()
		if e != nil {
			return metadata, file, library.Invalid
		}
		if len(p.Header.Values("Content-Disposition")) != 1 || p.Header.Get("Content-Transfer-Encoding") != "" || p.Header.Get("Content-Encoding") != "" {
			return metadata, file, library.Invalid
		}
		switch p.FormName() {
		case "metadata":
			if metadata != nil {
				return metadata, file, library.Invalid
			}
			metadata, e = io.ReadAll(io.LimitReader(p, 8193))
			if e != nil || len(metadata) == 0 || len(metadata) > 8192 {
				return metadata, file, library.Invalid
			}
		case "file":
			if file != nil {
				return metadata, file, library.Invalid
			}
			var buf bytes.Buffer
			const maxFile = 64 * library.MiB
			if length > 0 {
				// The MIME body bounds the file size. Extra headroom lets
				// ReadFrom check EOF without growing a large buffer again.
				buf.Grow(int(min(length, maxFile+1)) + bytes.MinRead)
			}
			n, e := buf.ReadFrom(io.LimitReader(p, maxFile+1))
			file = buf.Bytes()
			if e != nil || n < 1 || n > maxFile {
				return metadata, file, library.Invalid
			}
		default:
			return metadata, file, library.Invalid
		}
	}
	if _, e := parts.NextRawPart(); e != io.EOF || metadata == nil || file == nil {
		return metadata, file, library.Invalid
	}
	// The closing delimiter can precede an epilogue. It also counts
	// towards the envelope cap, including on chunked requests.
	_, err = io.Copy(io.Discard, r)
	return metadata, file, err
}

// Boundaries, temporary names and the order of form parts have no semantic
// effect. Only the bytes and validated metadata contribute to an import.
func formDigest(metadata, file []byte) (string, error) {
	var value map[string]any
	if library.Decode(metadata, &value) != nil || value == nil || len(file) == 0 {
		return "", library.Invalid
	}
	return library.Digest([]any{value, library.Hash(file)}), nil
}
