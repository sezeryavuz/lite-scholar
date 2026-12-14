// SPDX-License-Identifier: Apache-2.0
package server

import (
	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
)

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
	if x.Format != "" && !exchange.ArchiveFormat(x.Format) {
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
	a.zip, a.bibliography, e = exchange.Archive(body, x.Format)
	if e != nil {
		return a, e
	}
	a.digest = library.Hash(a.zip)
	return a, nil
}
