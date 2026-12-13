package library

import (
	"strings"
	"testing"
)

func TestNoRolloverAdvance(t *testing.T) {
	s := setup(t)
	q, e := s.Save(Question{Original: "Synthetic feed"})
	if e != nil {
		t.Fatal(e)
	}
	feed := func(base, id string) Run {
		out, e := s.Freeze(q, Run{Mode: "simulation", Base: base, Sources: []Coverage{{Source: "feed", Route: "en", Clock: "latest", Fingerprint: "request", Status: "ok"}}, Observations: []Observation{{Native: id, Route: "request"}}})
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	a := feed("", "first")
	b := feed(a.ID, "second")
	p, e := s.Progress(a.Lineage, "en")
	if e != nil || p.Run != a.ID || !strings.Contains(b.Windows[0].Gap, "rollover") || b.Complete || b.Sources[0].Checkpoint != "unchanged" {
		t.Fatal(e, p, b)
	}
	c := feed(b.ID, "first")
	if !c.Complete || c.Windows[0].Previous != a.ID {
		t.Fatal(c)
	}
}
func TestComparisonAfterLoss(t *testing.T) {
	s := setup(t)
	q, _ := s.Save(Question{Original: "Synthetic recovery"})
	records, e := s.Import([]Input{{Meta: Edition{Source: "sample", Title: "Prior finding", Native: "one", Rights: ExampleRights()}}})
	if e != nil {
		t.Fatal(e)
	}
	hit := HitFor(records[0], "", "", s.Now())
	keep := func(base, status string, hits []Hit) Run {
		r, e := s.Freeze(q, Run{Mode: "simulation", Base: base, Sources: []Coverage{{Source: "sample", Status: status}}, Hits: hits})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	a := keep("", "ok", []Hit{hit})
	b := keep(a.ID, "unavailable", nil)
	c := keep(b.ID, "partial", nil)
	d := keep(c.ID, "ok", []Hit{hit})
	diff, e := s.Compare(c, d)
	if e != nil || len(diff) != 1 || diff[0].Kind != "coverage recovered" {
		t.Fatal(e, diff)
	}
	if len(Diff(c, c)) != 0 {
		t.Fatal("gap repeated")
	}
	if len(Diff(c, d)) != 2 {
		t.Fatal("raw comparison unexpectedly changed")
	}
}

func TestWithdrawClearsWindowIdentifiers(t *testing.T) {
	s := setup(t)
	q, _ := s.Save(Question{Original: "Synthetic"})
	m, err := s.Import([]Input{{Meta: Edition{Title: "Anonymous study", Source: "feed", Native: "withdraw-this-native-id", Rights: ExampleRights()}}})
	if err != nil {
		t.Fatal(err)
	}
	hit := HitFor(m[0], "", "", s.Now())
	run, e := s.Freeze(q, Run{Mode: "simulation", Hits: []Hit{hit}, Sources: []Coverage{{Source: "feed", Route: "sample", Clock: "latest", Fingerprint: "k", Status: "ok"}}, Observations: []Observation{{Native: hit.Native, Route: "k", Edition: hit.Edition}}})
	if e != nil || len(run.Windows) != 1 || len(run.Windows[0].IDs) != 1 {
		t.Fatal(e)
	}
	if err = s.Revoke(hit.Edition); err != nil {
		t.Fatal(err)
	}
	replay, err := s.Run(run.ID)
	if err != nil || len(replay.Windows) != 0 || replay.Complete || len(replay.Hits) > 0 {
		t.Fatal("withdrawal", err)
	}
	var n int
	if s.DB.QueryRow("select count(*) from checkpoint where instr(content,?)", hit.Native).Scan(&n) != nil || n != 0 {
		t.Fatal("native ID retained")
	}
}

// A receipt can name an edition indirectly through a selection, a
// validator, a catalog header or an archive check.
func TestWithdrawRedactsCopyReceipts(t *testing.T) {
	s := setup(t)
	q, e := s.Save(Question{Original: "Fictional study"})
	if e != nil {
		t.Fatal(e)
	}
	const canary = "withdrawn-selection"
	batch, e := s.Import([]Input{{Meta: Edition{Title: "Fictional article", Source: "feed", Native: canary, Rights: ExampleRights()}}})
	if e != nil {
		t.Fatal(e)
	}
	hit := HitFor(batch[0], "", "", s.Now())
	c := Coverage{Source: "pmc_id", Operation: "resolve", HTTP: 200, Attempts: 1, Observed: 1, Bytes: 98, Status: "ok", Finished: "2026-10-11T00:04:00Z",
		PMC: &PMCCheck{PMCID: canary, Expected: canary}, Selection: []string{canary}, CatalogRecords: []CatalogHeader{{Identifier: canary}},
		Request: canary, Reason: canary, Validator: canary, Next: canary, FeedKeys: []string{canary}, Translated: canary, Frontier: []string{canary}}
	r, e := s.Freeze(q, Run{Mode: "copy", CopyFrom: hit.Edition, Hits: []Hit{hit}, Sources: []Coverage{c}})
	if e != nil {
		t.Fatal(e)
	}
	if err := s.Revoke(hit.Edition); err != nil {
		t.Fatal(err)
	}
	shown, err := s.Run(r.ID)
	if err != nil || len(shown.Sources) != 2 || shown.Status != "partial" {
		t.Fatal("missing rights warning", err)
	}
	if shown.CopyFrom != "" || strings.Contains(string(JSON(shown)), canary) {
		t.Error("private selection still visible")
	}
	receipt := shown.Sources[0]
	if receipt.Status != "ok" || receipt.Attempts != 1 || receipt.Observed != 1 || receipt.Finished != c.Finished || receipt.HTTP != 200 || receipt.Bytes != 98 {
		t.Error("lost fact of check")
	}
	var raw []byte
	if e = s.DB.QueryRow("select content from run where id=?", r.ID).Scan(&raw); e != nil || strings.Contains(string(raw), canary) || strings.Contains(string(raw), "copy_from") {
		t.Error("unredacted receipt persisted")
	}
}
