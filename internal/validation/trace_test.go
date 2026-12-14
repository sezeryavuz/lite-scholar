// SPDX-License-Identifier: Apache-2.0
package validation

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Emit only the order observed by these tests. Never read a private library,
// run a second ranking pass, or pass the judgment keys into the search code.
func traceRanking(t *testing.T, question, method string, hits []library.Hit, precision, recall int) {
	if os.Getenv("LITE_RANK_TRACE") != "1" {
		return
	}
	type observation struct {
		Edition string         `json:"edition"`
		Family  string         `json:"family"`
		Votes   map[string]int `json:"votes,omitempty"`
	}
	order := make([]observation, len(hits))
	for i, h := range hits {
		order[i] = observation{h.Edition, h.Family, h.Votes}
	}
	row, err := json.Marshal(map[string]any{
		"suite": t.Name(), "question": question, "method": method,
		"precision_hits": precision, "recall_hits": recall, "order": order,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("RANKTRACE %s", row)
}
