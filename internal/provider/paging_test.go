// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Construct independent response envelopes with one final record on page two.
func pageCase(t *testing.T, q Query) []byte {
	t.Helper()
	size := 50
	if q.Provider == "zenodo" {
		size = 25
	}
	n := size
	if q.Page == 1 {
		n = 1
	}
	var rows []any
	var xml strings.Builder
	for i := 0; i < n; i++ {
		id := q.Page*size + i + 1
		doi := fmt.Sprintf("10.0000/t%04d", id)
		row := obj{"title": "Shade", "id": id}
		switch q.Provider {
		case "arxiv":
			fmt.Fprintf(&xml, `<entry><id>https://arxiv.org/abs/2601.%05dv1</id><title>Shade</title><published>2026-01-01T00:00:00Z</published><updated>2026-01-01T00:00:00Z</updated><author><name>Example</name></author></entry>`, id)
		case "datacite":
			row["id"] = doi
			row["type"] = "dois"
			row["attributes"] = obj{"doi": doi, "types": obj{"resourceTypeGeneral": "Dataset"}, "state": "findable", "publicationYear": 2026, "titles": []any{obj{"title": "Noon"}}}
		case "zenodo":
			row["status"] = "published"
			row["metadata"] = obj{"resource_type": obj{"type": "dataset"}, "publication_date": "2026-02-14", "access_right": "open", "title": "Shade"}
		case "trdizin":
			row["year"] = 2026
		case "pubmed":
			rows = append(rows, strconv.Itoa(id))
			continue
		case "github":
			name := fmt.Sprintf("demo%d", id)
			row = obj{"id": id, "name": name, "owner": obj{"login": "example"}, "full_name": "example/" + name, "visibility": "public", "private": false, "archived": false, "disabled": false, "topics": []string{"shade"}, "html_url": "https://github.com/example/" + name, "created_at": "2026-10-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z"}
		case "stack":
			row = obj{"question_id": id, "title": "Shade sensor", "creation_date": 1796893200, "last_activity_date": 1796894100, "answer_count": 0, "is_answered": false, "link": fmt.Sprintf("https://stackoverflow.com/q/%d", id)}
		case "openaire":
			row["id"] = fmt.Sprintf("demo::product-%d", id)
			row["type"] = "dataset"
			row["mainTitle"] = "Noon readings"
			row["pids"] = []any{obj{"scheme": "doi", "value": doi}}
		case "openml":
			row["did"] = id
			row["name"] = "Canopy-demo"
			row["version"] = id
			row["status"] = "active"
		case "europepmc":
			row["source"] = "MED"
		case "doaj":
			xml.WriteString(directoryItem(id, "2026-11-10", "Shade"))
		default:
			t.Fatal("missing fixture")
		}
		rows = append(rows, row)
	}
	count := size + 1
	switch q.Provider {
	case "arxiv":
		return []byte(fmt.Sprintf(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:os="http://a9.com/-/spec/opensearch/1.1/"><os:totalResults>%d</os:totalResults><os:startIndex>%d</os:startIndex>%s</feed>`, count, q.Page*size, xml.String()))
	case "doaj":
		if q.Page == 0 {
			xml.WriteString("<resumptionToken>all:page2+=/</resumptionToken>")
		}
		return []byte(directoryStart + xml.String() + directoryEnd)
	case "pubmed":
		return library.JSON(obj{"esearchresult": obj{"count": strconv.Itoa(count), "retstart": q.Page * size, "querytranslation": "shade[Title/Abstract]", "idlist": rows}})
	case "datacite":
		envelope := obj{"data": rows, "meta": obj{"total": count, "page": q.Page + 1, "totalPages": 2}}
		if q.Page == 0 {
			envelope["links"] = obj{"next": "https://unexpected.invalid/untrusted?original=redacted"}
		}
		return library.JSON(envelope)
	case "zenodo":
		return library.JSON(obj{"hits": obj{"hits": rows, "total": obj{"relation": "eq", "value": count}}})
	case "trdizin":
		return library.JSON(obj{"items": rows, "page": q.Page + 1, "total": count})
	case "github":
		return library.JSON(obj{"items": rows, "total_count": count, "incomplete_results": false})
	case "stack":
		return library.JSON(obj{"items": rows, "has_more": q.Page == 0, "quota_remaining": 100 - q.Page})
	case "openaire":
		return library.JSON(obj{"header": obj{"numFound": count, "page": q.Page + 1, "pageSize": 50}, "results": rows})
	case "openml":
		return library.JSON(obj{"data": obj{"dataset": rows}})
	case "europepmc":
		envelope := obj{"resultList": obj{"result": rows}, "hitCount": count}
		if q.Page == 0 {
			envelope["nextCursorMark"] = "query+next/=="
		}
		return library.JSON(envelope)
	}
	t.Fatal("unknown provider")
	return nil
}

func TestSpecialistPaging(t *testing.T) {
	for _, tc := range []struct{ source, op, key, value string }{
		{"arxiv", "search", "start", "50"},
		{"pubmed", "search", "retstart", "50"},
		{"datacite", "search", "page[number]", "2"},
		{"zenodo", "search", "page", "2"},
		{"trdizin", "search", "page", "2"},
		{"github", "repositories", "page", "2"},
		{"stack", "search", "page", "2"},
		{"openaire", "search", "page", "2"},
		{"openml", "search", "", "/limit/50/offset/50"},
		{"europepmc", "search", "cursorMark", "query+next/=="},
		{"doaj", "pages", "resumptionToken", "all:page2+=/"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			tm := fixtureTemplate(t, tc.source, tc.op)
			page, e := Parse(tm, pageCase(t, tm.Query))
			if e != nil || page.Status != "ok" || page.Next == "" || len(page.Items) != pageSize(tm.Query) {
				t.Fatal("page one", e, page.Status, len(page.Items))
			}
			next, e := Follow(tm, page.Next)
			if e != nil || next.Host != tm.Host || next.Query.Terms != tm.Query.Terms || next.Query.Page != 1 || strings.Contains(next.URL(), "unexpected") || strings.Contains(string(library.JSON(page)), "redacted") {
				t.Fatal("unapproved continuation")
			}
			if tc.key != "" && next.Parameters.Get(tc.key) != tc.value || tc.key == "" && !strings.HasSuffix(next.Path, tc.value) {
				t.Fatal("offset")
			}
			if tc.source == "doaj" && (len(next.Parameters) != 2 || next.Parameters.Get("metadataPrefix") != "") {
				t.Fatal("token request")
			}
			if tc.source == "openaire" && (next.Path != "/graph/v4/research-products" || next.Parameters.Get("page_size") != "50" || page.Items[0].Type != "dataset" || page.Items[0].DOI != "10.0000/t0001") {
				t.Fatal("graph v4")
			}
			if tc.source == "trdizin" && (next.Parameters.Get("order") != "relevance-DESC" || next.Parameters.Get("limit") != "50") {
				t.Fatal("national search")
			}
			final, e := Parse(next, pageCase(t, next.Query))
			if e != nil || final.Status != "ok" || final.Next != "" || len(final.Items) != 1 || final.Items[0].ID == page.Items[0].ID {
				t.Fatal("page two", e, final.Status)
			}
			if tc.source == "stack" && final.Items[0].ID != "stackoverflow:51" || tc.source == "europepmc" && final.Items[0].ID != "MED:51" {
				t.Fatal("unscoped identifier")
			}
			if _, e := Follow(next, page.Next); e == nil {
				t.Fatal("repeated continuation")
			}
		})
	}
}

func TestPagingConflicts(t *testing.T) {
	for _, tc := range []struct{ source, op, status, raw string }{
		{"github", "repositories", "invalid", `{"items":[]}`},
		{"github", "repositories", "invalid", `{"total_count":1,"incomplete_results":false,"items":[{"id":1}]}`},
		{"github", "repositories", "invalid", `{"total_count":1,"incomplete_results":false,"items":[{"id":1,"private":true}]}`},
		{"github", "issues", "invalid", `{"total_count":1,"incomplete_results":false,"items":[{"id":1,"repository_url":"https://api.github.com/repos/other/demo"}]}`},
		{"github", "issues", "invalid", `{"total_count":1,"incomplete_results":false,"items":[{"id":1,"repository_url":"https://api.github.com/repos/example/demo","pull_request":{}}]}`},
		{"github", "releases", "invalid", `[{"id":10,"draft":true,"tag_name":"draft"}]`},
		{"github", "repositories", "partial", `{"total_count":0,"incomplete_results":true,"items":[]}`},
		{"stack", "search", "invalid", `{"items":[]}`},
		{"stack", "search", "invalid", `{"items":[],"has_more":"true"}`},
		{"stack", "search", "partial", `{"items":[],"has_more":true}`},
		{"openaire", "search", "invalid", `{"results":[]}`},
		{"openaire", "search", "invalid", `{"header":{"page":3,"pageSize":50,"numFound":0},"results":[]}`},
		{"openaire", "search", "invalid", `{"header":{"page":1,"pageSize":50,"numFound":1},"results":[{"id":"ex1","pids":[{"scheme":"doi","value":"10.0000/1"},{"scheme":"doi","value":"10.0000/2"}]}]}`},
		{"datacite", "search", "invalid", `{"data":[],"meta":{"page":2}}`},
		{"datacite", "search", "invalid", `{"data":[],"meta":{"total":-1}}`},
		{"datacite", "search", "invalid", `{"data":[],"meta":{"total":51,"totalPages":1}}`},
		{"zenodo", "search", "partial", `{"hits":{"total":{"value":100,"relation":"gte"},"hits":[]}}`},
		{"zenodo", "search", "partial", `{"hits":{"total":15,"hits":[]}}`},
		{"europepmc", "search", "partial", `{"hitCount":2,"resultList":{"result":[]}}`},
		{"europepmc", "search", "invalid", `{"nextCursorMark":"https://other.invalid/a","resultList":{"result":[]}}`},
		{"pubmed", "search", "invalid", `{"esearchresult":{"idlist":[],"retstart":5,"count":"0"}}`},
		{"trdizin", "search", "invalid", `{"items":[],"total":-12}`},
		{"arxiv", "search", "invalid", `<feed xmlns:os="http://a9.com/-/spec/opensearch/1.1/"><os:totalResults>0</os:totalResults><os:startIndex>1</os:startIndex></feed>`},
		{"doaj", "pages", "invalid", `<OAI-PMH><ListRecords><resumptionToken>//other.invalid</resumptionToken></ListRecords></OAI-PMH>`},
	} {
		tm := fixtureTemplate(t, tc.source, tc.op)
		p, e := Parse(tm, []byte(tc.raw))
		if (tc.status == "invalid") != (e != nil) || e == nil && p.Status != tc.status {
			t.Error(tc.source, tc.op, p.Status, e)
		}
	}
}
