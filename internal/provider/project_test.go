// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestProjectScopeGuard(t *testing.T) {
	for i, q := range []Query{
		{Provider: "github", Op: "repositories", Terms: "climate is:private"},
		{Provider: "github", Op: "issues", ID: "example/demo", Terms: "x OR repo:other/demo"},
		{Provider: "github", Op: "releases", ID: "example/demo", Terms: "ignored"},
	} {
		if _, e := Translate(q); e == nil {
			t.Error("accepted additional authority", i)
		}
	}
	for i, s := range []struct{ op, raw string }{
		{"repositories", `{"total_count":1,"incomplete_results":false,"items":[{"id":42,"full_name":"example/demo","private":false,"visibility":"private","html_url":"https://github.com/example/demo"}]}`},
		{"issues", `{"total_count":1,"incomplete_results":false,"items":[{"id":51,"number":3,"repository_url":"https://api.github.com/repos/example/demo","html_url":"https://github.com/other/project/issues/3"}]}`},
		{"releases", `[{"id":12,"draft":false,"tag_name":"v1","target_commitish":"main","html_url":"https://github.com/example/demo/releases/tag/other"}]`},
	} {
		if _, e := Parse(fixtureTemplate(t, "github", s.op), []byte(s.raw)); e == nil {
			t.Error("accepted a different project or tag", i)
		}
	}
}

func TestProjectFilters(t *testing.T) {
	expected := map[string][2]string{
		"repositories": {"/search/repositories", "topic:shade is:public"},
		"issues":       {"/search/issues", "shade repo:example/demo is:issue is:public"},
		"releases":     {"/repos/example/demo/releases", ""},
		"since":        {"/repos/example/demo/issues", ""},
		"tag":          {"/repos/example/demo/git/ref/tags/" + demoTag, ""},
	}
	for name, want := range expected {
		t.Run(name, func(t *testing.T) {
			tm := fixtureTemplate(t, "github", name)
			if tm.Path != want[0] || tm.Parameters.Get("q") != want[1] || tm.Host != "api.github.com" || tm.Mapper != "github/3" || tm.Credits != 0 || tm.File {
				t.Fatal("template authority")
			}
			if name == "since" && (tm.Parameters.Get("since") != "2026-11-30T23:59:59Z" || tm.Parameters.Get("state") != "all" || tm.Parameters.Get("direction") != "asc") {
				t.Fatal("wrong activity window")
			}
			next, e := Follow(tm, "1")
			if name == "tag" {
				if e == nil || len(tm.Parameters) != 0 {
					t.Fatal("pageable ref")
				}
			} else if e != nil || next.Parameters.Get("page") != "2" || next.Parameters.Get("per_page") != "50" || next.Query.ID != tm.Query.ID || next.Query.Terms != tm.Query.Terms || next.Path != tm.Path {
				t.Fatal("changed scope")
			}
			h, c, g := harness(t)
			count := 0
			h.Transport = round(func(req *http.Request) (*http.Response, error) {
				count++
				if req.Method != "GET" || req.URL.String() != tm.URL() || len(req.Header) != 2 || req.Header.Get("X-GitHub-Api-Version") != "2026-03-10" || req.Header.Get("Accept") != "application/vnd.github+json" {
					t.Error("unauthorized dispatch")
				}
				return (Fixture{}).RoundTrip(req)
			})
			v := h.Call(t.Context(), grant(tm, g), tm)
			if len(v.Page.Items) != 1 || count != 1 || v.Coverage.Attempts != 1 || v.Coverage.Status != "ok" {
				t.Fatal("dispatch result", v.Coverage.Status)
			}
			rec := v.Page.Items[0]
			for _, secret := range []string{"Fictional project release", "Additional text", "Additional release", "Canopy sensor observations", "releases/assets", "Additional release text", "Archive DOI:"} {
				if strings.Contains(string(library.JSON(v.Page)), secret) {
					t.Error("retained content")
				}
			}
			x := rec.Project
			if x == nil || x.Project != demoProject || x.Commit != "" && name != "tag" || rec.DOI != "" {
				t.Fatal("unverified reference or project")
			}
			switch name {
			case "repositories":
				if x.License != "Apache-2.0" || x.Archived || rec.Title != demoProject {
					t.Fatal("project")
				}
			case "issues", "since":
				if x.Number != "7" || rec.ID != "issues:33" || x.State != "open" || x.Referenced != "10.0000/sensor.2" || name == "since" && (v.Coverage.Observed != 2 || v.Coverage.Skipped != 1) {
					t.Fatal("issue pointer")
				}
			case "releases":
				if rec.Date != "2026-12-05T14:10:00Z" || x.Target != "main" || x.Tag != demoTag || x.Key != "32" || x.Preview || x.Referenced != "10.0000/sensor.2" {
					t.Fatal("published release")
				}
			case "tag":
				if x.Commit != strings.Repeat("a", 40) || rec.Date != "" {
					t.Fatal("commit not pinned")
				}
			}
			c.t = c.t.Add(time.Second)
			g.Run = library.ID("check")
			g.Start, g.Expiry = c.t, c.t.Add(10*time.Second)
			if h.Call(t.Context(), grant(tm, g), tm).Coverage.Attempts != 0 || count != 1 {
				t.Error("cooldown bypass")
			}
		})
	}
	for _, op := range []string{"releases", "issues", "since", "tag"} {
		q := fixtureTemplate(t, "github", op).Query
		for _, name := range []string{"project", "a/b/c", "me/.hidden", "a/../demo", "a/b.git", "-user/project", "a/test:more", "owner /name", "org/project?x", "org/a&filter=private", "org/a%2Fb"} {
			q.ID = name
			if _, e := Translate(q); e == nil {
				t.Error("unsafe project")
			}
		}
	}
	for _, name := range []string{"", "a..b", "v1.0.lock", "v1/a", "/../ref", "v0.1.", "a%2fb", "x?foo", "v1&other"} {
		q := fixtureTemplate(t, "github", "tag").Query
		q.Tag = name
		if _, e := Translate(q); e == nil {
			t.Error("unsafe reference")
		}
	}
}

