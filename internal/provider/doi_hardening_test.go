// SPDX-License-Identifier: Apache-2.0
package provider

import "testing"

func TestDOIIdentityBoundaries(t *testing.T) {
	for i, q := range []Query{
		{Provider: "openalex", Op: "resolve", Terms: "ignored", ID: "W100"},
		{Provider: "openalex", Op: "search", Terms: "shade", ID: "W101"},
		{Provider: "openalex", Op: "incoming", ID: "W101", From: "2025-01-01", To: "2025-12-31"},
		{Provider: "crossref", Op: "notices", Terms: "ignored", ID: "10.0000/a"},
		{Provider: "crossref", Op: "search", Terms: "shade", ID: "10.0000/a"},
		{Provider: "crossref", Op: "search", Terms: "shade", Tag: "other"},
		{Provider: "crossref", Op: "search", Terms: "shade", Cursor: "unreviewed"},
	} {
		if _, e := Translate(q); e == nil {
			t.Error("ignored selector", i)
		}
	}
	oa := mustTemplate(Query{Provider: "openalex", Op: "resolve", ID: "W100"})
	for i, raw := range []string{
		`{"id":"W100","display_name":"Record","doi":"10.0000/a","ids":{"openalex":"https://openalex.org/W999"}}`,
		`{"id":"W100","display_name":"Record","doi":"10.0000/a","ids":{"doi":"10.0000/b"}}`,
		`{"id":"W100","display_name":"Record","publication_date":"2025-11-01","publication_year":2023}`,
		`{"id":"W100","display_name":"Record","locations_count":0,"locations":[{"doi":"10.0000/a"}]}`,
		`{"id":"W100","display_name":"Record","doi":"10.0000/a","primary_location":{"id":"doi:10.0000/a","doi":"10.0000/b"}}`,
		`{"id":"W100","display_name":"Record","is_retracted":"false"}`,
	} {
		if p, e := Parse(oa, []byte(raw)); e == nil && p.Status == "ok" {
			t.Error("accepted mismatched work", i)
		}
	}
	cr := mustTemplate(Query{Provider: "crossref", Op: "notices", ID: "10.0000/a"})
	for i, update := range []string{
		`"updated-by":[{"DOI":"10.0000/a","type":"retraction"}]`,
		`"updated-by":[{"DOI":"10.0000/b","type":"retraction","updated":{"date-parts":[[2026,2,31]]}}]`,
		`"updated-by":[{"DOI":"invalid","type":"correction"}]`,
		`"updated-by":false`,
		`"updated-by":[{"DOI":"10.0000/b","type":"retraction","source":"other"}]`,
		`"published":{"date-parts":[[2024,1,1,1]]}`,
	} {
		raw := `{"status":"ok","message":{"DOI":"10.0000/a","title":["Record"],` + update + "}}"
		if p, e := Parse(cr, []byte(raw)); e == nil && p.Status == "ok" {
			t.Error("accepted inconsistent DOI facts", i)
		}
	}
	raw := `{"status":"ok","message":{"DOI":"10.0000/a","title":["Correction"],"update-to":[{"DOI":"10.0000/b","type":"correction","updated":{"date-parts":[[2026,12,1]]}}]}}`
	if p, e := Parse(cr, []byte(raw)); e != nil || len(p.Items) != 1 || noticeAction(p.Items[0].Status) != "" {
		t.Error("update-to applied to the notice itself")
	}
}
