// SPDX-License-Identifier: Apache-2.0
package validation

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Activity and follow-up artifacts have their own identities. A link from
// a reply to a study never turns the reply into an independent trial.
func TestDiscussionAndArtifactLineage(t *testing.T) {
	d, _ := load(t)
	st := db(t)
	var inputs []library.Input
	var links []library.Event
	add := func(id, work, study, kind, title, version string) {
		inputs = append(inputs, library.Input{Meta: library.Edition{ID: id, Native: id, Source: "fixture", Work: work, Study: study,
			Title: title, Version: version, Kind: kind, Rights: library.ExampleRights()}})
	}
	relate := func(edition, relation, target string) {
		links = append(links, library.Event{Kind: "relation", Edition: edition, Action: relation, Target: target,
			Reason: "authored relationship", Reviewer: "synthetic"})
	}
	for _, f := range d.Field[:120] {
		add(f.ID, f.Family, f.Study, "article", f.Title, f.Edition)
	}
	for _, f := range d.Roots {
		add(f.ID, f.ID, "", "story", f.Title, "1")
	}
	unlinked := map[string]bool{}
	for _, b := range d.Comments {
		var item struct{ ID, Parent, Work string }
		if json.Unmarshal(b, &item) != nil {
			t.Fatal("invalid comment")
		}
		add(item.ID, item.Parent, "", "comment", "Measurement reply "+item.ID, "1")
		relate(item.ID, "replies_to", item.Parent)
		if item.Work != "" {
			relate(item.ID, "reports_on", item.Work+"-v1")
		} else {
			unlinked[item.ID] = true
		}
	}
	for _, b := range d.Artifacts {
		var item struct {
			ID, Relation string
			Version      int
		}
		if json.Unmarshal(b, &item) != nil {
			t.Fatal("invalid artifact")
		}
		id := "dataset-" + item.ID
		add(id, id, "", "dataset", "Calibration file "+item.ID, fmt.Sprint(item.Version))
		relate(id, item.Relation, item.ID+"-v1")
	}
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("syndication-%d", i)
		add(id, "syndicated", "", "news", "Coverage of the same plot A measurement", "1")
		relate(id, "reports_on", d.Field[0].ID)
	}
	eds, e := st.Import(inputs)
	if e != nil || len(eds) != 514 || len(unlinked) != 120 {
		t.Fatal(e, len(eds), len(unlinked))
	}
	var hits []library.Hit
	for _, m := range eds {
		hits = append(hits, library.HitFor(m, "authored relationship", "", st.Now()))
	}
	q, e := st.Save(library.Question{Original: "Fictional discussions and linked artifacts"})
	if e != nil {
		t.Fatal(e)
	}
	run, e := st.Freeze(q, library.Run{Hits: hits, Sources: []library.Coverage{{Source: "fixture", Status: "ok"}}})
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range links {
		if _, e = st.Record(v); e != nil {
			t.Fatal(v.Action, e)
		}
	}
	report, e := st.Findings(run, st.Revision())
	if e != nil || report.Independent != 0 || report.StudyCount != 120 || len(report.Links) != 394 {
		t.Fatal(e, report.StudyCount, report.Independent, len(report.Links))
	}
	byLane := map[string]int{}
	for _, family := range report.Families {
		byLane[family.Lane]++
		if family.Lane == "discussion" && len(family.Editions) != 3 {
			t.Fatal("lost parent or reply")
		}
		if family.Lane == "news" && len(family.Editions) != 10 {
			t.Fatal("syndicated coverage inflated")
		}
		if family.Lane != "research" && len(family.Studies) != 0 {
			t.Fatal("derivative confirmation")
		}
	}
	if byLane["research"] != 120 || byLane["discussion"] != 120 || byLane["data"] != 24 || byLane["news"] != 1 {
		t.Fatal(byLane)
	}
	for _, v := range report.Links {
		if unlinked[v.Edition] && v.Action != "replies_to" {
			t.Fatal("invented work")
		}
		if v.Action == "supplements" {
			m, e := st.Edition(v.Edition)
			if e != nil || m.Version != "1" && m.Version != "2" {
				t.Fatal("lost artifact version")
			}
		}
	}
	t.Log("240 replies, 120 without work links, 24 versioned datasets, ten syndicated stories, zero added trial confirmations")
}

