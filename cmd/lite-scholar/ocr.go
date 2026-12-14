// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	scanSchema = "ocr/2"
	scanReview = "visually checked transcription"
)

type transcriptionReview struct {
	document.Transcription
	Schema    string `json:"schema"`
	Reading   string `json:"reading_sha256,omitempty"`
	Reviewer  string `json:"reviewer,omitempty"`
	Corrected string `json:"corrected,omitempty"`
	Reviewed  string `json:"reviewed,omitempty"`
	Decision  string `json:"review_sha256,omitempty"`
}

func scanRecord(page document.Transcription) transcriptionReview {
	v := transcriptionReview{Transcription: page, Schema: scanSchema}
	v.Reading = library.Digest(v)
	return v
}

var scanAlias = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,30}$`)

// Bind the comparison to one exact output, including its physical page,
// dimensions, language pack and boxes. A checksum cannot authenticate a person.
func (v transcriptionReview) compare(source, reading, alias, stamp, correction string) (transcriptionReview, error) {
	when, e := time.Parse(time.RFC3339, stamp)
	if e != nil || when.IsZero() || stamp != when.UTC().Format(time.RFC3339) || source != v.Source || reading != v.Reading ||
		!scanAlias.MatchString(alias) || len(correction) > 65536 || strings.TrimSpace(correction) == "" ||
		!library.ValidText([]byte(correction)) || strings.ContainsAny(correction, "\f\u007f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069") {
		return transcriptionReview{}, library.Invalid
	}
	v.Review = scanReview
	v.Reviewer = alias
	v.Reviewed = stamp
	v.Corrected = correction
	v.Decision = library.Digest(v)
	return v, nil
}

func (v transcriptionReview) check(data []byte) (string, error) {
	expected := library.Canonical(v)
	if bytes.Equal(expected, data) {
		return v.Review, nil
	}
	// Decode only the review fields. A supplied word list must never control
	// the allocation or construction of the expected transcription.
	var human struct {
		Reviewer  string `json:"reviewer"`
		Corrected string `json:"corrected"`
		Reviewed  string `json:"reviewed"`
	}
	if len(data) > len(expected)+6*65536+512 || json.Unmarshal(data, &human) != nil {
		return "", library.Invalid
	}
	v, err := v.compare(v.Source, v.Reading, human.Reviewer, human.Reviewed, human.Corrected)
	// Match every byte, including the state, both digests and the single LF.
	// Any duplicated field, alternate encoding or extra data fails closed.
	if err != nil || !bytes.Equal(library.Canonical(v), data) {
		return "", library.Invalid
	}
	return v.Review, nil
}

func scanInput(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > limit {
		return nil, library.Invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, library.Invalid
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) {
		return nil, library.Invalid
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != before.Size() {
		return nil, library.Invalid
	}
	return b, nil
}

func ocr(args []string) error {
	f := flag.NewFlagSet("ocr", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	language := f.String("language", "", "eng or tur")
	w := f.Int("width", 0, "raw grayscale width")
	h := f.Int("height", 0, "raw grayscale height")
	page := f.Int("page", 0, "one-based physical page")
	who := f.String("reviewer", "", "local reviewer alias")
	digest := f.String("compared", "", "SHA-256 of the source pixels visually compared")
	reading := f.String("reading", "", "SHA-256 of the visually compared machine reading")
	correction := f.String("transcript", "", "private UTF-8 file with the visually checked wording")
	check := f.String("check", "", "compare a saved OCR sidecar with the original pixels and a fresh reading")
	if e := f.Parse(args); e == flag.ErrHelp {
		f.SetOutput(os.Stderr)
		f.PrintDefaults()
		return nil
	} else if e != nil || f.NArg() != 0 {
		return library.Invalid
	}
	missing := false
	f.Visit(func(field *flag.Flag) {
		if field.Value.String() == "" {
			missing = true
		}
	})
	if missing {
		return library.Invalid
	}
	review := *correction != "" || *digest != "" || *reading != "" || *who != ""
	if review && (*check != "" || *digest == "" || *reading == "" || *who == "" || *correction == "") {
		return library.Invalid
	}
	gray, e := io.ReadAll(io.LimitReader(os.Stdin, 16*library.MiB+1))
	if e != nil {
		return library.Invalid
	}
	defer clear(gray)
	v, e := document.OCR(context.Background(), *language, *page, *w, *h, gray)
	if e != nil {
		return e
	}
	result := scanRecord(v)
	if *check != "" {
		body, err := scanInput(*check, 16*library.MiB)
		if err != nil {
			return err
		}
		reviewState, err := result.check(body)
		if err != nil {
			return err
		}
		_, e = os.Stdout.Write(library.Canonical(map[string]any{
			"schema": scanSchema, "reading_sha256": result.Reading, "page": v.Page, "review": reviewState,
			"check": "matching pixels and reading only",
		}))
		return e
	}
	if review {
		body, err := scanInput(*correction, 65536)
		if err != nil {
			return err
		}
		result, err = result.compare(*digest, *reading, *who, time.Now().UTC().Format(time.RFC3339), string(body))
		if err != nil {
			return err
		}
	}
	_, e = os.Stdout.Write(library.Canonical(result))
	return e
}
