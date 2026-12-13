// SPDX-License-Identifier: Apache-2.0
package library

// Compare facts for the same observation kind on the same edition. A
// release and its tag lookup have separate coverage and can arrive in
// different runs. A missing fact is not evidence of deletion.
type projectKey struct{ edition, kind string }
type projectObservations map[projectKey]map[string]string

func projectFacts(r Run) projectObservations {
	out := projectObservations{}
	for _, o := range r.Observations {
		if o.Provider != "github" || o.Edition == "" || o.Fields["project"] == "" {
			continue
		}
		key := projectKey{o.Edition, o.Kind}
		if _, found := out[key]; found {
			// Ambiguous repeated observations require review.
			out[key] = nil
		} else {
			out[key] = o.Fields
		}
	}
	return out
}

func projectChanges(h Hit, before, after projectObservations) []Change {
	if h.Source != "github" {
		return nil
	}
	var out []Change
	for _, kind := range []string{"repositories", "issues", "releases", "tag"} {
		k := projectKey{h.Edition, kind}
		a, b := before[k], after[k]
		if a == nil || b == nil || a["project"] != b["project"] || a["project_id"] != b["project_id"] || a["tag"] != b["tag"] {
			continue
		}
		add := func(field, description string) {
			if from, to := a[field], b[field]; from != "" && to != "" && from != to {
				out = append(out, Change{h.Family, h.Edition, description, from, to})
			}
		}
		n := len(out)
		switch kind {
		case "tag":
			add("commit", "release tag moved")
			add("tag_object", "tag object changed · commit unresolved")
			add("project_state", "tag verification changed")
		case "repositories":
			add("project_state", "repository state changed")
			add("reported_license", "reported license changed · review")
		case "issues":
			add("project_state", "issue state changed")
		case "releases":
			add("project_state", "release state changed")
			add("target", "release target changed")
		}
		add("archive_reference", "archive reference changed")
		if n == len(out) {
			add("updated", "project metadata updated")
		}
	}
	return out
}

// Keep changes already observed on a partially successful page. Supply
// only missing comparison facts from the most recent complete source run.
func includeMissingFacts(current, prior Run, source string) []Observation {
	out := append([]Observation(nil), current.Observations...)
	known := map[projectKey]bool{}
	for _, o := range current.Observations {
		if o.Provider == source {
			known[projectKey{o.Edition, o.Kind}] = true
		}
	}
	for _, o := range prior.Observations {
		if o.Provider != source {
			continue
		}
		if _, ok := known[projectKey{o.Edition, o.Kind}]; !ok {
			out = append(out, o)
		}
	}
	return out
}
