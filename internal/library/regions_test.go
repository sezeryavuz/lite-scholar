// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/document"
)

func TestContinuedTable(t *testing.T) {
	if os.Getenv("LITE_CELLS") != "1" {
		t.Skip("run scripts/cells.sh with the contained reader")
	}
	s := setup(t)
	file := filepath.Join(t.TempDir(), "continued.pdf")
	if e := exec.Command("python3", "../../scripts/pdf_fixture.py", file, "0", "--continued").Run(); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	d, e := document.Read(t.Context(), document.Binary(), data, 0)
	if e != nil {
		t.Fatal(e)
	}
	saved, e := s.Import([]Input{{Meta: Edition{Title: "Continued measurements", Native: "continued-1", Source: "fixture", Media: "application/pdf", Tool: document.PDFTool, Rights: ExampleRights()}, Text: d.Text, Original: data}})
	if e != nil {
		t.Fatal(e)
	}
	m := saved[0]
	q, e := s.Save(Question{Original: "Continued measurements"})
	if e != nil {
		t.Fatal(e)
	}
	run, e := s.Local(q.ID, "")
	if e != nil || len(run.Hits) != 1 {
		t.Fatal(e)
	}
	var events []Event
	for i, value := range []string{"−2", "−1", "−3"} {
		a := bytes.Index(d.Text, []byte(value))
		p, e := s.Passage(m.ID, "Results", a, a+len(value))
		if e != nil || p.Locator.Page != i+4 {
			t.Fatal(i, e, p.Locator.Page)
		}
		l := p.Locator
		l.Table = "Table 1"
		l.Caption = "Table 1. Noon measurements, shade minus control"
		l.Row = []string{"Plot A", "Plot B", "Plot C"}[i]
		l.Column = "Noon difference (C)"
		l.Unit = "C"
		l.Note = "Compared sign on page."
		v := Event{Run: run.ID, Kind: "evidence", Reviewer: "fixture", Edition: m.ID, QuoteHash: p.QuoteHash, Hash: m.Hash, Original: m.Original, Quote: p.Quote, Locator: &l, Confirm: true}
		if i != 0 {
			v.Regions = []string{events[i-1].ID}
		}
		if i == 1 {
			bad := v
			for _, refs := range [][]string{{"unknown"}, {events[0].ID, events[0].ID}} {
				bad.Regions = refs
				if _, e = s.Record(bad); e == nil {
					t.Error("accepted missing or repeated related region")
				}
			}
		}
		stored, e := s.Record(v)
		if e != nil {
			t.Fatal(i, e)
		}
		if i == 1 {
			same := v
			same.Regions = []string{stored.ID}
			if _, e = s.Record(same); e == nil {
				t.Error("same page")
			}
		}
		events = append(events, stored)
	}
	for _, aud := range []string{"local", "share"} {
		b, e := s.Bundle(Export{Run: run.ID, Audience: aud, Revision: s.Revision()})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = VerifyBytes(Canonical(b), Digest(b)); e != nil {
			t.Fatal("valid chain", aud, e)
		}
		list := b.Payloads["reviews"].([]Event)
		if len(list) != 3 {
			t.Fatal("row count", len(list))
		}
		for _, refs := range [][]string{{"missing"}, {list[2].ID}, {list[0].ID, list[0].ID}, {list[1].ID}} {
			list[1].Regions = refs
			b.Hashes["reviews"] = Digest(list)
			b.Manifest = Digest(b.Hashes)
			if _, e = VerifyBytes(Canonical(b), ""); e == nil {
				t.Error("unverified link after reseal", aud)
			}
		}
	}
	restore := events[0]
	bad := restore
	bad.Quote = "wrong"
	if _, e = s.DB.Exec("update event set content=? where id=?", JSON(bad), bad.ID); e != nil {
		t.Fatal(e)
	}
	for _, ev := range events {
		if _, e = s.Event(ev.ID); e == nil {
			t.Error("related region bypassed validation")
		}
	}
	if _, e = s.DB.Exec("update event set content=? where id=?", JSON(restore), restore.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Event(events[2].ID); e != nil {
		t.Fatal("valid after restoration", e)
	}
	m.Rights.Quote = false
	if _, e = s.DB.Exec("update edition set meta=? where id=?", JSON(m), m.ID); e != nil {
		t.Fatal(e)
	}
	b, e := s.Bundle(Export{Run: run.ID, Audience: "share", Revision: s.Revision()})
	if e != nil || bytes.Contains(Canonical(b), []byte("Plot C")) {
		t.Fatal("omitted regions", e)
	}
	if _, e = VerifyBytes(Canonical(b), Digest(b)); e != nil {
		t.Fatal("omitted chain", e)
	}
	t.Log("verified three linked cells on physical pages four, five and six")
}
