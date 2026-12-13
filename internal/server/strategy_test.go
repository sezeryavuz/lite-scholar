// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestStrategyPreviewAndOwnerKeywords(t *testing.T) {
	c := setup(t)
	a := manage(t, c.app)
	editions, e := c.app.Store.CSL([]byte(`[{"id":"x","type":"article-journal","title":"Ölçüm","language":"tr","author":[{"literal":"Synthetic Group"}],"keyword":"ısı adası; algılayıcılar","note":"private input"}]`), library.ExampleRights())
	if e != nil {
		t.Fatal(e)
	}
	id := "editions/" + editions[0].ID
	owner := a.request("GET", id, "", nil)
	if owner.Code != 200 || bytes.Contains(owner.Body.Bytes(), []byte("private input")) || !bytes.Contains(owner.Body.Bytes(), []byte("Synthetic Group")) || !bytes.Contains(owner.Body.Bytes(), []byte("ısı adası")) {
		t.Fatal("owner projection", owner.Code)
	}
	reader := c.do(id, "", "")
	if reader.Code != 200 || bytes.Contains(reader.Body.Bytes(), []byte("private input")) || bytes.Contains(reader.Body.Bytes(), []byte("Synthetic Group")) || bytes.Contains(reader.Body.Bytes(), []byte("ısı adası")) {
		t.Fatal("reader projection", reader.Code)
	}
	q := library.Question{Original: "Heat in plots", Turkish: "Kentsel etkiler", Mode: "ranked", Query: "ısı", Language: "tr", Variants: []library.Variant{{Language: "tr", Field: "subject", Query: "ISI"}}, Filters: &library.Filters{Language: "tr", Focus: "research"}}
	request := func(op, key string, body any, code int) M {
		w := a.request("POST", op, key, bytes.NewReader(library.JSON(body)))
		var v M
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal(op, w.Code)
		}
		return v
	}
	saved := request("searches", "create-local", q, 201)
	path := "searches/" + saved["question"].(string)
	preview := request(path+"/preview", "plan-local", M{}, 200)
	expr, e := q.Expression()
	if e != nil || preview["expression"] != expr || preview["external_attempts"] != float64(0) || preview["recipe"] != q.Ranking() {
		t.Fatal("preview", e)
	}
	out := request(path+"/runs", "execute-local", M{"mode": "local", "plan": preview["plan"]}, 202)
	run, e := c.app.Store.Run(out["run"].(string))
	if e != nil || len(run.Hits) != 1 || run.Hits[0].Edition != editions[0].ID || run.Recipe != q.Ranking() {
		t.Fatal("local search", e)
	}
	if e = c.app.Store.Revoke(editions[0].ID); e != nil {
		t.Fatal(e)
	}
	if denied := a.request("GET", id, "", nil); denied.Code == 200 || bytes.Contains(denied.Body.Bytes(), []byte("ısı adası")) {
		t.Fatal("withdrawn keywords")
	}
}
