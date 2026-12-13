// SPDX-License-Identifier: Apache-2.0
package library

// A repeated language hit can corroborate exactly the same dated state.
// Suppress conflicting state instead of picking a preferred language.
type postState struct {
	site, question, answer, count, answered, accepted, selected, edit, activity, license string
}

func stackFacts(r Run) map[string]postState {
	out := map[string]postState{}
	for _, o := range r.Observations {
		if o.Provider != "stack" || o.Edition == "" || o.Fields["site"] == "" || o.Fields["question_id"] == "" {
			continue
		}
		f := o.Fields
		current := postState{f["site"], f["question_id"], f["answer_id"], f["answers"], f["answered"], f["accepted_answer"], f["is_accepted"], f["last_edit"], o.Updated, f["license"]}
		if prior, ok := out[o.Edition]; ok && prior != current {
			out[o.Edition] = postState{}
		} else {
			out[o.Edition] = current
		}
	}
	return out
}

func stackChanges(h Hit, old, current map[string]postState) []Change {
	if h.Source != "stack" || h.Lane != "discussion" {
		return nil
	}
	a, b := old[h.Edition], current[h.Edition]
	if a.site == "" || a.site != b.site || a.question != b.question || a.answer != b.answer {
		return nil
	}
	var out []Change
	add := func(kind, from, to string) {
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
	if a.answer == "" {
		add("answer count changed", a.count, b.count)
		add("answered flag changed", a.answered, b.answered)
		add("reported accepted answer changed", a.accepted, b.accepted)
	} else {
		add("answer acceptance changed", a.selected, b.selected)
	}
	add("reported edit time changed", a.edit, b.edit)
	add("reported post license changed · review", a.license, b.license)
	if len(out) == 0 {
		add("thread activity", a.activity, b.activity)
	}
	return out
}
