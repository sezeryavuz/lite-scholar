package main

import (
	"context"
	"flag"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type transcriptionReview struct {
	document.Transcription
	Reviewer  string `json:"reviewer,omitempty"`
	Corrected string `json:"corrected,omitempty"`
	Reviewed  string `json:"reviewed,omitempty"`
}

func ocr(args []string) error {
	f := flag.NewFlagSet("ocr", flag.ContinueOnError)
	language := f.String("language", "", "eng or tur")
	w := f.Int("width", 0, "raw grayscale width")
	h := f.Int("height", 0, "raw grayscale height")
	page := f.Int("page", 0, "one-based physical page")
	who := f.String("reviewer", "", "local reviewer alias")
	digest := f.String("compared", "", "SHA-256 of the source pixels visually compared")
	correction := f.String("transcript", "", "private UTF-8 file with the visually checked wording")
	if e := f.Parse(args); e != nil {
		return e
	}
	gray, e := io.ReadAll(io.LimitReader(os.Stdin, 16*library.MiB+1))
	if e != nil {
		return e
	}
	v, e := document.OCR(context.Background(), *language, *page, *w, *h, gray)
	if e != nil {
		return e
	}
	v.Source = library.Hash(gray)
	result := transcriptionReview{Transcription: v}
	if *correction != "" || *digest != "" || *who != "" {
		if *digest != v.Source || strings.TrimSpace(*who) == "" || len(*who) > 64 || !library.ValidText([]byte(*who)) {
			return library.Invalid
		}
		file, err := os.Open(*correction)
		if err != nil {
			return library.Invalid
		}
		defer file.Close()
		if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
			return library.Invalid
		}
		body, err := io.ReadAll(io.LimitReader(file, 65537))
		if err != nil || !library.ValidText(body) || len(body) > 65536 || strings.TrimSpace(string(body)) == "" {
			return library.Invalid
		}
		result.Review = "visually checked transcription"
		result.Reviewer = *who
		result.Reviewed = time.Now().UTC().Format(time.RFC3339)
		result.Corrected = string(body)
	}
	_, e = os.Stdout.Write(library.Canonical(result))
	return e
}
