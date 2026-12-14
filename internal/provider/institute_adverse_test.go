// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"strings"
	"testing"
)

func TestInstituteBoundary(t *testing.T) {
	type edits [][2]string
	broken := func(op string, f Fixture, variants edits) {
		t.Helper()
		tm := fixtureTemplate(t, "oai_demo", op)
		raw := instituteExample(tm.Parameters, f)
		if p, e := Parse(tm, []byte(raw)); e != nil || p.Status != "ok" {
			t.Fatal("control", op, e, p.Status)
		}
		for i, v := range variants {
			body := strings.Replace(raw, v[0], v[1], 1)
			if body == raw {
				t.Fatal("ineffective mutation", op, i)
			}
			if p, e := Parse(tm, []byte(body)); e == nil && p.Status != "partial" {
				t.Error("accepted", op, i)
			}
		}
	}
	broken("identify", Fixture{}, edits{
		{"Example Field Institute", "Other institution"}, {"https://archive.example.org/oai", "https://example.org/oai"},
		{"2025-01-01", "2025-01-01T00:00:00Z"}, {"persistent", "transient"}, {"persistent", "no"},
		{"YYYY-MM-DD", "YYYY-MM-DDThh:mm:ssZ"}, {">2.0<", ">1.1<"},
		{"</Identify>", "<granularity>YYYY-MM-DD</granularity></Identify>"},
		{"</Identify>", "<baseURL>https://archive.example.org/oai</baseURL></Identify>"},
		{"</OAI-PMH>", "<ListRecords/></OAI-PMH>"}, {"</OAI-PMH>", "<unknown/></OAI-PMH>"},
		{"<Identify>", "<Identify xmlns=\"urn:foreign\">"},
	})
	broken("sets", Fixture{}, edits{
		{"field:canopy", "field:other"}, {"other", "field:canopy"}, {"Canopy observations", "Unapproved"},
		{"</ListSets>", "<resumptionToken>other</resumptionToken></ListSets>"},
		{"</setSpec>", "</setSpec><setSpec>second</setSpec>"}, {"verb=\"ListSets\"", "verb=\"Identify\""},
	})
	broken("resolve", Fixture{}, edits{
		{">oai:archive.example.org:701<", ">oai:archive.example.org:702<"},
		{"oai:archive.example.org:701", "oai:other.example.org:701"},
		{"<header>", "<header status=\"deleted\">"},
		{"<header>", "<header status=\"removed\">"},
		{"<header>", "<header><identifier>other</identifier>"},
		{"<header>", "<header><setSpec>other</setSpec>"},
		{">field:canopy<", ">field:other<"},
		{"2026-12-01", "2026-12-01T00:00:00Z"}, {"2026-12-01", "2026-12-11"},
		{"2026-12-01", "2024-10-11"},
		{"handle/0000/701", "handle/0000/702"},
		{"</dc:identifier>", "</dc:identifier><dc:identifier>10.0000/different</dc:identifier>"},
		{"</GetRecord>", "<resumptionToken/></GetRecord>"},
		{"<dc:title>Shade over orchards</dc:title>", ""},
		{"<dc:title>", "<dc:title><unknown/>"},
		{"<dc:language>en", "<dc:language>en?user"},
		{"2024-03", "2024-02-31"},
		{"</dc:date>", "</dc:date><dc:date>2018</dc:date>"},
		{"</record>", "<metadata/></record>"},
	})
	broken("pages", Fixture{TwoPages: true}, edits{
		{"2026-12-10T10:00:00Z", "2026-12-09T10:00:00Z"},
		{"from=\"2026-12-01\"", "from=\"2026-11-30\""},
		{"verb=\"ListRecords\"", "identifier=\"unexpected\" verb=\"ListRecords\""},
		{"<header>", "<header xmlns=\"bad\">"},
		{">2026-12-01<", ">2026-11-30<"},
		{"cursor=\"0\"", "cursor=\"1\""}, {"cursor=\"0\"", "cursor=\"invalid\""},
		{"completeListSize=\"3\"", "completeListSize=\"2\""}, {"completeListSize=\"3\"", "completeListSize=\"1\""},
		{"field+2/", "//other.host"}, {"field+2/", "catalogue+2/"}, {"field+2/", ""}, {"field+2/", "https://example.org/retry"},
		{"2027-02-01T00:00:00Z", "2026-12-01T00:00:00Z"},
		{"2027-02-01T00:00:00Z", "2026-12-10"},
		{"</ListRecords>", "<resumptionToken/></ListRecords>"},
		{"</OAI-PMH>", "<error code=\"noRecordsMatch\"/></OAI-PMH>"},
		{"</OAI-PMH>", "<ListRecords/></OAI-PMH>"},
	})
	tm := fixtureTemplate(t, "oai_demo", "pages")
	next, e := Follow(tm, instituteCursor)
	if e != nil {
		t.Fatal(e)
	}
	last := instituteExample(next.Parameters, Fixture{Refresh: true})
	for i, v := range (edits{
		{"</header>", "</header><metadata/>"}, {"status=\"deleted\"", ""},
		{"cursor=\"2\"", "cursor=\"1\""},
		{"<resumptionToken cursor=\"2\" completeListSize=\"3\"/>", ""},
		{"resumptionToken=\"field+2/\"", "resumptionToken=\"field+3/\""},
		{"resumptionToken=\"field+2/\"", "resumptionToken=\"field+2/\" set=\"field:canopy\""},
	}) {
		raw := strings.Replace(last, v[0], v[1], 1)
		if last == raw {
			t.Fatal("ineffective token mutation")
		}
		if p, e := Parse(next, []byte(raw)); e == nil && p.Status != "partial" {
			t.Error("invalid final token", i)
		}
	}
	for _, query := range []Template{tm, next, fixtureTemplate(t, "oai_demo", "resolve")} {
		for _, code := range []string{"badResumptionToken", "idDoesNotExist", "noRecordsMatch", "badArgument", "noSetHierarchy"} {
			msg := instituteEnvelope(query.Parameters, `<error code="`+code+`"/>`)
			p, e := Parse(query, []byte(msg))
			if query.Query == tm.Query && code == "noRecordsMatch" {
				if e != nil || p.Status != "empty" {
					t.Fatal("empty", e)
				}
			} else if e == nil && p.Status != "partial" {
				t.Error("unreported error", code)
			}
		}
	}
}

func TestInstituteResumedCount(t *testing.T) {
	tm := fixtureTemplate(t, "oai_demo", "pages")
	next, e := Follow(tm, instituteCursor)
	if e != nil {
		t.Fatal(e)
	}
	f := Fixture{TwoPages: true}
	a := instituteExample(tm.Parameters, f)
	b := instituteExample(next.Parameters, f)
	tail, e := Parse(next, []byte(b))
	if e != nil || tail.Status != "ok" || len(tail.Items) != 1 {
		t.Fatal("second", e)
	}
	for i, body := range []string{a,
		strings.Replace(a, `completeListSize="3"`, `completeListSize="4"`, 1),
		strings.ReplaceAll(a, "703", "702"),
	} {
		first, e := Parse(tm, []byte(body))
		if e != nil || first.Status != "ok" || first.Total == nil {
			t.Fatal("first", e)
		}
		prev := library.Coverage{Status: "ok", Preserved: true, Total: first.Total}
		instituteReceipt(tm, &prev, first.Items)
		receipt := library.Coverage{Status: "ok", Total: tail.Total}
		instituteSequence([]library.Coverage{prev}, &receipt, tail.Items)
		if (receipt.Status == "ok") != (i == 0) {
			t.Error("collection shifted", i)
		}
	}
}
