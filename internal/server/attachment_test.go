// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"mime/multipart"
	"net/http/httptest"
	"strconv"
	"testing"
)

func postLocalFile(t *testing.T, c client, id, key string, meta M, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if err := form.WriteField("metadata", string(library.JSON(meta))); err != nil {
		t.Fatal(err)
	}
	f, err := form.CreateFormFile("file", "example.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", origin+"/v1/editions/"+id+"/artifacts", &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, req)
	return w
}
func TestAttachmentBoundaries(t *testing.T) {
	c := setup(t)
	session := c.app.sessions[library.Hash([]byte(c.token))]
	session.Scopes = []string{"import:write"}
	input := M{"parent": "e2", "format": "text", "version": "1", "language": "en", "rights": M{"basis": "Fictional retention", "display": true, "retain": true, "index": true}}
	if w := postLocalFile(t, c, "e2", "import-without-records", input, "Private example one"); w.Code != 403 {
		t.Error("write-only scope probed parent", w.Code)
	}
	session.Scopes = []string{"records:read", "search:local", "passages:read", "import:write"}
	w := postLocalFile(t, c, "e2", "private-attachment", input, "Independently asserted attachment")
	var out struct{ Edition string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal("attachment failed", w.Code)
	}
	st := c.app.Store
	base, _ := st.Edition("e2")
	m, e := st.Edition(out.Edition)
	if e != nil || m.Title == base.Title || m.Rights.Reviewer != session.Actor {
		t.Error("inferred metadata or wrong reviewer", e)
	}
	if e := st.Revoke("e2"); e != nil {
		t.Fatal(e)
	}
	v, e := st.Edition(m.ID)
	if e != nil || v.AttachedTo != "" || v.Title == base.Title {
		t.Error("withdrawn metadata retained", e)
	}
	var n int
	if err := st.DB.QueryRow("select count(*) from edition where id=? and instr(meta,'attached_to')", m.ID).Scan(&n); err != nil || n != 0 {
		t.Error("parent link remained on disk", err)
	}
	if text, err := st.Read(m.ID, false); err != nil || string(text) != "Independently asserted attachment" {
		t.Error("lost independent bytes", err)
	}
}

