// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"testing"
)

func TestHandoffPrivateFields(t *testing.T) {
	st := setup(t)
	r, e := st.Example()
	if e != nil {
		t.Fatal(e)
	}
	const marker = "fictional-private-marker"
	r.Manual = &ManualWindow{Depth: 2, Extended: true, Action: marker + "-manual"}
	r.Hits[0].Family = marker + "-family"
	r.Hits[0].Study = marker + "-trial"
	r.Hits[0].Votes = map[string]int{marker + "-vote": 1}
	r.Hits[0].Native = marker + "-key"
	r.Hits[0].Why = marker + "-explain"
	r.Observations = []Observation{{Provider: "fixture", Native: marker + "-observation"}}
	r.Sources = append(r.Sources, Coverage{
		Source: "fixture", Operation: "search", Status: "throttled", HTTP: 429, Attempts: 1, Observed: 1, Skipped: 4, Page: 2,
		Checkpoint: marker + "-resume", Reason: marker + "-message", Loss: marker + "-loss", From: marker + "-start", To: marker + "-end",
		Cache: marker + "-cache", Request: marker + "-request", Frontier: []string{marker + "-queue"}, Receipts: []string{marker + "-receipt"}, Next: marker + "-token",
	})
	r.Complete = false
	r.Status = "partial"
	if _, e = st.DB.Exec("update run set content=? where id=?", JSON(r), r.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = st.Record(Event{Edition: "e2", Kind: "notice", Action: "corrected", Reporter: marker + "-reporter", Reviewer: marker + "-reviewer", Note: marker + "-note", Reason: marker + "-reason"}); e != nil {
		t.Fatal(e)
	}
	for _, aud := range []string{"share", "local"} {
		b, e := st.Bundle(Export{Run: r.ID, Revision: st.Revision(), Audience: aud})
		if e != nil {
			t.Fatal(e)
		}
		data := Canonical(b)
		if _, e = VerifyBytes(data, Hash(data)); e != nil {
			t.Fatal(aud, e)
		}
		view := b.Payloads["run"].(Run)
		last := view.Sources[len(view.Sources)-1]
		if view.Complete || view.Status != "partial" || last.Status != "throttled" || last.HTTP != 429 || last.Attempts != 1 || last.Skipped != 4 || last.Page != 2 || last.Source != "fixture" {
			t.Fatal("coverage lost")
		}
		if aud == "local" {
			if !bytes.Contains(data, []byte(marker+"-vote")) || !bytes.Contains(data, []byte(marker+"-message")) {
				t.Fatal("local provenance lost")
			}
			continue
		}
		if bytes.Contains(data, []byte(marker)) {
			t.Error("private marker escaped in redacted handoff")
		}
		if !bytes.Contains(data, []byte("A. Example")) {
			t.Error("missing item credit")
		}
	}
}

func TestHandoffCSL(t *testing.T) {
	s := setup(t)
	public := ExampleRights()
	public.Attribution = "Public source credit"
	public.Reviewer = "local-marker"
	public.Evidence = "private-marker"
	body := []byte(`[{"id":"opaque-marker","title":"Outdoor shade","type":"article-journal","author":[{"family":"private-marker"}],"URL":"https://example.org/private-marker","abstract":"unpublished-marker","issued":{"date-parts":[[2026,11]]}}]`)
	entries, err := s.CSL(body, public)
	if err != nil || len(entries) != 1 {
		t.Fatal(err)
	}
	private := public
	private.Redistribute = false
	private.Attribution = "protected-marker"
	if _, err = s.CSL([]byte(`[{"id":"internal-marker","title":"Outdoor shade private-marker","type":"article"}]`), private); err != nil {
		t.Fatal(err)
	}
	q, err := s.Save(Question{Original: "Private question-marker", Query: "shade", Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Local(q.ID, "")
	if err != nil || len(r.Hits) != 2 {
		t.Fatal(err, len(r.Hits))
	}
	x := Export{Run: r.ID, Audience: "share", Revision: s.Revision()}
	b, err := s.Bundle(x)
	if err != nil {
		t.Fatal(err)
	}
	data := Canonical(b)
	if bytes.Contains(data, []byte("-marker")) || !bytes.Contains(data, []byte("Public source credit")) || !bytes.Contains(data, []byte("Outdoor shade")) {
		t.Fatal("imported field projection")
	}
	view := b.Payloads["run"].(Run)
	if view.Complete || view.Status != "partial" || len(view.Hits) != 1 || view.Hits[0].Link != "" || view.Hits[0].Edition != entries[0].ID {
		t.Fatal("restricted record counted")
	}
	if digest, e := StreamDigest(b); e != nil || digest != Hash(data) {
		t.Fatal("stream differs from persisted bytes")
	}
	if _, err = VerifyBytes(data, Hash(data)); err != nil {
		t.Fatal(err)
	}
	x.Audience = "local"
	if owner, err := s.Bundle(x); err != nil || !bytes.Contains(Canonical(owner), []byte("https://example.org/private-marker")) {
		t.Fatal("private original lost", err)
	}
}

func TestHandoffRelationships(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Bundle(Export{Run: r.ID, Audience: "share", Revision: s.Revision()})
	if e != nil {
		t.Fatal(e)
	}
	hits := map[string]Hit{}
	for _, h := range b.Payloads["run"].(Run).Hits {
		hits[h.Edition] = h
	}
	x, y, z := hits["e2"], hits["ej"], hits["eb"]
	if x.Study == "" || x.Family == "" || x.Family != y.Family || x.Study != y.Study || x.Family == z.Family || x.Study == z.Study || x.Family == "wA" || x.Study == "trial-A" {
		t.Fatal("link labels")
	}
	for _, ev := range b.Payloads["reviews"].([]Event) {
		if ev.Reviewer != "" || ev.Note != "" || ev.Claim != "" || ev.Reporter != "" || ev.Run != "" || ev.Scope != "" || ev.Prior != "" || ev.Reason != "" {
			t.Error("editorial fields present")
		}
		if ev.Kind == "relation" && hits[ev.Target].Edition == "" {
			t.Error("unknown target")
		}
	}
}

func TestResealedHandoff(t *testing.T) {
	st := setup(t)
	r, e := st.Example()
	if e != nil {
		t.Fatal(e)
	}
	for _, what := range []string{"raw coverage", "labels", "ranking", "reviewer", "annotation", "extra report", "credit for excluded record", "extra payload", "private citation", "unknown omission"} {
		t.Run(what, func(t *testing.T) {
			b, e := st.Bundle(Export{Run: r.ID, Audience: "share", Revision: st.Revision()})
			if e != nil {
				t.Fatal(e)
			}
			run := b.Payloads["run"].(Run)
			events := b.Payloads["reviews"].([]Event)
			switch what {
			case "raw coverage":
				run.Sources[0].Reason = "private"
			case "labels":
				run.Hits[0].Family = "my study"
			case "ranking":
				run.Hits[0].Votes = map[string]int{"private": 1}
			case "reviewer":
				events[0].Reviewer = "private"
			case "annotation":
				events[0].Note = "private"
			case "extra report":
				b.Payloads["report"].(map[string]any)["private"] = "field"
			case "credit for excluded record":
				b.Payloads["disclosure"].(map[string]any)["credits"].(map[string]string)["unlisted"] = "private"
			case "extra payload":
				b.Payloads["raw"] = "private"
			case "private citation":
				b.Payloads["csl-json"].([]any)[0].(map[string]any)["note"] = "private"
			case "unknown omission":
				b.Omissions = append(b.Omissions, "unlisted")
			}
			b.Payloads["run"] = run
			b.Payloads["control"] = b.control()
			for k, p := range b.Payloads {
				b.Hashes[k] = Digest(p)
			}
			b.Manifest = Digest(b.Hashes)
			if _, e := VerifyBytes(Canonical(b), ""); e != Damaged {
				t.Error("accepted an inconsistent projection", e)
			}
		})
	}
}
