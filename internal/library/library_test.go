package library

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"
)

func setup(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	os.Chmod(dir, 0700)
	s, e := Open(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}
func TestCase(t *testing.T) {
	s := setup(t)
	r, e := s.Example()
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Passage("e2", "Results", -1, 0)
	if e != nil || p.Hash != "fad81859902770b919832147c5ade33440768818b5d4a3840e03b6af3fbcad01" || p.QuoteHash != "669443d0ae786f8a6a748745ecc39256fb14f0d4d2528d11dea27d0871c8e34b" || p.Locator.Bytes != [2]int{8, 63} {
		t.Fatal(p, e)
	}
	old, e := s.Passage("e1", "Results", -1, 0)
	if e != nil || old.Hash != "83671e63d85b09f18aa0d53e7ef276858be9e28df9197687d0e7dfa32b7d3f64" || old.Warning != "superseded" {
		t.Fatal(old, e)
	}
	before, e := s.Run("s0")
	if e != nil || before.Hits[0].Status != "unchecked" || r.Complete || len(r.Hits) != 10 {
		t.Fatal(before, e)
	}
	q, _ := s.Question("q1")
	q.Mode = "literal"
	for _, test := range []struct {
		query string
		n     int
	}{{"shade canopy temperature", 0}, {"noon canopy temperature", 3}, {"2 C", 1}, {"2 c", 0}} {
		q.Query = test.query
		hits, e := s.Search(q, 20)
		if e != nil || len(hits) != test.n {
			t.Errorf("%q: %v %v", q.Query, hits, e)
		}
	}
	q.Mode = "ranked"
	hits, e := s.Search(q, 20)
	if e != nil || len(hits) == 0 {
		t.Fatal(e, hits)
	}
	for i := 0; i < 10; i++ {
		if _, e = s.Record(Event{Edition: "e2", Run: "s1", Kind: "claim", Reviewer: "r2", Claim: fmt.Sprintf("yield %d", i), Reason: "no evidence", Stance: "supports"}); e == nil {
			t.Fatal("unsupported")
		}
	}
	x := Export{"s1", "local", s.Revision(), Capture}
	b, e := s.Bundle(x)
	if e != nil || !Verify(b, b.Manifest) {
		t.Fatal(e)
	}
	for _, v := range []string{"unsupported", "Contrary", "wrong setting", "429", "superseded"} {
		if !bytes.Contains(Canonical(b), []byte(v)) {
			t.Fatal(v)
		}
	}
	t.Log("manifest", b.Manifest, "file", Hash(Canonical(b)))
	x.Audience = "share"
	share, e := s.Bundle(x)
	if e != nil || bytes.Contains(Canonical(share), []byte(`"r1"`)) || bytes.Contains(Canonical(share), []byte("Does shade")) {
		t.Fatal(e)
	}
	if s.Revoke("e2") != nil {
		t.Fatal("revoke")
	}
	if _, e = s.Event("ev1"); e != Denied {
		t.Fatal(e)
	}
	redacted, e := s.Bundle(x)
	if e != nil || bytes.Contains(Canonical(redacted), []byte(p.Quote)) {
		t.Fatal(e)
	}
}
func TestTextAnchors(t *testing.T) {
	s := setup(t)
	for i := 0; i < 40; i++ {
		line := fmt.Sprintf("Öğle ısısı · işaret −%d.", i)
		prefix := "Özet\r\n" + line + "\nResults\n"
		text := []byte(prefix + line + "\n" + line)
		m := Edition{Title: "Ölçüm", Native: fmt.Sprint(i), Source: "fixtures", Language: "tr", Rights: ExampleRights()}
		items, e := s.Import([]Input{{Meta: m, Text: text}})
		if e != nil {
			t.Fatal(e)
		}
		p, e := s.Passage(items[0].ID, "Results", -1, 0)
		if e != nil || p.Quote != line || p.Hash != Hash(text) || p.Locator.Page != 1 || p.Locator.Paragraph != 1 || p.Locator.Bytes != [2]int{len(prefix), len(prefix) + len(line)} {
			t.Fatal(i, p, e)
		}
		v := Event{Kind: "evidence", Edition: p.ID, Hash: p.Hash, Quote: line, QuoteHash: p.QuoteHash, Confirm: true, Reviewer: "checker", Locator: &p.Locator}
		if _, e = s.Record(v); e != nil {
			t.Fatal(e)
		}
		if i < 20 {
			switch i % 5 {
			case 0:
				v.Hash = "tampered"
			case 1:
				v.Confirm = false
			case 2:
				v.Edition = "absent"
			case 3:
				v.Locator.Bytes[0]++
			case 4:
				v.Quote += "?"
			}
			if _, e = s.Record(v); e == nil {
				t.Fatal("false verification", i)
			}
		}
	}
}
func TestProfilesLockAndExpiry(t *testing.T) {
	s := setup(t)
	if again, e := Open(s.Root, true); e == nil {
		again.Close()
		t.Fatal("lock")
	}
	r := ExampleRights()
	r.Until = "2026-12-31T00:00:00Z"
	s.Now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	m, e := s.CSL([]byte(`[{"id":"t","title":"IŞIK İLE","language":"tr","issued":{"date-parts":[[2024]]}}]`), r)
	if e != nil {
		t.Fatal(e)
	}
	q := Question{Mode: "ranked", Query: "ışık", Language: "tr"}
	if hits, e := s.Search(q, 10); e != nil || len(hits) != 1 {
		t.Fatal(e, hits)
	}
	s.Close()
	s2, e := Open(s.Root, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s2.Close()
	if s2.Profile != Defaults(false) {
		t.Fatal("profile drift")
	}
	s2.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	if _, e := s2.Edition(m[0].ID); e != Denied {
		t.Fatal(e)
	}
	if hits, e := s2.Search(q, 10); e != nil || len(hits) != 0 {
		t.Fatal(e, hits)
	}
}
func FuzzIntake(f *testing.F) {
	for _, b := range []string{"{}", `{"a":1,"A":2}`, "\xff", "[[[[[[[[[[[[[[[[[0]]]]]]]]]]]]]]]]]", "%PDF-1.0"} {
		f.Add([]byte(b))
	}
	f.Fuzz(func(t *testing.T, b []byte) { var x any; _ = Decode(b, &x); _ = ValidText(b) })
}
