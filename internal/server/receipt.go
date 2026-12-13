package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime"
	"mime/multipart"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Boundaries, temporary names and the order of form parts have no semantic
// effect. Only the bytes and validated metadata contribute to an import.
func formDigest(contentType string, b []byte) (string, error) {
	media, params, e := mime.ParseMediaType(contentType)
	if e != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return "", library.Invalid
	}
	reader := multipart.NewReader(bytes.NewReader(b), params["boundary"])
	var metadata any
	var hash string
	for i := 0; i < 2; i++ {
		p, e := reader.NextRawPart()
		if e != nil {
			return "", library.Invalid
		}
		switch p.FormName() {
		case "metadata":
			raw, err := io.ReadAll(io.LimitReader(p, 8193))
			if err != nil || len(raw) > 8192 || library.Decode(raw, &metadata) != nil {
				return "", library.Invalid
			}
		case "file":
			h := sha256.New()
			n, err := io.Copy(h, io.LimitReader(p, 64*library.MiB+1))
			if err != nil || n < 1 || n > 64*library.MiB {
				return "", library.Invalid
			}
			hash = hex.EncodeToString(h.Sum(nil))
		default:
			return "", library.Invalid
		}
	}
	if _, e = reader.NextRawPart(); e != io.EOF || metadata == nil || hash == "" {
		return "", library.Invalid
	}
	return library.Digest([]any{metadata, hash}), nil
}