func projectBody(t *testing.T, op string) (Template, string) {
	t.Helper()
	tm := fixtureTemplate(t, "github", op)
	req, e := http.NewRequest(http.MethodGet, tm.URL(), nil)
	if e != nil {
		t.Fatal(e)
	}
	body, code := projectFixture(req, false)
	if code != 200 {
		t.Fatal("fixture route")
	}
	return tm, body
}

func TestProjectResponses(t *testing.T) {
	cases := map[string][][2]string{
		"repositories": {
			{`"visibility":"public"`, `"visibility":"internal"`}, {`"private":false`, `"private":true`}, {`"private":false,`, ""},
			{`"full_name":"example/demo"`, `"full_name":"other/demo"`}, {`"login":"example"`, `"login":"other"`},
			{`"disabled":false`, `"disabled":true`}, {`"shade"`, `"different"`}, {`"spdx_id":"Apache-2.0"`, `"spdx_id":"https://example.org"`},
			{`"html_url":"https://github.com/example/demo"`, `"html_url":"https://example.org"`},
		},
		"issues": {
			{`"number":7`, `"number":7000`}, {`"id":33`, `"id":33,"pull_request":null`},
			{"issues/7", "pull/7"}, {"issues/7", "issues/7?extra=1"}, {`"state":"open"`, `"state":"draft"`},
			{"repos/example/demo", "repos/other/demo"}, {`"updated_at":"2026`, `"updated_at":"2022`},
		},
		"releases": {
			{`"draft":false`, `"draft":true`}, {`"prerelease":false`, `"prerelease":"false"`},
			{`"target_commitish":"main"`, `"target_commitish":"../main"`},
			{"releases/32", "releases/42"}, {"releases/tag/", "releases/download/"},
			{`"published_at":"2026`, `"published_at":"2028`},
			{`"published_at":"2026-12-05T14:10:00Z"`, `"published_at":null`},
		},
		"tag": {
			{`"type":"commit"`, `"type":"tree"`}, {"commits/", "blobs/"}, {"refs/tags/", "refs/heads/"},
			{strings.Repeat("a", 40), "abcde"}, {"api.github.com", "example.org"},
		},
	}
	count := 0
	for op, rows := range cases {
		tm, body := projectBody(t, op)
		for i, row := range rows {
			raw := strings.Replace(body, row[0], row[1], 1)
			if raw == body {
				t.Fatal("stale replacement", op, i)
			}
			if _, e := Parse(tm, []byte(raw)); e == nil {
				t.Error("accepted inconsistent response", op, i)
			}
			count++
		}
	}
	tm, body := projectBody(t, "tag")
	raw := strings.NewReplacer(`"type":"commit"`, `"type":"tag"`, "/commits/", "/tags/").Replace(body)
	page, e := Parse(tm, []byte(raw))
	if e != nil || page.Items[0].Project.Commit != "" || page.Items[0].Project.Object != strings.Repeat("a", 40) {
		t.Fatal("annotated object mistaken for commit")
	}
	q, body := projectBody(t, "since")
	for _, edit := range [][2]string{{"Canopy sensor observations", "Canopy paint"}, {`"updated_at":"2026-12-05`, `"updated_at":"2026-12-12`}} {
		p, e := Parse(q, []byte(strings.Replace(body, edit[0], edit[1], 1)))
		if e != nil || p.Status != "empty" || p.Omitted != 2 || len(p.Items) != 0 {
			t.Fatal("repository update filtering")
		}
	}
	for _, s := range []string{"Archive DOI: 10.0000/bad?secret", "https://doi.org/10.0000/unverified", "Archive DOI: 10.0000/a\nArchive DOI: 10.0000/b", "Archive DOI: 10.0000/bad trailing"} {
		if archiveReference(s) != "" {
			t.Error("inferred archive")
		}
	}
	t.Logf("%d conflicting project facts rejected", count)
}
