// SPDX-License-Identifier: Apache-2.0
package library

import (
	"encoding/json"
	"slices"
)

// A local file is a separate edition even if the owner chose a bibliographic
// parent. The selector grants no rights and supplies no study identity.
type Attachment struct {
	Edition  string `json:"edition"`
	Title    string `json:"title"`
	Version  string `json:"version"`
	Media    string `json:"media"`
	Hash     string `json:"sha256"`
	Original string `json:"original_sha256,omitempty"`
	Tool     string `json:"reader"`
	Status   string `json:"warning"`
	Captured string `json:"captured"`
	Basis    string `json:"basis"`
	Until    string `json:"until,omitempty"`
	Digest   string `json:"digest"`
}

type AttachmentPage struct {
	Parent  string       `json:"parent"`
	Warning string       `json:"warning"`
	Items   []Attachment `json:"items"`
	Next    string       `json:"next_cursor,omitempty"`
}

type Inspection struct {
	Parent  string `json:"parent"`
	Edition string `json:"edition"`
	Digest  string `json:"digest"`
}

func (s *Store) attachment(base, m Edition) (Attachment, error) {
	if m.AttachedTo != base.ID || m.ID == base.ID || m.Source != "local" || m.Hash == "" || !one(m.Media, "text/plain", "application/pdf") || m.Media == "application/pdf" && m.Original == "" || !m.Rights.Allows(s.Now()) || s.Profile.Version == "hosted-small/1" && !m.Rights.Host {
		return Attachment{}, Denied
	}
	a := Attachment{Edition: m.ID, Title: m.Title, Version: m.Version, Media: m.Media, Hash: m.Hash, Original: m.Original, Tool: m.Tool, Status: m.Warning(s.Now()), Captured: m.Retrieved, Basis: m.Rights.Basis, Until: m.Rights.Until}
	a.Digest = Digest([]any{"local-attachment/1", s.Library, base.ID, base.Version, base.Hash, base.Warning(s.Now()), a, m.Rights})
	return a, nil
}

// Use the last examined row as a high-water mark. Newer files cannot
// shift an unread row onto an earlier page. An absent or expired parent
// never becomes a path to independently retained copies.
func (s *Store) Attachments(parent string, before int) (AttachmentPage, int, error) {
	view := AttachmentPage{Parent: parent, Items: []Attachment{}}
	base, err := s.Edition(parent)
	if err != nil {
		return view, 0, err
	}
	view.Warning = base.Warning(s.Now())
	rows, err := s.DB.Query(`select rowid,meta from edition
 where rowid<? and source='local' and id not in (select id from revoked)
 and json_extract(cast(meta as text),'$.attached_to')=? order by rowid desc limit 26`, before, parent)
	if err != nil {
		return view, 0, Damaged
	}
	defer rows.Close()
	last, seen := 0, 0
	for rows.Next() {
		var i int
		var b []byte
		var m Edition
		if rows.Scan(&i, &b) != nil || json.Unmarshal(b, &m) != nil {
			return view, 0, Damaged
		}
		if last != 0 && i >= last {
			return view, 0, Damaged
		}
		if seen == 25 {
			return view, last, nil
		}
		seen++
		last = i
		a, e := s.attachment(base, m)
		if e == nil {
			view.Items = append(view.Items, a)
		}
	}
	return view, 0, rows.Err()
}

// InspectAttachment freezes a local comparison without changing the
// original question, importing a review or running any search again.
func (s *Store) InspectAttachment(run string, in Inspection) (Run, error) {
	prev, e := s.Run(run)
	if e != nil {
		return Run{}, e
	}
	if len(prev.Hits) >= 600 {
		return Run{}, Capacity
	}
	if in.Parent == "" || in.Edition == "" || in.Digest == "" {
		return Run{}, Invalid
	}
	if !slices.ContainsFunc(prev.Hits, func(h Hit) bool { return h.Edition == in.Parent }) ||
		slices.ContainsFunc(prev.Sources, func(c Coverage) bool { return c.Source == "rights" && c.Status == "denied" }) {
		return Run{}, Denied
	}
	if slices.ContainsFunc(prev.Hits, func(h Hit) bool { return h.Edition == in.Edition }) {
		return Run{}, Conflict
	}
	q, e := s.Question(prev.Question)
	if e != nil || Digest(q) != prev.Lineage {
		return Run{}, Conflict
	}
	base, e := s.Edition(in.Parent)
	if e != nil {
		return Run{}, e
	}
	m, e := s.Edition(in.Edition)
	if e != nil {
		return Run{}, e
	}
	a, e := s.attachment(base, m)
	if e != nil {
		return Run{}, e
	}
	if a.Digest != in.Digest {
		return Run{}, Conflict
	}
	if _, e = s.Read(m.ID, false); e != nil {
		return Run{}, e
	}
	if m.Original != "" {
		if _, e = s.Read(m.ID, true); e != nil {
			return Run{}, e
		}
	}
	out := Run{Mode: "attachment", Base: prev.ID, CopyFrom: base.ID, Attachment: m.ID, Recipe: prev.Recipe, Hits: prev.Hits, Observations: prev.Observations}
	for _, c := range prev.Sources {
		c.Attempts, c.Bytes, c.Credits = 0, 0, 0
		c.Preserved, c.Receipts, c.Checkpoint = true, nil, "unchanged"
		out.Sources = append(out.Sources, c)
	}
	out.Sources = append(out.Sources, Coverage{Source: "local", Operation: "attachment", Status: "ok", Reason: "separately selected file · identity requires review", Observed: 1, Checkpoint: "unchanged"})
	selected := HitFor(m, "selected local attachment · separate edition", "", s.Now())
	selected.SelectedFile = true
	out.Hits = append(out.Hits, selected)
	return s.Freeze(q, out)
}
