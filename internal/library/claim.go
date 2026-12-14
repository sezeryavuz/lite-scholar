// SPDX-License-Identifier: Apache-2.0
package library

import (
	"strings"
	"unicode/utf8"
)

func reviewText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != ""
}

// A stance records a human assessment. It cannot invent a source type,
// stand in for a missing abstract, or cite a body span as abstract text.
func claimContext(v Event, m Edition) bool {
	if v.Run == "" || v.Edition != m.ID || !reviewText(v.Claim) || !reviewText(v.Reason) ||
		!one(v.Form, "", "interpretation", "paraphrase") || v.Form == "paraphrase" && len(v.Evidence) == 0 ||
		v.Conditions != "" && (len(v.Conditions) > 512 || !reviewText(v.Conditions)) ||
		v.Methods != "" && (len(v.Methods) > 2048 || !reviewText(v.Methods)) ||
		v.Edition == "" && len(v.Evidence) > 0 {
		return false
	}
	switch v.Stance {
	case "supports", "challenges", "mixed":
		return len(v.Evidence) > 0 && one(m.Lane(), "research", "data")
	case "abstract only":
		return len(v.Evidence) == 0 && one(m.Lane(), "research", "data") && reviewText(m.Abstract)
	case "discussion":
		return one(m.Lane(), "discussion", "news")
	case "unsupported", "unresolved":
		return true
	}
	return false
}