func TestNearNamesAndProposedMerges(t *testing.T) {
	st := db(t)
	var inputs []library.Input
	for i := 0; i < 20; i++ {
		for k := 0; k < 2; k++ {
			id := fmt.Sprintf("near-%d-%d", i, k)
			m := library.Edition{Native: id, Source: "synthetic", Kind: "article",
				Title: fmt.Sprintf("Canopy temperature · plot %02d", i), Date: "2025",
				DOI: fmt.Sprintf("10.0000/fixture.%02d", i), Language: "en", Version: "A", Rights: library.ExampleRights()}
			text := fmt.Sprintf("Results\nIndependent report %d in plot %d.", k, i)
			if k == 1 {
				switch i % 5 {
				case 0:
					m.DOI = "https://doi.org/" + m.DOI
				case 1:
					m.Title = fmt.Sprintf("Bitki örtüsü sıcaklığı · parsel %02d", i)
					m.Language = "tr"
				case 2:
					m.Version = "B"
					m.Native = fmt.Sprintf("near-%d-0", i)
				case 3:
					m.Title = "Notice · " + m.Title
					m.Date = "2026-12-01"
					m.Kind = "correction"
				case 4:
					m.Title = fmt.Sprintf("Cánopy temperature · plot %02d", i)
					m.Date = "2024"
				}
			}
			inputs = append(inputs, library.Input{Meta: m, Text: []byte(text)})
		}
	}
	inputs = append(inputs, inputs[:20]...)
	eds, e := st.Import(inputs)
	if e != nil {
		t.Fatal(e)
	}
	var hits []library.Hit
	seen := map[string]bool{}
	for i, m := range eds {
		if i >= 40 {
			if m.ID != eds[i-40].ID {
				t.Fatal("exact repeat missed")
			}
			continue
		}
		if seen[m.Work] {
			t.Fatal("merged without review")
		}
		seen[m.Work] = true
		hits = append(hits, library.HitFor(m, "near names", "", st.Now()))
	}
	q, e := st.Save(library.Question{Original: "Overlapping identifiers"})
	if e != nil {
		t.Fatal(e)
	}
	run, e := st.Freeze(q, library.Run{Hits: hits, Sources: []library.Coverage{{Source: "synthetic", Status: "ok"}}})
	if e != nil {
		t.Fatal(e)
	}
	report, e := st.Findings(run, 0)
	if e != nil || len(report.Families) != 40 || len(report.Suggestions) != 20 {
		t.Fatal(e, len(report.Families), len(report.Suggestions))
	}
	link := func(kind string) {
		for i := 0; i < 40; i += 2 {
			if _, e := st.Record(library.Event{Kind: "relation", Reviewer: "synthetic", Reason: "test reversal", Action: kind, Edition: eds[i].ID, Target: eds[i+1].ID}); e != nil {
				t.Fatal(e)
			}
		}
	}
	link("same_work")
	joined, e := st.Findings(run, st.Revision())
	if e != nil || len(joined.Families) != 20 {
		t.Fatal(e, len(joined.Families))
	}
	link("split")
	reversed, e := st.Findings(run, st.Revision())
	if e != nil || len(reversed.Families) != 40 {
		t.Fatal(e, len(reversed.Families))
	}
	history, e := st.Findings(run, 0)
	if e != nil || library.Digest(history) != library.Digest(report) {
		t.Fatal("changed old decisions")
	}
	for i, m := range eds[:40] {
		b, e := st.Read(m.ID, false)
		if e != nil || string(b) != string(inputs[i].Text) {
			t.Fatal("source drift", i)
		}
	}
	t.Log("20 near pairs suggested, zero false automatic merges, zero missed exact repeats, 20 reversible reviewed joins")
}
