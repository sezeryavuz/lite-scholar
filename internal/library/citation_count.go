// SPDX-License-Identifier: Apache-2.0
package library

import (
	"strconv"
	"time"
)

// CitationCount is a point observation. It is never a ranking vote, a
// number of independent studies or an assessment of the statement.
type CitationCount struct {
	Edition  string `json:"edition"`
	Provider string `json:"provider"`
	Captured string `json:"captured"`
	Count    int    `json:"count"`
}

func citationCounts(r Run, editions map[string]Edition) []CitationCount {
	var result []CitationCount
	seen := map[CitationCount]bool{}
	for _, o := range r.Observations {
		m, ok := editions[o.Edition]
		if !ok || o.Provider != "europepmc" || m.Source != o.Provider || m.Native != o.Native || o.Rights != "europepmc/authored-CC0" {
			continue
		}
		field := o.Fields["cited_by"]
		count, e := strconv.ParseUint(field, 10, 53)
		if e != nil || strconv.FormatUint(count, 10) != field {
			continue
		}
		if _, e = time.Parse(time.RFC3339Nano, o.Captured); e != nil {
			continue
		}
		row := CitationCount{Edition: o.Edition, Provider: o.Provider, Captured: o.Captured, Count: int(count)}
		if !seen[row] {
			seen[row] = true
			result = append(result, row)
		}
	}
	return result
}
