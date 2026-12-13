// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"mime/multipart"
	"net/http/httptest"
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
