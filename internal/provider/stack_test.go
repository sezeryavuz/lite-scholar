// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStackScopeGuard(t *testing.T) {
	q := Query{Provider: "stack", Op: "search", Terms: "shade", Tag: "python", From: "2026-12-01", To: "2026-12-09", Clock: "updated"}
	if tm, err := Translate(q); err != nil || tm.Parameters.Get("tagged") != "python" || tm.Parameters.Get("min") == "" || tm.Parameters.Get("max") == "" || tm.Parameters.Get("sort") != "activity" {
		t.Error("activity and tag filters missing")
	}
	for i, bad := range []Query{
		{Provider: "stack", Op: "search", Terms: "shade", ID: "104"},
		{Provider: "stack", Op: "search", Terms: "shade", Tag: "python;go"},
		{Provider: "stack", Op: "search", Terms: "shade", From: "2026-11-20", To: "2026-12-01"},
	} {
		if _, e := Translate(bad); e == nil {
			t.Error("unreviewed selector", i)
		}
	}
	for i, row := range []string{
		`{"question_id":103,"link":"https://example.org/q/103"}`,
		`{"question_id":103,"link":"https://stackoverflow.com/questions/104/other"}`,
		`{"question_id":103,"link":"https://stackoverflow.com/q/103","answer_count":0,"accepted_answer_id":512}`,
		`{"question_id":103,"link":"https://stackoverflow.com/q/103","creation_date":1796893200,"last_activity_date":1796893199}`,
	} {
		if _, e := Parse(fixtureTemplate(t, "stack", "search"), []byte(`{"items":[`+row+`],"has_more":false,"quota_remaining":9}`)); e == nil {
			t.Error("inconsistent question", i)
		}
	}
}

func TestStackRoutes(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, spec := range []struct{ op, clock, key, sort, lo, hi string }{
		{"search", "updated", "q", "activity", "min", "max"},
		{"title", "creation", "title", "creation", "fromdate", "todate"},
	} {
		q := Query{Provider: "stack", Op: spec.op, Terms: "shade", Tag: "python", From: "2026-12-01", To: "2026-12-09", Clock: spec.clock, Language: "en"}
		tm, e := Translate(q)
		if e != nil || tm.Query != q || tm.Mapper != "stack/3" || tm.Cadence != time.Minute || tm.Credits != 0 || tm.File || tm.Loss == "" {
			t.Fatal("terms", e)
		}
		v := tm.Parameters
		if len(v) != 9 || v.Get("site") != "stackoverflow" || v.Get("order") != "desc" || v.Get(spec.key) != "shade" || v.Get("sort") != spec.sort || v.Get("tagged") != "python" || v.Get(spec.lo) != strconv.FormatInt(start.Unix(), 10) || v.Get(spec.hi) != strconv.FormatInt(start.AddDate(0, 0, 9).Unix()-1, 10) || v.Get("page") != "1" || v.Get("pagesize") != "50" {
			t.Error("different selection", v)
		}
		for n := 2; n <= 4; n++ {
			tm, e = Follow(tm, strconv.Itoa(n-1))
			if e != nil || tm.Parameters.Get("page") != strconv.Itoa(n) || tm.Parameters.Get("site") != "stackoverflow" || tm.Parameters.Get("tagged") != "python" {
				t.Fatal("changed scope")
			}
		}
		if _, e = Follow(tm, "4"); e == nil {
			t.Error("local cap")
		}
		for i, edit := range []func(*Query){
			func(v *Query) { v.ID = "3" }, func(v *Query) { v.Tag = "python;go" }, func(v *Query) { v.Tag = "py thon" },
			func(v *Query) { v.Terms = "" }, func(v *Query) { v.Terms = "abc [tag]" }, func(v *Query) { v.Terms = "site:other" },
			func(v *Query) { v.Terms = "https://example.org" }, func(v *Query) { v.Tag = "a/b" }, func(v *Query) { v.Clock = "entry" },
			func(v *Query) { v.Clock = "" }, func(v *Query) { v.Language = "xx" }, func(v *Query) { v.From = "1969-12-31" },
			func(v *Query) { v.Page = 12 }, func(v *Query) { v.Cursor = "other" }, func(v *Query) { v.RecordLanguage = "en" },
		} {
			bad := q
			edit(&bad)
			if _, e := Translate(bad); e == nil {
				t.Error("unreviewed search selector", spec.op, i)
			}
		}
	}
	tm := fixtureTemplate(t, "stack", "answers")
	if tm.Path != "/2.3/questions/103/answers" || tm.Parameters.Get("site") != stackSite || len(tm.Parameters) != 5 {
		t.Error("answer query")
	}
	for i, edit := range []func(*Query){
		func(v *Query) { v.ID = "103;104" }, func(v *Query) { v.ID = "0103" }, func(v *Query) { v.ID = "2147483648" },
		func(v *Query) { v.ID = "103/answers" }, func(v *Query) { v.ID = "0" }, func(v *Query) { v.Terms = "shade" },
		func(v *Query) { v.Tag = "python" }, func(v *Query) { v.Language = "en" }, func(v *Query) { v.From = "2025-01-01"; v.To = v.From },
	} {
		bad := tm.Query
		edit(&bad)
		if _, e := Translate(bad); e == nil {
			t.Error("unreviewed answer selector", i)
		}
	}
}

