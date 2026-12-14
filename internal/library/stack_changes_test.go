// SPDX-License-Identifier: Apache-2.0
package library

import "testing"

func TestStackChanges(t *testing.T) {
	h := Hit{Edition: "one", Source: "stack", Lane: "discussion", Family: "thread"}
	sample := func(id, answer, accepted, license, updated string) Run {
		o := Observation{Provider: "stack", Edition: "one", Kind: "answer", Updated: updated, Fields: map[string]string{"site": "stackoverflow", "question_id": id, "answer_id": answer, "is_accepted": accepted, "license": license}}
		return Run{Hits: []Hit{h}, Observations: []Observation{o}}
	}
	a := sample("103", "512", "false", "CC BY-SA 3.0", "2026-12-01")
	b := sample("103", "512", "true", "CC BY-SA 4.0", "2026-12-03")
	b.Observations = append(b.Observations, b.Observations[0])
	d := Diff(a, b)
	if len(d) != 2 || d[0].Kind != "answer acceptance changed" || d[1].Kind != "reported post license changed · review" {
		t.Fatal("selection and rights", d)
	}
	if d := Diff(a, sample("103", "512", "false", "CC BY-SA 3.0", "2026-12-05")); len(d) != 1 || d[0].Kind != "thread activity" {
		t.Error("activity", d)
	}
	if d := Diff(b, sample("103", "512", "true", "", "2026-12-03")); len(d) != 1 || d[0].To != "unreported" {
		t.Error("missing license is ambiguous", d)
	}
	b.Observations = append(b.Observations, a.Observations[0])
	for _, other := range []Run{b, sample("104", "512", "true", "", ""), sample("103", "518", "true", "", "")} {
		if len(Diff(a, other)) != 0 {
			t.Error("ambiguous post state")
		}
	}
}