// A manual comparison must work even when the file has no search words.
func TestAttachmentInspection(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	prior, e := st.Run("s1")
	if e != nil {
		t.Fatal(e)
	}
	session := c.app.sessions[library.Hash([]byte(c.token))]
	const route = "editions/e2/artifacts"
	const inspect = "runs/s1/attachments"
	if c.do(route, "", "").Code != 403 || c.do(inspect, "preview-denied", "{}").Code != 403 {
		t.Fatal("read-only access")
	}
	session.Scopes = append(session.Scopes, "import:write")
	input := M{"parent": "e2", "format": "text", "title": "Different wording", "version": "preprint A", "language": "tr", "rights": M{"basis": "Fictional retention", "display": true, "retain": true, "index": true, "quote": true}}
	const content = "Bulgular\nBağımsız bir gözlem."
	request := func() string {
		w := postLocalFile(t, c, "e2", "permitted-attachment", input, content)
		var out struct{ Edition string }
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Edition == "" {
			t.Fatal("attachment", w.Code)
		}
		return out.Edition
	}
	if w := postLocalFile(t, c, "e1", "parent-mismatch", input, content); w.Code != 409 {
		t.Error("parent mismatch", w.Code)
	}
	id := request()
	if request() != id {
		t.Error("changed id on retry")
	}
	if w := postLocalFile(t, c, "e2", "permitted-attachment", input, content+"!"); w.Code != 409 {
		t.Error("collision", w.Code)
	}
	for _, bad := range []string{"?cursor=forged", "?cursor=x&cursor=y", "?id=anything"} {
		if w := c.do(route+bad, "", ""); w.Code != 422 {
			t.Error("unscoped selector", w.Code)
		}
	}
	get := func() library.AttachmentPage {
		w := c.do(route, "", "")
		var page library.AttachmentPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
			t.Fatal("index", w.Code)
		}
		return page
	}
	first := get()
	file := first.Items[0]
	if file.Edition != id || file.Title != "Different wording" || file.Hash != library.Hash([]byte(content)) || file.Original != "" || file.Media != "text/plain" || first.Parent != "e2" || file.Digest == "" {
		t.Fatal("wrong source")
	}
	spec := library.Inspection{Parent: "e2", Edition: id, Digest: file.Digest}
	if _, e := st.Record(library.Event{Edition: "e2", Kind: "notice", Action: "concern", Reporter: "synthetic record", Reviewer: "owner"}); e != nil {
		t.Fatal(e)
	}
	if w := c.do(inspect, "stale-approval", string(library.JSON(spec))); w.Code != 409 {
		t.Error("stale inspection", w.Code)
	}
	current := get()
	if current.Warning != "concern" || current.Items[0].Digest == spec.Digest {
		t.Fatal("missed warning")
	}
	spec.Digest = current.Items[0].Digest
	body := string(library.JSON(spec))
	if w := c.do("runs/s0/attachments", "other-run", body); w.Code != 403 {
		t.Error("parent outside run", w.Code)
	}
	altered := spec
	altered.Parent = "e1"
	if w := c.do(inspect, "wrong-parent", string(library.JSON(altered))); w.Code == 201 {
		t.Fatal("wrong parent")
	}
	w := c.do(inspect, "inspect-permitted", body)
	var saved struct{ Question, Run string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.Question != prior.Question || saved.Run == prior.ID {
		t.Fatal("snapshot", w.Code)
	}
	if again := c.do(inspect, "inspect-permitted", body); again.Code != 201 || !bytes.Equal(w.Body.Bytes(), again.Body.Bytes()) {
		t.Error("different retry")
	}
	live, e := st.Run(saved.Run)
	if e != nil || len(live.Hits) != len(prior.Hits)+1 || live.Attachment != id || live.CopyFrom != "e2" || live.Base != "s1" || live.Mode != "attachment" || live.Complete != prior.Complete {
		t.Fatal("snapshot drift", e)
	}
	last := live.Hits[len(live.Hits)-1]
	if !last.SelectedFile || last.Edition != id || last.Study != "" || last.Family == prior.Hits[0].Family || last.Score != "" {
		t.Fatal("transferred search or study membership")
	}
	for _, audience := range []string{"local", "share"} {
		receipt, err := st.Bundle(library.Export{Run: saved.Run, Audience: audience, Revision: st.Revision()})
		if err != nil {
			t.Fatal(err)
		}
		raw := library.Canonical(receipt)
		if _, err = library.VerifyBytes(raw, library.Hash(raw)); err != nil {
			t.Fatal("verify", audience, err)
		}
		report := receipt.Payloads["report"].(map[string]any)
		expected := 1
		if audience == "share" {
			expected = 0
			if bytes.Contains(raw, []byte(id)) || bytes.Contains(raw, []byte(file.Title)) {
				t.Error("private selection disclosed")
			}
		}
		if report["selected_local_files"] != expected || report["editions_at_retrieval"] != len(prior.Hits) || report["attempts"] != 0 {
			t.Errorf("%s: selection counted as retrieval", audience)
		}
	}
	for i, receipt := range prior.Sources {
		cur := live.Sources[i]
		if !cur.Preserved || cur.Status != receipt.Status || cur.Attempts != 0 || cur.Bytes != 0 || len(cur.Receipts) > 0 {
			t.Error("lost coverage or charged again")
		}
	}
	if old, e := st.Run(prior.ID); e != nil || library.Digest(old) != library.Digest(prior) {
		t.Error("modified prior result", e)
	}
	if w := c.do("runs/"+saved.Run+"/attachments", "duplicate-inspection", body); w.Code != 409 {
		t.Error("duplicate file")
	}
	if w := c.do("editions/"+id+"/passages?section=Bulgular", "", ""); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Bağımsız")) {
		t.Error("missing separate quotation", w.Code)
	}
	if w := c.do("runs/"+saved.Run+"/review-state", "", ""); w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(id)) {
		t.Error("transferred events", w.Code)
	}
	session.Audience = "s1"
	if w := c.do(route, "", ""); w.Code == 200 || bytes.Contains(w.Body.Bytes(), []byte(id)) {
		t.Error("cross snapshot file list", w.Code)
	}
	if w := c.do(inspect, "inspect-permitted", body); w.Code == 201 {
		t.Error("scoped retry")
	}
	session.Audience = ""
	if e = st.Revoke(id); e != nil {
		t.Fatal(e)
	}
	if w := postLocalFile(t, c, "e2", "permitted-attachment", input, content); w.Code != 403 {
		t.Fatal("withdrawn receipt", w.Code)
	}
	after, e := st.Run(saved.Run)
	if e != nil || after.Attachment != "" || after.CopyFrom != "" || len(after.Hits) != len(prior.Hits) || bytes.Contains(library.JSON(after), []byte(content)) {
		t.Fatal("withdrawal", e)
	}
}

