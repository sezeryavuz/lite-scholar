// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// The approved site is part of every identity. Do not accept an instance,
// filter token, credentials or a second request through the question text.
const stackSite = "stackoverflow"

var stackTag = regexp.MustCompile(`^[a-z0-9.][a-z0-9.#+-]{0,34}$`)
var stackSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,239}$`)

func stackID(raw string) bool {
	id, err := strconv.ParseUint(raw, 10, 31)
	return err == nil && id > 0 && strconv.FormatUint(id, 10) == raw
}

func stackRequest(t *Template) error {
	q := t.Query
	if q.Language != "" && q.Language != "en" && q.Language != "tr" || q.From != "" && q.Clock == "" {
		return library.Invalid
	}
	put := t.Parameters.Set
	put("site", stackSite)
	put("page", strconv.Itoa(q.Page+1))
	put("pagesize", "50")
	put("order", "desc")
	put("sort", "activity")
	switch q.Op {
	case "search", "title":
		if q.ID != "" || !factText(q.Terms, 192) || strings.TrimSpace(q.Terms) != q.Terms || strings.ContainsAny(q.Terms, "[];<>:/\\") {
			return library.Invalid
		}
		if q.Tag != "" {
			if !stackTag.MatchString(q.Tag) {
				return library.Invalid
			}
			put("tagged", q.Tag)
		}
		if q.Op == "title" {
			put("title", q.Terms)
			t.Loss = "Title contains the approved phrase. Body, answers and other sites excluded."
		} else {
			put("q", q.Terms)
			t.Loss = "Provider matching is opaque. Site and optional tag only. No language filter."
		}
	case "answers":
		if !stackID(q.ID) || q.Terms != "" || q.Tag != "" || q.Language != "" || q.Clock != "" {
			return library.Invalid
		}
		t.Path = "/2.3/questions/" + q.ID + "/answers"
		t.Loss = "One public question. Answer identifiers and reported states only."
	default:
		return library.Denied
	}
	if q.From != "" {
		start, e := time.Parse(time.DateOnly, q.From)
		end, err := time.Parse(time.DateOnly, q.To)
		if e != nil || err != nil || start.Unix() < 0 || end.Before(start) {
			return library.Invalid
		}
		lower, upper := "min", "max"
		if q.Clock == "creation" {
			put("sort", "creation")
			lower, upper = "fromdate", "todate"
		} else if q.Clock != "updated" {
			return library.Invalid
		}
		put(lower, strconv.FormatInt(start.Unix(), 10))
		put(upper, strconv.FormatInt(end.AddDate(0, 0, 1).Unix()-1, 10))
	}
	return nil
}

// Keep public routing and chronology facts only. Titles, names, profile and
// avatar links, post bodies, comments, votes and link slugs are transient.
type StackPost struct {
	Question, Answer, Accepted, Edited, CreatedSeconds, ActivitySeconds, EditSeconds string
	Answers                                                                          int
	Answered, IsAccepted                                                             bool
}

func stackNumber(v any) (int, bool) {
	if _, ok := v.(json.Number); !ok {
		return 0, false
	}
	return countValue(v)
}
func postID(v any) string {
	if _, ok := v.(json.Number); ok && stackID(str(v)) {
		return str(v)
	}
	return ""
}
func postTime(v any) (string, error) {
	n, ok := stackNumber(v)
	if !ok || n == 0 || n > 253402300799 {
		return "", library.Invalid
	}
	return time.Unix(int64(n), 0).UTC().Format(time.RFC3339), nil
}

func postLink(link string, p *StackPost) bool {
	if len(link) > 400 || !strings.HasPrefix(link, "https://stackoverflow.com/") || strings.ContainsAny(link, "?%\\@") {
		return false
	}
	u, e := url.Parse(link)
	if e != nil || u.Host != "stackoverflow.com" || u.User != nil || u.String() != link {
		return false
	}
	if p.Answer == "" {
		if u.Fragment != "" {
			return false
		}
		if u.Path == "/q/"+p.Question || u.Path == "/questions/"+p.Question {
			return true
		}
		prefix := "/questions/" + p.Question + "/"
		return strings.HasPrefix(u.Path, prefix) && stackSlug.MatchString(strings.TrimPrefix(u.Path, prefix))
	}
	if u.Path == "/a/"+p.Answer {
		return u.Fragment == ""
	}
	parts := strings.Split(u.Path, "/")
	return len(parts) == 5 && parts[1] == "questions" && parts[2] == p.Question && stackSlug.MatchString(parts[3]) && parts[4] == p.Answer && u.Fragment == p.Answer
}

func stackRecord(q Query, a obj) (Record, error) {
	p := &StackPost{Question: postID(a["question_id"])}
	var r Record
	if p.Question == "" || a["deleted_date"] != nil || a["is_deleted"] != nil && a["is_deleted"] != false || a["site"] != nil && a["site"] != stackSite {
		return r, library.Invalid
	}
	var e error
	if r.Date, e = postTime(a["creation_date"]); e != nil {
		return Record{}, e
	}
	if r.Updated, e = postTime(a["last_activity_date"]); e != nil || r.Updated < r.Date {
		return Record{}, library.Conflict
	}
	p.CreatedSeconds, p.ActivitySeconds = str(a["creation_date"]), str(a["last_activity_date"])
	if v, exists := a["last_edit_date"]; exists {
		if p.Edited, e = postTime(v); e != nil || p.Edited < r.Date || p.Edited > r.Updated {
			return Record{}, library.Conflict
		}
		p.EditSeconds = str(v)
	}
	if v, exists := a["content_license"]; exists {
		r.License = str(v)
		if !slices.Contains([]string{"CC BY-SA 2.5", "CC BY-SA 3.0", "CC BY-SA 4.0"}, r.License) {
			return Record{}, library.Invalid
		}
	}
	if q.Op == "answers" {
		p.Answer = postID(a["answer_id"])
		var ok bool
		p.IsAccepted, ok = a["is_accepted"].(bool)
		if !ok || p.Answer == "" || p.Question != q.ID || p.Answer == p.Question || a["accepted_answer_id"] != nil {
			return Record{}, library.Conflict
		}
		r.ID = stackSite + ":answer:" + p.Answer
		r.Parent = stackSite + ":" + p.Question
		r.Link = "https://stackoverflow.com/a/" + p.Answer
		r.Type = "answer"
		r.Title = "Stack Overflow · answer " + p.Answer + " to question " + p.Question
	} else {
		title, ok := a["title"].(string)
		if !ok || !factText(title, 1024) || a["answer_id"] != nil || a["is_accepted"] != nil {
			return Record{}, library.Invalid
		}
		if q.Op == "title" && !strings.Contains(strings.ToLower(html.UnescapeString(title)), strings.ToLower(q.Terms)) {
			return Record{}, library.Conflict
		}
		if q.Tag != "" {
			tags := arr(a["tags"])
			found := false
			if len(tags) > 5 {
				return Record{}, library.Invalid
			}
			for _, v := range tags {
				tag, ok := v.(string)
				if !ok || !stackTag.MatchString(tag) {
					return Record{}, library.Invalid
				}
				found = found || tag == q.Tag
			}
			if !found {
				return Record{}, library.Conflict
			}
		}
		if p.Answers, ok = stackNumber(a["answer_count"]); !ok || p.Answers > 1<<31-1 {
			return Record{}, library.Invalid
		}
		if p.Answered, ok = a["is_answered"].(bool); !ok || p.Answered && p.Answers == 0 {
			return Record{}, library.Conflict
		}
		if v, present := a["accepted_answer_id"]; present {
			p.Accepted = postID(v)
			if p.Accepted == "" || p.Accepted == p.Question || p.Answers == 0 || !p.Answered {
				return Record{}, library.Conflict
			}
		}
		r.ID = stackSite + ":" + p.Question
		r.Link = "https://stackoverflow.com/q/" + p.Question
		r.Type = "question"
		r.Title = "Stack Overflow · question " + p.Question
	}
	if v, exists := a["link"]; exists {
		if !postLink(str(v), p) {
			return Record{}, library.Conflict
		}
	} else if q.Op != "answers" {
		return Record{}, library.Invalid
	}
	r.Post = p
	return r, nil
}

func keepStack(m *library.Edition, r Record) {
	m.Work = "stack:" + stackSite + ":" + r.Post.Question
	m.Basis = "creation"
	m.Link = "https://example.org/" + stackSite + strings.TrimPrefix(r.Link, "https://stackoverflow.com")
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = "Stack Exchange Network · Stack Overflow · synthetic pointer"
	m.Rights.Limits = "No post text or reuse grant. Check the revision history and attribution before any reuse."
	m.Note = "Technical discussion · reported acceptance is a community signal only"
}

func stackFields(o *library.Observation, q Query, r Record, i int) {
	p := r.Post
	o.Basis = "creation"
	o.Fields["site"] = stackSite
	o.Fields["question_id"] = p.Question
	o.Fields["updated"] = r.Updated
	o.Fields["last_edit"] = p.Edited
	if p.Answer == "" {
		o.Rank = q.Page*pageSize(q) + i + 1
		o.Reason = "Stack Overflow question"
		o.Fields["answers"] = strconv.Itoa(p.Answers)
		o.Fields["answered"] = strconv.FormatBool(p.Answered)
		o.Fields["accepted_answer"] = p.Accepted
	} else {
		o.Fields["answer_id"] = p.Answer
		o.Fields["is_accepted"] = strconv.FormatBool(p.IsAccepted)
		o.Reason = "Selected question context"
	}
}
func stackAssertion(a *library.Assertion, k string, r Record) {
	p := r.Post
	id := "question_id"
	if p.Answer != "" {
		id = "answer_id"
	}
	field := map[string]string{"title": id, "date": "creation_date", "link": id, "parent": "question_id", "license": "content_license", "updated": "last_activity_date", "last_edit": "last_edit_date", "answers": "answer_count", "answered": "is_answered", "accepted_answer": "accepted_answer_id", "is_accepted": "is_accepted", "question_id": "question_id", "answer_id": "answer_id"}[k]
	if k == "site" {
		a.Path = "request/site"
		return
	}
	if field == "" {
		return
	}
	a.Path = "/items/" + field
	switch k {
	case "date":
		a.Raw = p.CreatedSeconds
	case "updated":
		a.Raw = p.ActivitySeconds
	case "last_edit":
		a.Raw = p.EditSeconds
	case "parent":
		a.Raw = p.Question
	case "title", "link":
		a.Raw = p.Question
		if p.Answer != "" {
			a.Raw = p.Answer
		}
		a.Transform += " · synthetic pointer"
	}
}
