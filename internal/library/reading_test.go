// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"testing"
)

func TestMappedQuotation(t *testing.T) {
	st := setup(t)
	const raw = "Ölçüm ve ﬁeld temper-\r\nature"
	const joined = "Ölçüm ve field temperature"
	doc := []byte("Results\n" + raw + "\n")
	ed, e := st.Import([]Input{{Meta: Edition{Title: "Typography", Source: "fixture", Version: "1", Native: "fold1", Rights: ExampleRights()}, Text: doc}})
	if e != nil {
		t.Fatal(e)
	}
	q, e := st.Save(Question{Original: "Typography"})
	if e != nil {
		t.Fatal(e)
	}
	r, e := st.Local(q.ID, "")
	if e != nil || len(r.Hits) != 1 {
		t.Fatal(e)
	}
	p, e := st.Passage(ed[0].ID, "Results", 8, 8+len(raw))
	if e != nil || p.Locator.Reading == nil || p.Locator.Reading.Text != joined || p.Quote != raw ||
		p.QuoteHash != Hash([]byte(raw)) || p.Hash != Hash(doc) {
		t.Fatal("locator", e)
	}
	ev := Event{Reviewer: "test", Kind: "evidence", Edition: p.ID, Run: r.ID, Hash: p.Hash, QuoteHash: p.QuoteHash, Locator: &p.Locator, Quote: raw, Confirm: true}
	changed := ev
	changed.Quote = joined
	changed.QuoteHash = Hash([]byte(joined))
	if _, err := st.Record(changed); err != Conflict {
		t.Fatal("reading substituted for source", err)
	}
	ev.Locator.Reading.Changes[0].Raw[0]++
	if _, err := st.Record(ev); err != Conflict {
		t.Fatal("bad map accepted", err)
	}
	ev.Locator.Reading = nil
	recorded, e := st.Record(ev)
	if e != nil || recorded.Locator.Reading == nil || recorded.Locator.Reading.Text != joined {
		t.Fatal("missing server-side map", e)
	}
	if ev.Locator.Reading != nil {
		t.Fatal("mutated caller")
	}
	for _, audience := range []string{"local", "share"} {
		bundle, e := st.Bundle(Export{Run: r.ID, Revision: st.Revision(), Audience: audience})
		if e != nil {
			t.Fatal(e)
		}
		data := Canonical(bundle)
		if bytes.Contains(data, []byte(joined)) != (audience == "local") {
			t.Error("projection", audience)
		}
		if _, e = VerifyBytes(data, Hash(data)); e != nil {
			t.Fatal("replay", e)
		}
		if audience == "local" {
			reviews := bundle.Payloads["reviews"].([]Event)
			reviews[0].Locator.Reading.Text = "altered"
			bundle.Hashes["reviews"] = Digest(reviews)
			bundle.Manifest = Digest(bundle.Hashes)
			if _, e = VerifyBytes(Canonical(bundle), ""); e != Damaged {
				t.Fatal("bad reading map", e)
			}
		}
	}
}
