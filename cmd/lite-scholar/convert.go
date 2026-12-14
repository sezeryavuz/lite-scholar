// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"syscall"

	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

var conversionInput = errors.New("cannot convert, check syntax, fields, citation keys and size limits")
var conversionPair = errors.New("sidecar check failed, preserve the originals and check both file digests")
var conversionSource = errors.New("evidence check failed, compare the complete export with its independent SHA-256")
var conversionOptions = errors.New("invalid conversion options, see convert --help")

func readCompanion(path, trusted string) (*exchange.Sidecar, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, conversionPair
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64*library.MiB {
		return nil, conversionPair
	}
	b, err := io.ReadAll(io.LimitReader(f, 64*library.MiB+1))
	if err != nil || int64(len(b)) != st.Size() {
		return nil, conversionPair
	}
	side, err := exchange.ReadSidecar(b, trusted)
	if err != nil {
		return nil, conversionPair
	}
	return side, nil
}

// Conversion consumes only selected local files. Never accept a server path.
func convert(args []string) error { return convertStream(args, os.Stdin, os.Stdout) }

func convertStream(args []string, in io.Reader, out io.Writer) error {
	f := flag.NewFlagSet("convert", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	option := func(name, value, help string) *string {
		set := false
		f.Func(name, help, func(s string) error {
			if set || s == "" {
				return conversionOptions
			}
			value, set = s, true
			return nil
		})
		return &value
	}
	source := option("from", "csl", "input on stdin, csl (default), ris, bibtex or evidence")
	to := option("to", "ris", "output, csl, ris (default) or bibtex")
	sideIn := option("sidecar", "", "input companion file")
	inputDigest := option("source-sha256", "", "independent input digest, required for evidence")
	sideDigest := option("sidecar-sha256", "", "independent companion digest, required for legacy files")
	output := option("out", "", "new filename in a private directory")
	expected := option("confirm", "", "exact preview digest after review")
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		f.SetOutput(out)
		f.PrintDefaults()
		return nil
	}
	if f.Parse(args) != nil || f.NArg() != 0 || *sideIn == "" && *sideDigest != "" || *source == "evidence" && *sideIn != "" {
		return conversionOptions
	}
	data, err := io.ReadAll(io.LimitReader(in, 64*library.MiB+1))
	if err != nil || len(data) > 64*library.MiB {
		return conversionInput
	}
	hash := library.Hash(data)
	if *inputDigest != "" && *inputDigest != hash {
		return conversionSource
	}
	var side *exchange.Sidecar
	var trail *exchange.Trail
	if *sideIn != "" {
		side, err = readCompanion(*sideIn, *sideDigest)
		if err != nil {
			return err
		}
		trail = side.Evidence
	}
	var rows []json.RawMessage
	if *source == "evidence" {
		rows, trail, err = exchange.Evidence(data, *inputDigest)
		if err != nil {
			return conversionSource
		}
	} else {
		rows, err = exchange.Decode(*source, data, side)
		if err != nil {
			if side != nil {
				return conversionPair
			}
			return conversionInput
		}
	}
	file, meta, err := exchange.EncodeWithTrail(*to, rows, trail)
	if err != nil {
		return conversionInput
	}
	companion := library.Canonical(meta)
	preview := map[string]any{
		"schema": "conversion/2", "count": len(rows), "from": *source, "to": *to,
		"source_sha256": hash, "source_digest_checked": *inputDigest != "",
		"file_sha256": meta.File, "sidecar_sha256": library.Hash(companion),
		"losses": meta.Losses,
	}
	notes := []string{"Private files. Keep the original and both digests. Verify rights before sharing."}
	if side != nil {
		preview["input_sidecar_sha256"] = library.Digest(side)
		preview["sidecar_digest_checked"] = *sideDigest != ""
		if *sideDigest == "" {
			notes = append(notes, "No independent companion digest. Internal consistency only.")
		}
	}
	if trail != nil {
		preview["coverage_complete"] = trail.Complete
		preview["audience"] = trail.Audience
		preview["export_sha256"] = trail.SourceDigest
		preview["edition_links"] = len(trail.Links)
		preview["export_omissions"] = len(trail.Omissions)
	}
	if *source == "ris" || *source == "bibtex" {
		notes = append(notes, "Structured fields only. Syntax, line breaks, groups and spacing may change. Inspect unparsed names and extensions.")
	}
	if *to != "csl" {
		notes = append(notes, "Check names, full dates, item type and version in other tools. Details and additional fields can depend on the sidecar.")
	}
	preview["notes"] = notes
	digest := library.Digest(preview)
	if *expected == "" {
		preview["digest"] = digest
		if _, err = out.Write(library.Canonical(preview)); err != nil {
			return conversionInput
		}
		return nil
	}
	if *expected != digest || *output == "" {
		return errors.New("preview changed or destination missing, review again before writing")
	}
	return writePair(*output, file, companion)
}
