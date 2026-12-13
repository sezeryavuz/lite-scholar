package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"os"
)

// Conversion consumes only a selected bibliography on stdin, never a server path.
func convert(args []string) error {
	f := flag.NewFlagSet("convert", flag.ContinueOnError)
	source := f.String("from", "csl", "csl, ris, bibtex")
	to := f.String("to", "ris", "csl, ris, bibtex")
	sideIn := f.String("sidecar", "", "verified input sidecar")
	output := f.String("out", "", "new output filename after reviewing losses")
	expected := f.String("confirm", "", "preview digest")
	if e := f.Parse(args); e != nil {
		return e
	}
	data, e := io.ReadAll(io.LimitReader(os.Stdin, 64*library.MiB+1))
	if e != nil {
		return e
	}
	var side *exchange.Sidecar
	if *sideIn != "" {
		f, e := os.Open(*sideIn)
		if e != nil {
			return e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, 64*library.MiB+1))
		if e != nil || len(b) > 64*library.MiB || json.Unmarshal(b, &side) != nil || side == nil {
			return library.Invalid
		}
	}
	rows, e := exchange.Decode(*source, data, side)
	if e != nil {
		return e
	}
	file, meta, e := exchange.Encode(*to, rows)
	if e != nil {
		return e
	}
	digest := library.Digest(meta)
	if *expected == "" {
		fmt.Println(string(library.Canonical(map[string]any{"digest": digest, "count": len(rows), "losses": meta.Losses})))
		return nil
	}
	if *expected != digest || *output == "" {
		return library.Conflict
	}
	write := func(name string, b []byte) error {
		f, e := os.OpenFile(name, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		if _, e = f.Write(b); e != nil {
			f.Close()
			return e
		}
		return f.Close()
	}
	if e = write(*output+".json", library.Canonical(meta)); e != nil {
		return e
	}
	return write(*output, file)
}
