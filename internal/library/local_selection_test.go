// SPDX-License-Identifier: Apache-2.0
package library

import "testing"

func TestLocalFileNeverAnnouncesPublicationOrActivity(t *testing.T) {
	for _, lane := range []string{"research", "data", "discussion", "news"} {
		hit := Hit{Edition: "file", Family: "distinct", Lane: lane, Source: "local", SelectedFile: true}
		original := Run{ID: "previous", Mode: "example", Sources: []Coverage{{Source: "other", Status: "partial"}}}
		with := Run{ID: "second", Base: original.ID, Mode: "attachment", Attachment: "file", Hits: []Hit{hit}, Sources: original.Sources}
		changes := Diff(original, with)
		if len(changes) != 1 || changes[0].Kind != "selected local file" || changes[0].Edition != "file" {
			t.Errorf("%s selection: %v", lane, changes)
		}
		// A comparison can retain earlier local choices.
		with.Attachment = "second file"
		if again := Diff(original, with); len(again) != 1 || again[0].Kind != "selected local file" {
			t.Errorf("%s retained: %v", lane, again)
		}
		if gone := Diff(with, original); len(gone) != 1 || gone[0].Kind != "local selection absent" {
			t.Errorf("%s omitted: %v", lane, gone)
		}
		matched := hit
		matched.SelectedFile = false
		if count := countTopics(with); count.undated != 0 || len(count.groups) != 0 {
			t.Error("inflated attention")
		}
		if next := Diff(with, Run{Hits: []Hit{matched}}); len(next) != 1 || next[0].Kind != "local file match" {
			t.Error("lost local match")
		}
		matched.Why = "local full text"
		if ch := Diff(Run{}, Run{Mode: "local", Hits: []Hit{matched}}); len(ch) != 1 || ch[0].Kind == "selected local file" {
			t.Error("search mistaken for manual selection")
		}
	}
}
