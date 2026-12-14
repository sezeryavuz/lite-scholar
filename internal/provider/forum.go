// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const forumHost = "forum.example.org"

func forumPath(choice string) string {
	switch choice {
	case "":
		return "/latest.rss"
	case "category":
		return "/c/instruments/8.rss"
	case "tag":
		return "/tag/temperature.rss"
	case "topic":
		return "/t/field-sensors/71.rss"
	}
	return ""
}

var (
	forumLink = regexp.MustCompile(`^https://forum[.]example[.]org/t/[a-z0-9-]{1,120}/([1-9][0-9]{0,14})(?:/([1-9][0-9]{0,14}))?$`)
	forumPost = regexp.MustCompile(`^https://forum[.]example[.]org/posts/([1-9][0-9]{0,14})$`)
)

// The post's position in a topic is not the instance-wide post ID.
// An instance needs a reviewed ID convention as well as a feed URL.
func forumRecord(t Template, r *Record) error {
	info := r.Feed
	if t.Host != forumHost || t.Path != forumPath(t.Query.ID) || info.Format != "RSS" || info.Key != "guid" {
		return library.Denied
	}
	path := forumLink.FindStringSubmatch(r.Link)
	if len(path) != 3 {
		return library.Conflict
	}
	info.Role, info.Forum, info.Topic = "Public discussion example", forumHost, path[1]
	r.Type = "story"
	r.Title = "Forum · topic " + info.Topic
	if t.Query.ID == "topic" {
		post := forumPost.FindStringSubmatch(r.ID)
		if info.Topic != "71" || len(post) != 2 || path[2] == "" {
			return library.Conflict
		}
		r.Type = "comment"
		info.Post, info.Position = post[1], path[2]
		r.ID = forumHost + ":post:" + info.Post
		r.Title = "Forum · post " + info.Post + " in topic " + info.Topic
		r.Parent = forumHost + ":topic:" + info.Topic
	} else {
		key := forumLink.FindStringSubmatch(r.ID)
		if len(key) != 3 || key[1] != info.Topic || key[2] != "" || path[2] != "" {
			return library.Conflict
		}
		r.ID = forumHost + ":topic:" + info.Topic
	}
	r.Link = "https://" + forumHost + "/t/-/" + info.Topic
	if info.Position != "" {
		r.Link += "/" + info.Position
	}
	return nil
}

func feedWork(t Template, id, parent string) string {
	if t.Query.Provider == "discourse_demo" {
		if parent != "" {
			id = parent
		}
		return "discussion:" + id
	}
	return "feed:" + feedKey(t, id)
}

func forumAssertions(o *library.Observation, t Template, f *FeedEntry) {
	if f.Forum == "" {
		return
	}
	add := func(key, value, path string) {
		if value == "" {
			return
		}
		o.Fields[key] = value
		o.Assertions[key] = library.Assertion{Normal: value, Raw: value, Origin: o.ID, Path: path, Transform: mapper(t.Query.Provider) + " · public ID", Confidence: "parsed fixture"}
	}
	add("instance", f.Forum, "request/host")
	add("topic_id", f.Topic, "channel/item/link")
	add("post_id", f.Post, "channel/item/guid")
	add("post_number", f.Position, "channel/item/link")
	for _, k := range []string{"title", "link", "parent"} {
		a := o.Assertions[k]
		if a.Normal == "" {
			continue
		}
		a.Raw = f.Topic
		a.Path = "channel/item/link"
		if k == "title" && f.Post != "" {
			a.Raw = f.Post
			a.Path = "channel/item/guid"
		}
		a.Transform = mapper(t.Query.Provider) + " · generated from topic and post IDs"
		o.Assertions[k] = a
	}
}

// A topic snapshot must bind one public address to exactly one post.
// Ambiguity affects both locators. Neither can support a later citation.
func forumConsistent(items []Record) bool {
	ids, links := map[string]bool{}, map[string]bool{}
	for _, r := range items {
		if ids[r.ID] || links[r.Link] {
			return false
		}
		ids[r.ID], links[r.Link] = true, true
	}
	return true
}
