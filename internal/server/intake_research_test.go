// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/http/httptest"
	"testing"
)

func TestAutomaticIntake(t *testing.T) {
	c := setup(t)
	a := manage(t, c.app)
	rights := library.Rights{Basis: "original", Retain: true, Display: true, Index: true}
	data := []byte("Title: Étude des nuages\nAuthors: A. Example; B. Example\nDOI: 10.0000/CLOUDS\nDate: 2025-06\nJournal: Synthetic observations\nLanguage: fr\nResults\nNo effect.")
	meta := library.JSON(M{"format": "auto", "rights": rights})
	upload := func() string {
		code, r := c.app.importFile(httptest.NewRequest("POST", origin+"/v1/imports", nil), &Principal{Actor: "owner"}, meta, data)
		if code != 201 {
			t.Fatal(code)
		}
		return r["edition"].(string)
	}
	id := upload()
	if id != upload() {
		t.Fatal("duplicate")
	}
	limited := operatorReply(t, c.do("editions/"+id, "", ""), 200)
	if limited["authors"] != nil || limited["bibliography"] != nil {
		t.Fatal("bibliography not granted")
	}
	grant := a.call("operational-clients", M{"library": c.app.Store.Library, "operation": "read-fields", "minutes": 2, "scopes": []string{"records:read", "search:local", "bibliography:read"}}, 201)
	reader := client{c.app, grant["token"].(string)}
	m := operatorReply(t, reader.do("editions/"+id, "", ""), 200)
	if len(m["authors"].([]any)) != 2 || m["edition"].(M)["doi"] != "10.0000/clouds" || m["bibliography"].(M)["container-title"] != "Synthetic observations" {
		t.Fatal(m)
	}
	path := "editions/" + id + "/metadata"
	key := library.ID("request")
	next := operatorReply(t, a.request("POST", path, key, bytes.NewBufferString(`{"title":"Correction"}`)), 201)["edition"].(string)
	if next == id {
		t.Fatal("mutated edition")
	}
	operatorReply(t, c.do(path, "edit-denied", `{"title":"forbidden"}`), 403)
	page := operatorReply(t, c.do("library?limit=1", "", ""), 200)
	older := operatorReply(t, c.do("library?limit=1&cursor="+page["next_cursor"].(string), "", ""), 200)
	if older["items"].([]any)[0].(M)["title"] != "Étude des nuages" {
		t.Fatal("wrong ordering")
	}
	pair := operatorReply(t, c.do("editions/"+id+"/related", "", ""), 200)
	if pair["items"].([]any)[0].(M)["relation"] != "same file bytes" {
		t.Fatal("missing version")
	}
	collection := operatorReply(t, c.do("collections", "collect-files", string(library.JSON(M{"name": "Notes", "editions": []string{id, next}}))), 201)
	run := operatorReply(t, c.do("runs/"+collection["run"].(string), "", ""), 200)
	if run["total"] != float64(2) || run["hits"].([]any)[0].(M)["kind"] != "document" {
		t.Fatal(run)
	}
	got := operatorReply(t, c.do("research", "local-files", `{"query":"nuages","language":"fr"}`), 200)
	if got["total"] != float64(2) {
		t.Fatal(got)
	}
	data = []byte("DOI: 10.0000/first\nDOI: 10.0000/second")
	item, e := c.app.Store.Edition(upload())
	if e != nil || item.DOI != "" || len(item.Conflicts) != 1 {
		t.Fatal("ambiguous DOI")
	}
}