func TestStackPostBoundaries(t *testing.T) {
	tm := mustTemplate(Query{Provider: "stack", Op: "title", Terms: "Shade & canopy", Tag: "python", From: "2026-12-01", To: "2026-12-10", Clock: "updated"})
	question := obj{"question_id": 103, "tags": []string{"python"}, "title": "Shade &amp; canopy CANARY-TITLE", "link": "https://stackoverflow.com/questions/103/canary-slug", "creation_date": 1796893200, "last_activity_date": 1796894100, "last_edit_date": 1796894000, "answer_count": 3, "is_answered": true, "accepted_answer_id": 512, "content_license": "CC BY-SA 4.0", "owner": obj{"display_name": "CANARY-NAME"}, "body": "CANARY-BODY", "answers": []any{obj{"body": "CANARY-TEXT"}}, "url": "https://example.org/canary", "doi": "10.0000/canary", "language": "CANARY"}
	envelope := func(rows ...obj) []byte {
		return library.JSON(obj{"items": rows, "has_more": false, "quota_remaining": 9})
	}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 10).Unix() - 1
	for _, test := range []struct {
		stamp  int64
		inside bool
	}{{start.Unix() - 1, false}, {start.Unix(), true}, {end, true}, {end + 1, false}} {
		sample := changedStackPost(question, obj{"creation_date": start.Unix() - 60, "last_edit_date": test.stamp, "last_activity_date": test.stamp})
		if _, e := Parse(tm, envelope(sample)); (e == nil) != test.inside {
			t.Error("activity boundary", test.stamp, e)
		}
	}
	p, e := Parse(tm, envelope(question))
	if e != nil || len(p.Items) != 1 || strings.Contains(strings.ToLower(string(library.JSON(p))), "canary") {
		t.Fatal("bounded facts", e)
	}
	r := p.Items[0]
	if r.Post.Accepted != "512" || r.Post.Answers != 3 || !r.Post.Answered || r.Post.Edited == "" || r.ID != "stackoverflow:103" || r.Link != "https://stackoverflow.com/q/103" || r.Date >= r.Updated || r.License != "CC BY-SA 4.0" {
		t.Fatal("question state")
	}
	for i, changes := range []obj{
		{"question_id": 0}, {"question_id": "103"}, {"question_id": 4.1}, {"question_id": 1 << 31}, {"site": "superuser"},
		{"deleted_date": 1796894100}, {"is_deleted": true}, {"title": "different"}, {"tags": []string{"go"}}, {"tags": "python"},
		{"answer_count": "3"}, {"answer_count": -1}, {"answer_count": 0}, {"is_answered": false}, {"is_answered": "true"},
		{"accepted_answer_id": 103}, {"accepted_answer_id": "512"}, {"accepted_answer_id": nil}, {"answer_id": 512},
		{"content_license": "free"}, {"link": "https://example.org/q/103"}, {"link": "https://stackoverflow.com:443/q/103"},
		{"link": "https://stackoverflow.com/q/103?key=canary"}, {"link": "https://stackoverflow.com/questions/103/x#32"},
		{"link": "https://stackoverflow.com/questions/103/../q"}, {"link": "https://stackoverflow.com/questions/104/x"},
		{"creation_date": 0}, {"creation_date": 1796894500}, {"last_edit_date": 1796893100}, {"last_edit_date": 1796895100},
		{"last_activity_date": "1796894100"}, {"last_activity_date": 1797894100}, {"last_activity_date": 253402300800},
	} {
		row := changedStackPost(question, changes)
		if _, e := Parse(tm, envelope(row)); e == nil {
			t.Error("accepted question", i)
		}
	}
	ans := fixtureTemplate(t, "stack", "answers")
	first := obj{"question_id": 103, "answer_id": 512, "is_accepted": true, "creation_date": 1796893500, "last_activity_date": 1796893600, "body": "CANARY-BODY", "link": "https://stackoverflow.com/questions/103/test/512#512"}
	second := obj{"question_id": 103, "answer_id": 511, "is_accepted": false, "creation_date": 1796893350, "last_activity_date": 1796893400}
	p, e = Parse(ans, envelope(first, second))
	if e != nil || len(p.Items) != 2 || strings.Contains(string(library.JSON(p)), "CANARY") || p.Items[0].Parent != r.ID || p.Items[0].ID != "stackoverflow:answer:512" || !p.Items[0].Post.IsAccepted || p.Items[1].Post.IsAccepted || p.Items[1].Link != "https://stackoverflow.com/a/511" {
		t.Fatal("answer states", e)
	}
	for i, changes := range []obj{
		{"question_id": 104}, {"question_id": "103"}, {"answer_id": 103}, {"answer_id": -1}, {"is_accepted": 1}, {"is_accepted": nil},
		{"accepted_answer_id": 511}, {"link": "https://stackoverflow.com/a/511"}, {"link": "https://stackoverflow.com/questions/103/test/512#511"},
	} {
		if _, e = Parse(ans, envelope(changedStackPost(first, changes))); e == nil {
			t.Error("accepted answer", i)
		}
	}
	if _, e = Parse(ans, envelope(first, changedStackPost(second, obj{"is_accepted": true}))); e == nil {
		t.Error("two accepted answers")
	}
	if _, e = Parse(ans, envelope(second, first)); e == nil {
		t.Error("activity out of order")
	}
}

