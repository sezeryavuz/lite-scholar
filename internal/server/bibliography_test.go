// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestImportedBibliography(t *testing.T) {
	c := setup(t)
	p := c.app.sessions[library.Hash([]byte(c.token))]
	p.Scopes = append(p.Scopes, "import:write")
	send := func(t *testing.T, format, input, key string, status int) string {
		t.Helper()
		var body bytes.Buffer
		f := multipart.NewWriter(&body)
		meta := M{"format": format, "rights": library.ExampleRights()}
		if e := f.WriteField("metadata", string(library.JSON(meta))); e != nil {
			t.Fatal(e)
		}
		file, e := f.CreateFormFile("file", "unrelated.txt")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = file.Write([]byte(input)); e != nil {
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", origin+"/v1/imports", &body)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", f.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		res := httptest.NewRecorder()
		c.app.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("expected %d got %d", status, res.Code)
		}
		if status != 201 {
			return ""
		}
		var result struct {
			Count   int
			Edition string
		}
		if json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Count != 1 || result.Edition == "" {
			t.Fatal("missing import result")
		}
		return result.Edition
	}
	for format, sample := range map[string]string{
		"bibtex": `@unpublished{bitki, title={Sıcaklık}, author={{Field and Forest}}, year=2024, entrysubtype={preprint}, language={tr}}`,
		"ris":    "TY  - UNPB\nC1  - LiteScholar/preprint\nID  - bitki\nTI  - Sıcaklık\nAU  - {Field and Forest}\nDA  - 2024\nLA  - tr\nER  -\n",
		"csl":    `[{"id":"bitki","type":"manuscript","custom":{"lite-scholar-item-type":"preprint"},"title":"Sıcaklık","language":"tr","author":[{"literal":"Field and Forest"}],"issued":{"raw":"2024"}}]`,
	} {
		t.Run(format, func(t *testing.T) {
			key := "local-book-" + format
			id := send(t, format, sample, key, 201)
			if same := send(t, format, sample, key, 201); id != same {
				t.Fatal("retry")
			}
			send(t, format, sample+"\n", key, 409)
			if again := send(t, format, sample, key+"-again", 201); again != id {
				t.Fatal("identity")
			}
			item, e := c.app.Store.Edition(id)
			authors, _ := item.Bibliography()
			if e != nil || item.Source != format || item.Kind != "preprint" || item.Native != "bitki" || item.Language != "tr" || item.Date != "2024" || !slices.Equal(authors, []string{"Field and Forest"}) {
				t.Errorf("incorrect origin, name, date or file kind, got %s %s %s", item.Source, item.Kind, item.Date)
			}
		})
	}
	for i, contents := range map[string]string{
		"repeated":       `[{"title":"A","id":"x"},{"title":"B","id":"x"}]`,
		"invalid-name":   `[{"title":"\ud802","id":"q"}]`,
		"zero-codepoint": `[{"title":"A","id":"x","note":"\u0000"}]`,
		"ambiguous":      `[{"title":"A","id":"x","citation-key":"k"},{"title":"B","id":"y","citation-key":"k"}]`,
		"inconsistent":   `[{"title":"A","id":"x","type":"dataset","custom":{"lite-scholar-item-type":"preprint"}}]`,
	} {
		t.Run(i, func(t *testing.T) { send(t, "csl", contents, "invalid-"+i, 422) })
	}
}
