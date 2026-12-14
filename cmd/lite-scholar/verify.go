package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func verify(args []string) error {
	opts := flag.NewFlagSet("verify", flag.ContinueOnError)
	digest := opts.String("digest", "", "trusted SHA-256 of the complete canonical file")
	if err := opts.Parse(args); err != nil {
		return err
	}
	if opts.NArg() != 0 {
		return fmt.Errorf("pipe the canonical JSON or study ZIP file to standard input")
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 64*library.MiB+1))
	if err != nil {
		return library.Invalid
	}
	var result map[string]any
	if bytes.HasPrefix(raw, []byte("PK")) {
		result, err = exchange.VerifyArchive(raw, *digest)
	} else {
		result, err = library.VerifyBytes(raw, *digest)
	}
	if err != nil {
		return fmt.Errorf("verification failed: check the file and independently retained SHA-256")
	}
	_, err = os.Stdout.Write(library.Canonical(result))
	return err
}
