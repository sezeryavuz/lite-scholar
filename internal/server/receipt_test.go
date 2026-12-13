package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestImportKeyUsesCanonicalParts(t *testing.T) {
	c := setup(t)
	c.app.sessions[library.Hash([]byte(c.token))].Scopes = append(c.app.sessions[library.Hash([]byte(c.token))].Scopes, "import:write")
	send := func(content string, backwards bool) *httptest.ResponseRecorder {
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		info := `{"title":"Test","format":"text","rights":{"basis":"CC0","display":true,"retain":true,"index":true}}`
		if !backwards {
			form.WriteField("metadata", info)
		}
		w, _ := form.CreateFormFile("file", library.ID("irrelevant"))
		w.Write([]byte(content))
		if backwards {
			form.WriteField("metadata", "  "+info)
		}
		form.Close()
		r := httptest.NewRequest("POST", origin+"/v1/imports", &b)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set("Idempotency-Key", "upload-test")
		recorder := httptest.NewRecorder()
		c.app.ServeHTTP(recorder, r)
		return recorder
	}
	a := send("value", false)
	b := send("value", true)
	if a.Code != 201 || b.Code != 201 || a.Body.String() != b.Body.String() || send("other", false).Code != 409 {
		t.Fatal("multipart identity", a.Code, b.Code)
	}
}

func TestConcurrentPacedRetry(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	send := func(key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", origin+"/v1/simulations", strings.NewReader(body))
		req.AddCookie(a.cookie)
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF", a.csrf)
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}
	input := M{"scenario": M{"sources": []string{"hn_search"}}}
	w := send("preview-retry", string(library.JSON(input)))
	var v M
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal(w.Code)
	}
	input["confirm"] = v["digest"]
	body := string(library.JSON(input))
	replies := make([]string, 12)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() {
			a := send("paced-retry", body)
			if a.Code != 201 {
				t.Errorf("status %d", a.Code)
			}
			replies[i] = a.Body.String()
		})
	}
	wg.Wait()
	for _, x := range replies {
		if x != replies[0] {
			t.Fatal("jobs differ")
		}
	}
	usage, _ := s.Ledger.Status()
	if usage.Used.Attempts != 2 {
		t.Fatal(usage.Used)
	}
	input["confirm"] = "different"
	if send("paced-retry", string(library.JSON(input))).Code != 409 {
		t.Fatal("body conflict")
	}
}
