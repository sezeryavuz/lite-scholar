// SPDX-License-Identifier: Apache-2.0
package library

import "testing"

func TestLiteralDoesNotDependOnSelectedLanguage(t *testing.T) {
	s := setup(t)
	ed := Edition{Title: "ISI ADASI", Source: "fiction", Native: "TR-1", Language: "tr", Date: "2025", Rights: ExampleRights()}
	other := ed
	other.Source = "second"
	other.Language = "en"
	other.Date = ""
	other.Native = "EN-1"
	inputs := []Input{{Meta: ed, Text: []byte("Results\r\n“İklim, IŞIK.”")}, {Meta: other, Text: []byte("Results\r\n“İklim, IŞIK.”")}}
	if _, e := s.Import(inputs); e != nil {
		t.Fatal(e)
	}
	for _, language := range []string{"tr", "en", ""} {
		for _, item := range []struct {
			q string
			n int
		}{
			{"ISI ADASI", 2}, {"“İklim, IŞIK.”", 2}, {"IŞIK", 2}, {"ısı adası", 0}, {"ISI ADASI.", 0},
			{"iklim", 0}, {"Results\r\n“İklim", 2}, {"Results\n“İklim", 0},
		} {
			h, e := s.Search(Question{Mode: "literal", Language: language, Query: item.q, From: "2025-07-31", To: "2025-12-31"}, 20)
			if e != nil || len(h) != item.n {
				t.Errorf("%s literal %q count %d expected %d err %v", language, item.q, len(h), item.n, e)
			}
		}
	}
}

func TestIdentifierWrappersAndCollisions(t *testing.T) {
	s := setup(t)
	m := Edition{Title: "Version A", Native: "edition-1", Kind: "article", DOI: "10.0000/Case-A(2)", Source: "archive", Rights: ExampleRights()}
	n := m
	n.Title = "Version B"
	n.Native = "edition-2"
	n.DOI = "https://doi.org/10.0000/case-a(2)"
	data, e := s.Import([]Input{{Meta: m}, {Meta: n}})
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"", "doi:", " DOI: ", "https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/"} {
		h, e := s.Search(Question{Mode: "identifier", Query: p + "10.0000/CaSe-A(2)"}, 20)
		if e != nil || len(h) != 2 || h[0].Family == h[1].Family {
			t.Errorf("wrapper %q count %d", p, len(h))
		}
	}
	for _, v := range []string{"10.0000/Kelvin", "10.0000/İ", "https://doi.org/doi:10.0000/case-a(2)",
		"10.0000/../../a", "10.0000/./b", "10.0000//a", "10.0000/%2e%2e/escape", "10.0000/quoted?value=1",
		"10.0000/record.", "10.0000/record#key", "https://example.org/10.0000/case-a(2)"} {
		if DOI(v) != "" {
			t.Error("ambiguous or unsafe join key", v)
		}
	}
	for _, id := range []string{data[0].ID, "archive:edition-1"} {
		h, e := s.Search(Question{Mode: "identifier", Query: id}, 20)
		if e != nil || len(h) != 1 || h[0].Edition != data[0].ID {
			t.Error(id, e)
		}
	}
	read, e := s.Edition(data[0].ID)
	if e != nil || read.DOI != m.DOI {
		t.Fatal("lost original")
	}
}
