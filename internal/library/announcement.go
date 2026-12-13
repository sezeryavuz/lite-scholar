// SPDX-License-Identifier: Apache-2.0
package library

// PostDates are the owner's annotations. A conference date can span days.
// The announced report remains a separate, unverified bibliographic lead.
type PostDates struct {
	Start  string `json:"event_start,omitempty"`
	End    string `json:"event_end,omitempty"`
	Report string `json:"report_doi,omitempty"`
	Policy string `json:"policy_digest"`
}
