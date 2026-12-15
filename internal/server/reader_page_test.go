// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"testing"
	"unicode/utf8"
)

func TestReadingRange(t *testing.T) {
	for _, unit := range []string{"ş€中", "words \t", "📚reflow\n", "A\r\n\f"} {
		text := bytes.Repeat([]byte(unit), 5000)
		pos := 0
		for i := 1; ; i++ {
			a, b, count, short := readingRange(text, i, false)
			if a != pos || b <= a || b-a > 4096 || short || !utf8.Valid(text[a:b]) {
				t.Fatal("incorrect reflow", a, b, count)
			}
			pos = b
			if i == count {
				break
			}
		}
		if pos != len(text) {
			t.Fatal("lost text")
		}
	}
	text := append([]byte("One\f\f三\f"), bytes.Repeat([]byte("三"), 30000)...)
	for i, want := range []string{"One", "", "三"} {
		a, b, count, short := readingRange(text, i+1, true)
		if count != 4 || short || string(text[a:b]) != want {
			t.Fatal("physical", i+1)
		}
	}
	a, b, _, short := readingRange(text, 4, true)
	if !short || b-a > 65536 || !utf8.Valid(text[a:b]) {
		t.Fatal("large page")
	}
}

func TestReadingAccess(t *testing.T) {
	c := setup(t)
	a := manage(t, c.app)
	const path = "editions/e2/reading?number="
	for _, query := range []string{"", "-1", "0", "2", "1&number=2", "bad", "1&unknown=1"} {
		if w := a.request("GET", path+query, "", nil); w.Code != 422 {
			t.Fatal(query, w.Code)
		}
	}
	if r := c.do(path+"1", "", ""); r.Code != 403 {
		t.Fatal("client", r.Code)
	}
	var view struct {
		Edition, Text, SHA256     string
		Start, End, Number, Count int
	}
	r := a.request("GET", path+"1", "", nil)
	text, err := c.app.Store.Read("e2", false)
	m, _ := c.app.Store.Edition("e2")
	if err != nil || r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &view) != nil || view.Edition != "e2" || view.Text != string(text) || view.SHA256 != m.Hash || view.Start != 0 || view.End != len(text) || view.Count != 1 || view.Number != 1 {
		t.Fatal("edition", r.Code)
	}
	if _, err := c.app.Store.DB.Exec("insert into revoked(id) values('e2')"); err != nil {
		t.Fatal(err)
	}
	if w := a.request("GET", path+"1", "", nil); w.Code != 403 || bytes.Contains(w.Body.Bytes(), text) {
		t.Fatal("withdrawn page", w.Code)
	}
}
