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

// Entry hashes describe metadata observations only. Never infer a change
// to the article, an author's conclusion or the effective status of a rule.
func feedFacts(r Run) map[string]Observation {
	out := map[string]Observation{}
	for _, o := range r.Observations {
		if o.Fields["feed_format"] == "" || o.Fields["feed"] == "" || o.Digest == "" || o.Edition == "" || o.Fields["entry_hash"] != o.Digest {
			continue
		}
		if old, seen := out[o.Edition]; seen && old.Digest != o.Digest {
			out[o.Edition] = Observation{}
		} else {
			out[o.Edition] = o
		}
	}
	return out
}
func feedChanges(h Hit, past, current map[string]Observation) []Change {
	a, b := past[h.Edition], current[h.Edition]
	if a.Edition == "" || b.Edition == "" || a.Digest == b.Digest || a.Provider != h.Source || b.Provider != h.Source || a.Native != h.Native || b.Native != h.Native || a.Fields["feed"] != b.Fields["feed"] {
		return nil
	}
	var out []Change
	add := func(key, kind string) {
		from, to := a.Fields[key], b.Fields[key]
		if from == to {
			return
		}
		if from == "" {
			from = "unreported"
		}
		if to == "" {
			to = "unreported"
		}
		out = append(out, Change{h.Family, h.Edition, kind, from, to})
	}
	add("reported_stage", "announced specification stage · review")
	add("specification_date", "announced document date changed")
	add("mentioned_doi", "paper reference changed · review")
	if len(out) == 0 {
		add("specification", "announced document pointer changed · review")
	}
	if len(out) == 0 {
		add("updated", "feed entry updated")
	}
	if len(out) == 0 {
		out = append(out, Change{Family: h.Family, Edition: h.Edition, Kind: "feed metadata changed · review"})
	}
	return out
}
