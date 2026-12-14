package main

import (
	"io"
	"os"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// The offline operator makes a separate choice for retention and quotas.
// Unspecified limits retain the installation's existing values.
func storage(st *library.Store, confirm string) error {
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
	var patch struct {
		Saved      *int64
		Cache      *int64
		CacheHours *int   `json:"cache_hours"`
		LogBytes   *int64 `json:"log_bytes"`
		LogHours   *int   `json:"log_hours"`
	}
	if err != nil || len(b) > 4096 || library.Decode(b, &patch) != nil {
		return library.Invalid
	}
	want := st.Profile
	if patch.Saved != nil {
		want.Saved = *patch.Saved
	}
	if patch.Cache != nil {
		want.Cache = *patch.Cache
	}
	if patch.CacheHours != nil {
		want.CacheHours = *patch.CacheHours
	}
	if patch.LogBytes != nil {
		want.LogBytes = *patch.LogBytes
	}
	if patch.LogHours != nil {
		want.LogHours = *patch.LogHours
	}
	plan, err := st.StoragePolicy(want, confirm)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(library.Canonical(plan))
	return err
}