func changedStackPost(a, b obj) obj {
	row := obj{}
	for _, m := range []obj{a, b} {
		for k, v := range m {
			row[k] = v
		}
	}
	return row
}

func TestStackCounters(t *testing.T) {
	for _, test := range []struct {
		status     int
		body, want string
	}{
		{200, `{"items":[],"has_more":false}`, "invalid"},
		{200, `{"items":[],"has_more":false,"quota_remaining":8,"quota_max":7}`, "invalid"},
		{200, `{"items":[],"has_more":false,"quota_remaining":"8"}`, "invalid"},
		{200, `{"items":[],"has_more":false,"quota_remaining":8,"backoff":"30"}`, "invalid"},
		{200, `{"items":[],"has_more":false,"quota_remaining":8,"error_name":"throttle_violation"}`, "invalid"},
		{429, " \n" + `{"error_id":502,"backoff":620,"quota_remaining":2}`, "throttled"},
		{200, `{"items":[],"has_more":false,"quota_remaining":9998,"quota_max":10000}`, "empty"},
	} {
		b, c, g := harness(t)
		tm := fixtureTemplate(t, "stack", "search")
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			res, e := (Fixture{}).RoundTrip(r)
			res.Body.Close()
			res.Body = io.NopCloser(strings.NewReader(test.body))
			res.StatusCode = test.status
			res.ContentLength = int64(len(test.body))
			return res, e
		})
		result := b.Call(t.Context(), grant(tm, g), tm)
		if result.Coverage.Status != test.want || result.Coverage.Attempts != 1 {
			t.Fatal("wrong accounting", test.want, result.Coverage)
		}
		state, e := b.Ledger.Status()
		if e != nil {
			t.Fatal(e)
		}
		h := state.Hosts[tm.Host]
		if test.want == "empty" && (h.RequestsLeft == nil || *h.RequestsLeft > 300) {
			t.Error("anonymous cap")
		}
		if test.status == 429 {
			if h.Pause < c.now().Add(620*time.Second).UnixMilli() || h.RequestsLeft == nil || *h.RequestsLeft != 2 {
				t.Error("backoff discarded")
			}
			c.t = c.t.Add(618 * time.Second)
			g.Run = library.ID("new")
			g.Start, g.Expiry = c.t, c.t.Add(time.Minute)
			b.Transport = Fixture{}
			other := fixtureTemplate(t, "stack", "answers")
			if b.Call(t.Context(), grant(other, g), other).Coverage.Attempts != 0 {
				t.Error("host backoff bypass")
			}
		}
	}
}
