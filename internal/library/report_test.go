package library

import (
	"bytes"
	"testing"
)

func TestIndependentDigestAndEnvelope(t *testing.T) {
	st := setup(t)
	r, e := st.Example()
	if e != nil {
		t.Fatal(e)
	}
	for _, audience := range []string{"local", "share"} {
		b, e := st.Bundle(Export{Run: r.ID, Revision: st.Revision(), Audience: audience})
		if e != nil {
			t.Fatal(e)
		}
		data := Canonical(b)
		if _, e := VerifyBytes(data, Hash(data)); e != nil {
			t.Fatal(audience, e)
		}
		if _, e := VerifyBytes(data, "wrong"); e == nil {
			t.Fatal("wrong external hash")
		}
		if _, e := VerifyBytes(append(data, '\n'), ""); e == nil {
			t.Fatal("non-canonical bytes")
		}
		if _, e := VerifyBytes(bytes.Replace(data, []byte("2 C"), []byte("9 C"), 1), ""); e == nil {
			t.Fatal("changed span")
		}
		b.Request.Revision++
		if Verify(b, b.Manifest) {
			t.Fatal("uncovered envelope")
		}
		b.Request.Revision--
		if audience == "local" {
			if b.Payloads["report"] == nil || b.Payloads["provenance"] == nil || b.Payloads["strategy"] == nil {
				t.Fatal("missing report fields")
			}
		} else {
			if b.Payloads["strategy"] != nil || b.Payloads["provenance"] != nil || bytes.Contains(data, []byte("r1\"")) {
				t.Fatal("private export")
			}
		}
	}
}
func TestResealedAlteration(t *testing.T) {
	st := setup(t)
	r, e := st.Example()
	if e != nil {
		t.Fatal(e)
	}
	b, e := st.Bundle(Export{Run: r.ID, Revision: st.Revision(), Audience: "local"})
	if e != nil {
		t.Fatal(e)
	}
	digest := Hash(Canonical(b))
	review := b.Payloads["reviews"].([]Event)
	for i, v := range review {
		if v.Kind == "evidence" {
			review[i].Quote = "different text"
		}
	}
	b.Hashes["reviews"] = Digest(review)
	b.Manifest = Digest(b.Hashes)
	if !Verify(b, b.Manifest) {
		t.Fatal("test setup")
	}
	for _, expected := range []string{digest, ""} {
		if _, e := VerifyBytes(Canonical(b), expected); e == nil {
			t.Fatal("inconsistent quote accepted")
		}
	}
}
