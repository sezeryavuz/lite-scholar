// SPDX-License-Identifier: Apache-2.0
package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestLayoutLookup(t *testing.T) {
	c := setup(t)
	store := c.app.Store
	raw := "Results\nAt dawn the ﬁeld sıcak-\r\nlığı fell. ﬂat flat."
	imported, e := store.Import([]library.Input{{Meta: library.Edition{Title: "Local typography", Version: "1", Source: "fixture", Native: "typo1", Rights: library.ExampleRights()}, Text: []byte(raw)}})
	if e != nil {
		t.Fatal(e)
	}
	id := imported[0].ID
	base := "editions/" + id + "/"
	path := base + "locate"
	const body = `{"literal":"field sıcaklığı","fold_layout":true}`
	if w := c.do(path, "fold-denied", body); w.Code != 403 {
		t.Fatal(w.Code)
	}
	p := c.app.sessions[library.Hash([]byte(c.token))]
	p.Scopes = append(p.Scopes, "import:write")
	before := store.Revision()
	for _, tc := range []struct {
		query string
		want  int
	}{
		{`{"literal":"field sıcaklığı"}`, 404},
		{`{"literal":"field sıcaklığı","fold_layout":false}`, 404},
		{`{"literal":"flat","fold_layout":true}`, 409},
		{`{"literal":"ield","fold_layout":true}`, 404},
		{`{"literal":"ﬁeld"}`, 200},
		{`{"literal":"field","fold_layout":"yes"}`, 422},
		{`{"literal":"field","fold_layout":true,"change_original":true}`, 422},
	} {
		w := c.do(path, library.ID("fold"), tc.query)
		if w.Code != tc.want {
			t.Errorf("body %s got %d want %d", tc.query, w.Code, tc.want)
		}
	}
	a := c.do(path, "fold-key1", body)
	var selection struct{ Start, End int }
	if a.Code != 200 || json.Unmarshal(a.Body.Bytes(), &selection) != nil ||
		selection.Start != strings.Index(raw, "ﬁeld") || selection.End != strings.Index(raw, " fell") {
		t.Fatal("wrong selection", a.Code, a.Body)
	}
	again := c.do(path, "fold-key1", `{"fold_layout":true, "literal":"field sıcaklığı"}`)
	if again.Code != 200 || again.Body.String() != a.Body.String() {
		t.Fatal("lookup retry")
	}
	if c.do(path, "fold-key1", `{"literal":"field sıcaklığı"}`).Code != 409 {
		t.Fatal("changed lookup mode")
	}
	url := base + "passages?start=" + string(library.JSON(selection.Start)) + "&end=" + string(library.JSON(selection.End))
	v := c.do(url, "", "")
	var passage library.Passage
	if v.Code != 200 || json.Unmarshal(v.Body.Bytes(), &passage) != nil || passage.Quote != raw[selection.Start:selection.End] || passage.QuoteHash != library.Hash([]byte(passage.Quote)) || passage.Locator.Reading == nil || passage.Locator.Reading.Text != "field sıcaklığı" || len(passage.Locator.Reading.Changes) != 2 {
		t.Fatal("raw quotation and reading", v.Code)
	}
	if store.Revision() != before {
		t.Fatal("lookup changed research revision")
	}
	if e := store.Revoke(id); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"fold-key1", "fold-key2"} {
		w := c.do(path, key, body)
		if w.Code == 200 || strings.Contains(w.Body.String(), "start") {
			t.Error("withdrawn lookup", w.Code)
		}
	}
}
