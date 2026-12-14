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

func TestQuoteOmissionRequiresRightsAndCoordinates(t *testing.T) {
	for _, audience := range []string{"local", "share"} {
		s := setup(t)
		run, e := s.Example()
		if e != nil {
			t.Fatal(e)
		}
		m, e := s.Edition("e2")
		if e != nil {
			t.Fatal(e)
		}
		m.Rights.Quote = false
		if _, e = s.DB.Exec("update edition set meta=? where id=?", JSON(m), m.ID); e != nil {
			t.Fatal(e)
		}
		for _, tc := range []string{"valid", "missing disclosure", "extra disclosure", "retained section", "wrong edition", "absent fingerprint", "false permission", "altered range", "unmarked text"} {
			if tc == "false permission" && audience == "share" {
				continue
			}
			t.Run(audience+"/"+tc, func(t *testing.T) {
				bundle, e := s.Bundle(Export{Run: run.ID, Audience: audience, Revision: s.Revision()})
				if e != nil {
					t.Fatal(e)
				}
				reviews := bundle.Payloads["reviews"].([]Event)
				var ev *Event
				for i := range reviews {
					if reviews[i].ID == "ev1" {
						ev = &reviews[i]
					}
				}
				if ev == nil || ev.Quote != "" || ev.Confirm || ev.Locator.Section != "" || ev.Locator.Bytes != [2]int{8, 63} {
					t.Fatal("redaction")
				}
				switch tc {
				case "missing disclosure":
					bundle.Omissions = nil
				case "extra disclosure":
					bundle.Omissions = append(bundle.Omissions, omittedQuote)
				case "retained section":
					ev.Locator.Section = "private"
				case "wrong edition":
					ev.Edition = "e1"
				case "absent fingerprint":
					ev.QuoteHash = ""
				case "altered range":
					ev.Locator.Bytes = [2]int{9, 7}
				case "unmarked text":
					ev.Quote = "restricted"
				case "false permission":
					bundle.Payloads["provenance"].(map[string]any)["e2"].(map[string]any)["permission"] = ExampleRights()
				}
				// Deliberately recompute every untrusted envelope field. Internal
				// consistency still matters when no trusted digest was supplied.
				bundle.Payloads["control"] = bundle.control()
				for k, v := range bundle.Payloads {
					bundle.Hashes[k] = Digest(v)
				}
				bundle.Manifest = Digest(bundle.Hashes)
				if !Verify(bundle, bundle.Manifest) {
					t.Fatal("test setup")
				}
				result, err := VerifyBytes(Canonical(bundle), "")
				if (err == nil) != (tc == "valid") || err == nil && result["quote_digests"] != 0 {
					t.Fatal("omission accepted incorrectly", err)
				}
			})
		}
	}
}
