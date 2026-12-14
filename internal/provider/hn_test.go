// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestHNBoundaryProbe(t *testing.T) {
	for i, q := range []Query{
		{Provider: "hn_official", Op: "recent", ID: "701"},
		{Provider: "hn_official", Op: "item", ID: "701", Terms: "not-used"},
		{Provider: "hn_search", Op: "search", Tag: "story", ID: "701", Terms: "shade"},
	} {
		if _, e := Translate(q); e == nil {
			t.Error("ignored selector", i)
		}
	}
	tm := mustTemplate(Query{Provider: "hn_official", Op: "item", ID: "701"})
	for i, v := range []string{
		`{"id":701,"type":"story","title":"T","time":1796893200,"kids":[701]}`,
		`{"id":701,"type":"story","title":"T","time":1796893200,"kids":["secret"]}`,
		`{"id":701,"type":"comment","time":1796894100,"parent":701}`,
		`{"id":701,"type":"comment","time":1796894100}`,
		`{"id":701,"type":"story","title":"T","time":1796893200,"deleted":"true"}`,
		`{"id":701,"type":"comment","time":1796894100,"parent":702,"dead":0}`,
	} {
		if p, e := Parse(tm, []byte(v)); e == nil && p.Status == "ok" {
			t.Error("invalid official shape", i)
		}
	}
	for i, input := range []string{
		`{"objectID":"701","created_at_i":1796893200,"story_id":700,"_tags":["comment"]}`,
		`{"objectID":"701","title":"wrong date","created_at_i":1766203200}`,
	} {
		tm := mustTemplate(Query{Provider: "hn_search", Op: "search", Terms: "shade", Tag: "story", From: "2026-12-01", To: "2026-12-10"})
		raw := `{"page":0,"nbPages":1,"hits":[` + input + "]}"
		if p, e := Parse(tm, []byte(raw)); e == nil && p.Status == "ok" {
			t.Error("unverified tag or range", i)
		}
	}
}
func TestHNSearchScopeAndOrdering(t *testing.T) {
	q := Query{Provider: "hn_search", Op: "newest", Terms: "sensor shielding", Tag: "comment", ID: "701", From: "2026-12-10", To: "2026-12-10", Clock: "creation"}
	tm := mustTemplate(q)
	if tm.Parameters.Get("tags") != "comment,story_701" || tm.Path != "/api/v1/search_by_date" || tm.Parameters.Get("numericFilters") != "created_at_i>=1796860800,created_at_i<1796947200" {
		t.Fatal("query changed", tm.URL())
	}
	hit := `{"objectID":"705","story_id":701,"parent_id":702,"_tags":["comment","story_701"],"created_at_i":1796894100,"story_url":"https://example.org/story","author":"omit-author","comment_text":"omit-body","_highlightResult":{"comment_text":{"value":"omit-highlight"}}}`
	parse := func(raw string) (Page, error) {
		return Parse(tm, []byte(`{"page":0,"nbPages":1,"hitsPerPage":25,"hits":[`+raw+"]}"))
	}
	p, e := parse(hit)
	if e != nil || p.Status != "ok" || len(p.Items) != 1 {
		t.Fatal(e, p.Status)
	}
	r := p.Items[0]
	if r.HN == nil || r.HN.Story != "701" || r.Parent != "702" || r.Title != "Comment 705" || r.External != "https://example.org/story" || r.Link != hnLink("705") || r.Status != "unconfirmed" || r.Date != "2026-12-10T09:15:00Z" || strings.Contains(string(library.JSON(r)), "omit-") {
		t.Error("wrong indexed pointer")
	}
	for i, x := range []string{
		strings.Replace(hit, `"story_id":701`, `"story_id":709`, 1),
		strings.Replace(hit, "story_701", "story_711", 1),
		strings.Replace(hit, "1796894100", `"1796894100"`, 1),
		strings.Replace(hit, "1796894100", `1796894100,"created_at":"2026-12-01T00:00:00Z"`, 1),
		strings.Replace(hit, "1796894100", "1796947200", 1),
		strings.Replace(hit, `"comment"`, `"story"`, 1),
		strings.Replace(hit, `"705"`, `"702"`, 1),
		hit + "," + strings.NewReplacer("705", "706", "1796894100", "1796894200").Replace(hit),
	} {
		if _, e := parse(x); e == nil {
			t.Error("identity, order, or time conflict", i)
		}
	}
	for i, header := range []string{`"page":"0","nbPages":1`, `"page":0,"nbPages":0`, `"page":0,"nbPages":"1"`, `"page":0,"nbPages":1,"hitsPerPage":50`, `"page":0,"nbPages":1,"nbHits":0`, `"page":0,"nbPages":1,"exhaustiveNbHits":0`} {
		raw := "{" + header + `,"hits":[` + hit + "]}"
		if _, e := Parse(tm, []byte(raw)); e == nil {
			t.Error("invalid header", i)
		}
	}
	for _, header := range []string{`"nbHits":52`, `"exhaustiveNbHits":false`} {
		raw := `{"page":0,"nbPages":1,` + header + `,"hits":[` + hit + "]}"
		if p, e := Parse(tm, []byte(raw)); e != nil || p.Status != "partial" || p.Warning == "" {
			t.Error("unreported partial", header)
		}
	}
}
func TestHNOfficialProjection(t *testing.T) {
	tm := mustTemplate(Query{Provider: "hn_official", Op: "item", ID: "701"})
	for i, extra := range []string{`"deleted":true`, `"dead":true`, `"type":"poll","time":1796893200`, `"type":"job","time":1796893200`} {
		raw := `{"id":701,"by":"omit-user","title":"omit-title","text":"omit-body","url":"https://example.org/omit-link","kids":[702],` + extra + "}"
		p, e := Parse(tm, []byte(raw))
		if e != nil || p.Status != "partial" || len(p.Items) != 1 || p.Items[0].ID != "701" || len(p.Items[0].Kids) > 0 || strings.Contains(string(library.JSON(p)), "omit-") {
			t.Error("unusable data projected", i)
		}
	}
	for _, field := range []string{`"time":1796893200,"kids":[702,702]`, `"time":1796893200,"kids":{}`, `"time":1796893200,"parent":702`, `"time":"1796893200"`, `"time":253402300800`, `"time":1.3`, `"time":0`, `"time":1796893200,"dead":null`} {
		if _, e := Parse(tm, []byte(`{"id":701,"type":"story","title":"Story",`+field+"}")); e == nil {
			t.Error("malformed item", field)
		}
	}
	raw := `{"id":701,"type":"story","title":"Shade &amp; heat","time":1796893200,"url":"https://example.org/x?q=omit","kids":[703,702],"text":"omit"}`
	p, e := Parse(tm, []byte(raw))
	if e != nil || p.Items[0].Title != "Shade & heat" || strings.Join(p.Items[0].Kids, ",") != "703,702" || strings.Contains(string(library.JSON(p)), "omit") {
		t.Error("active story", e)
	}
	tm = mustTemplate(Query{Provider: "hn_official", Op: "recent"})
	for _, raw := range []string{`[1,2,"3"]`, `[1,1]`, `[null]`, `[0]`, `[true]`, "[" + strings.Repeat("1,", 500) + "2]"} {
		if _, e := Parse(tm, []byte(raw)); e == nil {
			t.Error("malformed list")
		}
	}
}
