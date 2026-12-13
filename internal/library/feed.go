// SPDX-License-Identifier: Apache-2.0
package library

// FirstSeen records the first available local capture for this exact
// source key. A withdrawn edition cannot supply metadata to a later one.
func (s *Store) FirstSeen(m Edition) (string, error) {
	var id string
	if m.ID == "" || m.Work == "" || m.Native == "" || m.Source == "" {
		return "", Invalid
	}
	err := s.DB.QueryRow("select id from edition where source=? and native=? and family=? and id not in (select id from revoked) order by rowid limit 1", m.Source, m.Native, m.Work).Scan(&id)
	if err != nil {
		return "", Missing
	}
	first, err := s.Edition(id)
	if err == Denied {
		return m.Retrieved, nil
	}
	if err != nil || first.Retrieved == "" || first.Work != m.Work || first.Source != m.Source || first.Native != m.Native {
		return "", Damaged
	}
	return first.Retrieved, nil
}

// FeedStamp identifies a captured representation without retaining a body,
// publisher token, cookie or arbitrary response header.
type FeedStamp struct {
	Tag      string `json:"tag_sha256,omitempty"`
	Modified string `json:"last_modified,omitempty"`
	Body     string `json:"body_sha256"`
	State    string `json:"projection_sha256"`
}