func TestAttachmentPages(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	p := c.app.sessions[library.Hash([]byte(c.token))]
	p.Scopes = append(p.Scopes, "import:write")
	makeItem := func(i int) library.Input {
		return library.Input{Meta: library.Edition{Title: "Sample", Version: "1", Native: strconv.Itoa(i), AttachedTo: "e2", Source: "local", Rights: library.ExampleRights()}, Text: []byte("fictional text")}
	}
	var rows []library.Input
	for i := 0; i < 31; i++ {
		rows = append(rows, makeItem(i))
	}
	items, e := st.Import(rows)
	if e != nil {
		t.Fatal(e)
	}
	all := map[string]bool{}
	get := func(cursor string) string {
		w := c.do("editions/e2/artifacts"+cursor, "", "")
		var page library.AttachmentPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Items) > 25 {
			t.Fatal("page", w.Code)
		}
		for _, v := range page.Items {
			if v.Edition == "" || all[v.Edition] {
				t.Fatal("duplicate")
			}
			all[v.Edition] = true
		}
		return page.Next
	}
	token := get("")
	if token == "" || len(all) != 25 {
		t.Fatal("first page")
	}
	if _, e = st.Import([]library.Input{makeItem(32)}); e != nil {
		t.Fatal(e)
	}
	if e = st.Revoke(items[3].ID); e != nil {
		t.Fatal(e)
	}
	suffix := "?cursor=" + token
	if w := c.do("editions/e1/artifacts"+suffix, "", ""); w.Code != 422 {
		t.Error("cross-parent cursor")
	}
	if get(suffix) != "" || len(all) != 30 || all[items[3].ID] {
		t.Error("unstable continuation")
	}
}

func TestAttachmentGrantAndRedactedReport(t *testing.T) {
	c := setup(t)
	st := c.app.Store
	input := library.Input{Meta: library.Edition{Source: "local", Native: "internal-key", Title: "Another wording", Version: "3", AttachedTo: "e2", Rights: library.ExampleRights()}, Text: []byte("Separate wording")}
	added, e := st.Import([]library.Input{input})
	if e != nil {
		t.Fatal(e)
	}
	idx, _, e := st.Attachments("e2", 100)
	if e != nil || len(idx.Items) != 1 {
		t.Fatal("selection", e)
	}
	out, e := st.InspectAttachment("s1", library.Inspection{Parent: "e2", Edition: added[0].ID, Digest: idx.Items[0].Digest})
	if e != nil {
		t.Fatal(e)
	}
	if !c.app.shareable(out) {
		t.Fatal("explicit lab permission missed")
	}
	c.app.sessions[library.Hash([]byte(c.token))].Audience = out.ID
	response := c.do("runs/"+out.ID, "", "")
	var projected library.Run
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &projected) != nil || len(projected.Hits) != len(out.Hits) {
		t.Fatal("snapshot grant", response.Code)
	}
	item := projected.Hits[len(projected.Hits)-1]
	if !item.SelectedFile || item.Why != "approved manual file selection" || item.Native != "" || projected.Attachment != "" || projected.CopyFrom != "" || projected.Base != "" {
		t.Error("projected manual match")
	}
	b, e := st.Bundle(library.Export{Run: out.ID, Audience: "share", Revision: st.Revision()})
	if e != nil {
		t.Fatal(e)
	}
	raw := library.Canonical(b)
	report := b.Payloads["report"].(map[string]any)
	if _, err := library.VerifyBytes(raw, library.Hash(raw)); err != nil || report["selected_local_files"] != 1 || bytes.Contains(raw, []byte("internal-key")) || bytes.Contains(raw, []byte("attached_to")) || bytes.Contains(raw, []byte("copy_from")) {
		t.Fatal("redistribution projection", err)
	}
}
