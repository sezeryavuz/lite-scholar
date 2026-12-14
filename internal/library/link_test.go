// SPDX-License-Identifier: Apache-2.0
package library

import (
	"strings"
	"testing"
)

func TestInertSourceLinks(t *testing.T) {
	for _, ok := range []string{"https://example.org", "https://Journals.Example.org/a/b", "https://example.org/gölge", "https://example.org/g%C3%B6lge%20ve%20%C4%B1s%C4%B1", "https://doi.org/10.0000/trial(2)"} {
		if !SafeLink(ok) {
			t.Error("lost link", ok)
		}
	}
	for i, bad := range []string{
		"http://example.org", "https://", "//example.org", "file:///local", "https://foo@example.org", "https://example.org:443", "https://example.org:", "https://example.org./", "https://foo..org", "https://a_b.org/", "https://-a.org", "https://a-.org", "https://foo.xn--abc", "https://xn--abc.org", "https://user.example.org@127.0.0.1", "https://127.0.0.1", "https://127.1", "https://2130706433", "https://0177.0.0.1", "https://0x7f.0x1", "https://[::1]", "https://[::ffff:127.0.0.1]", "https://localhost", "https://box.LOCALHOST", "https://foo.local", "https://metadata.google.internal", "https://printer.lan", "https://home.arpa", "https://тest.org", "https://exampKe.org", "https://example.org?k=v", "https://example.org?", "https://example.org#", "https://example.org/%3Fq=x", "https://example.org/%2E./file", "https://example.org/%00", "https://example.org/%0a", "https://example.org/%5c", "https://example.org/%252e%252e", "https://example.org//hidden", "https://example.org/%FF", "https://example.org/\u202eabc", "https://example.org/str ay", "https://" + strings.Repeat("x", 64) + ".org",
	} {
		if SafeLink(bad) {
			t.Error("unreviewed destination", i)
		}
	}
}

func TestSyntheticDiscussionLink(t *testing.T) {
	good := Edition{Source: "fixture", Kind: "story", Native: "701", Link: "https://example.org/hn/item?id=701"}
	if !validEditionLink(good) {
		t.Fatal("unrecognized discussion")
	}
	for _, change := range []func(*Edition){
		func(m *Edition) { m.Source = "csl" },
		func(m *Edition) { m.Kind = "article" },
		func(m *Edition) { m.Link += "&x=1" },
		func(m *Edition) { m.Link = "https://127.0.0.1/hn/item?id=701" },
		func(m *Edition) { m.Native = "701&x=1"; m.Link += "&x=1" },
		func(m *Edition) { m.Native = "702" },
	} {
		m := good
		change(&m)
		if validEditionLink(m) {
			t.Fatal("unexpected link accepted")
		}
	}
}
