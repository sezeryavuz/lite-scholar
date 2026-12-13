// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// OperationLimits applies to the authored transport only. All caps intersect
// with remaining installation, grant, per-host and per-provider limits.
type OperationLimits struct {
	Pool     string `json:"pool"`
	PoolCap  int    `json:"pool_cap"`
	Cap      int    `json:"route_cap"`
	Cadence  int    `json:"spacing_ms"`
	Starts   int    `json:"fresh_minute_starts"`
	Duration int    `json:"timeout_ms"`
	Wire     int    `json:"wire_bytes"`
	Decoded  int    `json:"decoded_bytes"`
	Credits  int    `json:"included_units"`
	Parallel int    `json:"host_concurrency"`
	File     bool   `json:"confirmed_file"`
}

func limitsFor(p Profile, op string) OperationLimits {
	pool, cap := policy.Allocation(p.ID, p.feed())
	v := OperationLimits{Pool: pool, PoolCap: cap, Cap: 4, Cadence: IntervalMS(p.ID), Duration: 5000,
		Wire: library.MiB, Decoded: library.MiB, Parallel: 1}
	switch p.ID {
	case "openalex":
		v.Cap = 8
		switch op {
		case "search":
			v.Credits = 10
		case "incoming":
			v.Credits = 1
		}
	case "crossref", "crossref_polite":
		v.Cap = 8
	case "hn_official":
		v.Cap = 16
	case "pmc", "pmc_cloud":
		v.Cap = 1
		if op != "locate" {
			v.File = true
			v.Duration = 60000
			v.Pool = "confirmed file"
			v.PoolCap = 1
			v.Wire = 25 * library.MiB
			v.Decoded = v.Wire
		}
	case "github":
		if op == "releases" {
			v.Cadence = 120000
		}
	default:
		if p.feed() {
			v.Cap = 1
		}
	}
	zero := time.Unix(0, 0)
	v.Starts = policy.Fit(zero, zero, zero, time.Duration(v.Cadence)*time.Millisecond, min(v.Cap, v.PoolCap))
	return v
}
