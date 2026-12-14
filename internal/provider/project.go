// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const (
	gitAPI      = "2026-03-10"
	demoProject = "example/demo"
	demoTag     = "v1.2.0"
)

var (
	publicProject = regexp.MustCompile("^[a-zA-Z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?/[a-zA-Z0-9_][A-Za-z0-9._-]{0,99}$")
	publicTopic   = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,49}$")
	projectWords  = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} -]{0,159}$`)
	projectTag    = regexp.MustCompile("^[A-Za-z0-9_][a-zA-Z0-9._+-]{0,95}$")
	gitID         = regexp.MustCompile("^[a-f0-9]{40}$")
)

func projectName(s string) bool {
	return publicProject.MatchString(s) && !strings.Contains(s, "..") && !strings.HasSuffix(s, ".") && !strings.HasSuffix(strings.ToLower(s), ".git")
}

func safeTag(s string) bool {
	return projectTag.MatchString(s) && !strings.Contains(s, "..") && !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ".lock")
}

// Keep repository choice, issue search words and reference names in
// separate fields. User text cannot introduce a second search qualifier.
func projectRequest(t *Template) error {
	q := t.Query
	v := t.Parameters
	if q.Op != "repositories" && !projectName(q.ID) || q.Op != "tag" && q.Tag != "" || q.Op != "since" && q.From != "" || q.Cursor != "" || q.Language != "" {
		return library.Invalid
	}
	base := "/repos/" + q.ID
	t.Loss = "public changes and pointers only · no source code, issue body, release notes or downloads"
	switch q.Op {
	case "repositories":
		if !publicTopic.MatchString(q.Terms) || q.ID != "" {
			return library.Invalid
		}
		t.Path = "/search/repositories"
		v.Set("q", "topic:"+q.Terms+" is:public")
	case "issues":
		if !projectWords.MatchString(q.Terms) || strings.TrimSpace(q.Terms) != q.Terms {
			return library.Invalid
		}
		for _, token := range strings.Fields(q.Terms) {
			if slices.Contains([]string{"AND", "OR", "NOT"}, strings.ToUpper(token)) || strings.HasPrefix(token, "-") {
				return library.Invalid
			}
		}
		t.Path = "/search/issues"
		v.Set("q", q.Terms+" repo:"+q.ID+" is:issue is:public")
	case "since":
		if q.Terms != "" || q.From == "" {
			return library.Invalid
		}
		start, _ := time.Parse(time.DateOnly, q.From)
		end, _ := time.Parse(time.DateOnly, q.To)
		if start.Year() < 1971 || end.Sub(start) > 30*24*time.Hour {
			return library.Invalid
		}
		t.Path = base + "/issues"
		v.Set("sort", "updated")
		v.Set("direction", "asc")
		v.Set("state", "all")
		v.Set("since", start.Add(-time.Second).Format(time.RFC3339))
		t.Loss = "public repository activity by update time · skip pull requests, nonmatching topics and later days locally"
	case "releases":
		if q.Terms != "" {
			return library.Invalid
		}
		t.Path = base + "/releases"
		t.Loss = "published releases only · a target branch does not verify a commit · absence alone cannot establish withdrawal"
	case "tag":
		if q.Terms != "" || q.Page != 0 || !safeTag(q.Tag) {
			return library.Invalid
		}
		t.Path = base + "/git/ref/tags/" + q.Tag
		t.Loss = "one selected tag · an annotated reference needs separate review · no downstream request"
		return nil
	default:
		return library.Denied
	}
	v.Set("page", strconv.Itoa(q.Page+1))
	v.Set("per_page", "50")
	return nil
}

// A project change is a lead, never evidence of a paper's conclusions.
// Preserve a stated archive separately from the identity of this record.
type ProjectChange struct {
	Project, Key, Number, State, Target, Tag, Commit, Object, Referenced, License string
	Preview, Archived                                                             bool
}

func projectTime(value any) (string, error) {
	if value == nil {
		return "", library.Invalid
	}
	return depositTime(value, false)
}

func archiveReference(body any) string {
	raw, ok := body.(string)
	if !ok || len(raw) > 65536 {
		return ""
	}
	// A narrow, explicit declaration only. Ignore surrounding prose and links.
	ref := ""
	for _, line := range strings.Split(raw, "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "Archive DOI: ")
		if !ok {
			continue
		}
		doi := library.DOI(value)
		if !productDOI.MatchString(doi) || ref != "" && ref != doi {
			return ""
		}
		ref = doi
	}
	return ref
}

func projectReference(q Query, a obj) (Record, error) {
	ref := "refs/tags/" + q.Tag
	target := dict(a["object"])
	hash := str(target["sha"])
	if str(a["ref"]) != ref || str(a["url"]) != "https://api.github.com/repos/"+q.ID+"/git/"+ref || !gitID.MatchString(hash) || hash == strings.Repeat("0", 40) {
		return Record{}, library.Conflict
	}
	change := &ProjectChange{Project: q.ID, Tag: q.Tag, State: "annotated tag · commit unresolved"}
	kind := str(target["type"])
	switch kind {
	case "commit":
		change.Commit = hash
		change.State = "direct commit at observation"
	case "tag":
		change.Object = hash
	default:
		return Record{}, library.Conflict
	}
	if target["url"] != "https://api.github.com/repos/"+q.ID+"/git/"+kind+"s/"+hash {
		return Record{}, library.Conflict
	}
	return Record{ID: q.ID + ":tag:" + q.Tag, Type: "software", Title: q.ID + " · " + q.Tag, Version: q.Tag, Project: change, Link: "https://github.com/" + q.ID + "/releases/tag/" + q.Tag}, nil
}

func projectRecord(q Query, a obj) (Record, error) {
	if a == nil || a["private"] != nil && a["private"] != false || a["visibility"] != nil && a["visibility"] != "public" || a["draft"] != nil && a["draft"] != false {
		return Record{}, library.Denied
	}
	if _, pull := a["pull_request"]; pull {
		return Record{}, library.Denied
	}
	if q.Op == "tag" {
		return projectReference(q, a)
	}
	c := &ProjectChange{Project: q.ID, Key: str(a["id"])}
	if !number.MatchString(c.Key) {
		return Record{}, library.Invalid
	}
	r := Record{Type: q.Op, Project: c, Link: str(a["html_url"])}
	html := "https://github.com/"
	var err error
	switch q.Op {
	case "repositories":
		c.Project = str(a["full_name"])
		if !projectName(c.Project) || a["private"] != false || a["visibility"] != "public" || r.Link != html+c.Project || str(dict(a["owner"])["login"])+"/"+str(a["name"]) != c.Project {
			return Record{}, library.Denied
		}
		topics, archived := false, false
		if len(arr(a["topics"])) > 50 {
			return Record{}, library.Invalid
		}
		for _, entry := range arr(a["topics"]) {
			topic, ok := entry.(string)
			if !ok || !publicTopic.MatchString(topic) {
				return Record{}, library.Invalid
			}
			topics = topics || topic == q.Terms
		}
		c.Archived, archived = a["archived"].(bool)
		if !topics || !archived || a["disabled"] != false {
			return Record{}, library.Conflict
		}
		c.State = "public"
		if c.Archived {
			c.State = "archived"
		}
		if license := dict(a["license"]); license != nil {
			c.License = str(license["spdx_id"])
			if !safeTag(c.License) {
				return Record{}, library.Invalid
			}
		}
		r.Title = c.Project
	case "issues", "since":
		r.Type = "issues"
		c.Number = str(a["number"])
		c.State = str(a["state"])
		if !number.MatchString(c.Number) || a["repository_url"] != "https://api.github.com/repos/"+q.ID || r.Link != html+q.ID+"/issues/"+c.Number || c.State != "open" && c.State != "closed" {
			return Record{}, library.Conflict
		}
		r.Title = c.Project + " · issue #" + c.Number
		c.Referenced = archiveReference(a["body"])
	case "releases":
		c.Tag = str(a["tag_name"])
		c.Target = str(a["target_commitish"])
		var valid bool
		c.Preview, valid = a["prerelease"].(bool)
		if !valid || a["draft"] != false || !safeTag(c.Tag) || !safeTag(c.Target) || r.Link != html+q.ID+"/releases/tag/"+c.Tag || a["url"] != "https://api.github.com/repos/"+q.ID+"/releases/"+c.Key {
			return Record{}, library.Conflict
		}
		r.Title = c.Project + " · release " + c.Tag
		r.Version = c.Tag
		c.State = "published"
		if c.Preview {
			c.State = "prerelease"
		}
		c.Referenced = archiveReference(a["body"])
	default:
		return Record{}, library.Denied
	}
	// Publication, release object creation and commit creation are different
	// events. Only the published timestamp dates an announcement.
	date := a["created_at"]
	if q.Op == "releases" {
		date = a["published_at"]
	}
	if r.Date, err = projectTime(date); err != nil {
		return Record{}, err
	}
	if q.Op != "releases" || a["updated_at"] != nil {
		if r.Updated, err = projectTime(a["updated_at"]); err != nil {
			return Record{}, err
		}
		start, _ := time.Parse(time.RFC3339Nano, r.Date)
		end, _ := time.Parse(time.RFC3339Nano, r.Updated)
		if end.Before(start) {
			return Record{}, library.Conflict
		}
	}
	r.ID = r.Type + ":" + c.Key
	return r, nil
}

func projectDateFilter(q Query, row obj, connected bool) (bool, error) {
	if row == nil || row["repository_url"] != "https://api.github.com/repos/"+q.ID || row["private"] != nil && row["private"] != false || row["visibility"] != nil && row["visibility"] != "public" {
		return false, library.Denied
	}
	if v, pr := row["pull_request"]; pr {
		if dict(v) == nil {
			return false, library.Invalid
		}
		return false, nil
	}
	changed, e := projectTime(row["updated_at"])
	if e != nil || changed[:10] < q.From {
		return false, library.Conflict
	}
	title, ok := row["title"].(string)
	if !ok || !factText(title, 512) {
		return false, library.Invalid
	}
	return changed[:10] <= q.To && (connected || strings.Contains(strings.ToLower(title), "sensor")), nil
}

func keepProject(m *library.Edition, r Record) {
	c := r.Project
	m.Work = "github:" + r.ID
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = c.Project + " · GitHub"
	m.Rights.Limits = "Authored pointer and change facts only · no permission for repository files or user content"
	m.Basis = "creation"
	if r.Type == "releases" {
		m.Basis = "publication"
	}
	m.Note = "Public project pointer · access and reuse require separate checks"
}

func projectFields(o *library.Observation, q Query, r Record, i int) {
	c := r.Project
	o.Basis = "creation"
	if q.Op == "releases" {
		o.Basis = "publication"
	}
	if q.Op == "tag" {
		o.Basis = "observation"
	}
	o.Fields["project"] = c.Project
	o.Fields["updated"] = r.Updated
	o.Fields["project_state"] = c.State
	o.Fields["project_id"] = c.Key
	o.Fields["issue_number"] = c.Number
	o.Fields["reported_license"] = c.License
	o.Fields["target"] = c.Target
	o.Fields["tag"] = c.Tag
	o.Fields["commit"] = c.Commit
	o.Fields["tag_object"] = c.Object
	o.Fields["archive_reference"] = c.Referenced
	if q.Op != "tag" {
		o.Rank = q.Page*pageSize(q) + i + 1
		o.Reason = "public project lead"
	}
}

func projectAssertion(a *library.Assertion, k string, q Query, r Record) {
	prefix := "/items/"
	if q.Op == "releases" || q.Op == "since" || q.Op == "tag" {
		prefix = "/"
	}
	key := map[string]string{"title": "id", "project": "full_name", "project_id": "id", "date": "created_at", "project_state": "state", "issue_number": "number", "reported_license": "license/spdx_id", "target": "target_commitish", "tag": "tag_name", "archive_reference": "body", "commit": "object/sha", "tag_object": "object/sha", "link": "html_url", "version": "tag_name", "updated": "updated_at"}[k]
	if key == "" {
		return
	}
	if q.Op == "releases" {
		if k == "date" {
			key = "published_at"
		}
		if k == "project_state" {
			key = "prerelease"
			a.Raw = strconv.FormatBool(r.Project.Preview)
		}
	}
	if k == "project_state" && q.Op == "repositories" {
		key = "archived"
		a.Raw = strconv.FormatBool(r.Project.Archived)
	}
	if k == "project" && q.Op != "repositories" {
		key = "url"
	}
	if q.Op == "tag" && k == "project_state" {
		key = "object/type"
	}
	if q.Op == "tag" && (k == "tag" || k == "link" || k == "version") {
		key = "ref"
	}
	if k == "title" || k == "archive_reference" || k == "project" && q.Op != "repositories" {
		a.Confidence = "derived identifier only · source text omitted"
	}
	a.Path = prefix + key
}

func publicProjectHeaders(req *http.Request) {
	req.Header.Set("X-GitHub-Api-Version", gitAPI)
	req.Header.Set("Accept", "application/vnd.github+json")
}

// Only locally authored fixtures ever reach the installation.
func projectFixture(req *http.Request, refresh bool) (string, int) {
	const (
		base = "https://github.com/" + demoProject
		api  = "https://api.github.com/repos/" + demoProject
		path = "/repos/" + demoProject
	)
	when := "2026-12-05T14:10:00Z"
	state := "open"
	if refresh {
		when = "2026-12-08T13:00:00Z"
		state = "closed"
	}
	issue := obj{
		"id": 33, "number": 7, "state": state, "repository_url": api,
		"title": "Canopy sensor observations", "created_at": "2026-12-05T14:10:00Z",
		"updated_at": when, "html_url": base + "/issues/7",
		"body": "Archive DOI: 10.0000/sensor.2\nAdditional text stays outside the library.",
	}
	search := func(row obj) string {
		return string(library.JSON(obj{"incomplete_results": false, "total_count": 1, "items": []obj{row}}))
	}
	switch req.URL.Path {
	case "/search/repositories":
		return search(obj{
			"id": 31, "name": "demo", "full_name": demoProject, "owner": obj{"login": "example"},
			"private": false, "visibility": "public", "archived": refresh, "disabled": false,
			"topics": []string{"environmental-sensors", "shade"}, "license": obj{"spdx_id": "Apache-2.0"},
			"created_at": "2026-12-05T14:10:00Z", "updated_at": when, "html_url": base,
		}), 200
	case "/search/issues":
		return search(issue), 200
	case path + "/issues":
		if since := req.URL.Query().Get("since"); since != "" && when <= since {
			return "[]", 200
		}
		return string(library.JSON([]obj{issue, {"id": 34, "number": 8, "repository_url": api, "pull_request": obj{"url": api + "/pulls/8"}}})), 200
	case path + "/releases":
		release := obj{
			"id": 32, "name": "Fictional project release", "tag_name": demoTag, "draft": false, "prerelease": false,
			"target_commitish": "main", "created_at": "2026-11-04T09:00:00Z",
			"published_at": "2026-12-05T14:10:00Z", "updated_at": when,
			"html_url": base + "/releases/tag/" + demoTag, "url": api + "/releases/32",
			"body":   "Archive DOI: 10.0000/sensor.2\nAdditional release text is not retained.",
			"assets": []obj{{"url": api + "/releases/assets/1"}},
		}
		if refresh {
			release["target_commitish"] = "stable"
		}
		return string(library.JSON([]obj{release})), 200
	case path + "/git/ref/tags/" + demoTag:
		hash := strings.Repeat("a", 40)
		if refresh {
			hash = strings.Repeat("b", 40)
		}
		return string(library.JSON(obj{
			"ref": "refs/tags/" + demoTag, "url": api + "/git/refs/tags/" + demoTag,
			"object": obj{"type": "commit", "sha": hash, "url": api + "/git/commits/" + hash},
		})), 200
	}
	return "", 404
}
