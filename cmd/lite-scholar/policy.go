package main

import (
	"fmt"
	"io"
	"os"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

// The offline operator can impose a narrower boundary. No network, credential
// or grant switches are part of this input.
func operator(s *library.Store, l *policy.Ledger, confirm string) error {
	data, e := io.ReadAll(io.LimitReader(os.Stdin, 16385))
	var b policy.Bound
	if e != nil || len(data) > 16384 || library.Decode(data, &b) != nil || !b.Valid() || b.Limits == nil && b.Routes == nil {
		return library.Invalid
	}
	for name := range b.Routes {
		if _, ok := provider.Lookup(name); !ok {
			return library.Invalid
		}
	}
	current, e := l.Status()
	if e != nil {
		return e
	}
	digest := library.Digest([]any{s.Library, current.Operator, b})
	if confirm == "" {
		fmt.Println(string(library.JSON(map[string]any{"current": current.Operator, "requested": b, "digest": digest})))
		return nil
	}
	if digest != confirm {
		return library.Conflict
	}
	return l.SetOperator(b)
}
