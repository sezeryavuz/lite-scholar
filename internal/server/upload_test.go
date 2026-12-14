// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type preflightBody struct{ read bool }

func (b *preflightBody) Read([]byte) (int, error) { b.read = true; return 0, io.EOF }

func TestRejectBeforeUpload(t *testing.T) {
	const media = "multipart/form-data; boundary=synthetic"
	s := setup(t).app
	owner := manage(t, s)
	count := func(table string) int {
		var n int
		if e := s.Store.DB.QueryRow("select count(*) from " + table).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	records, receipts := count("edition"), count("receipt")
	for _, path := range []string{"imports", "editions/e2/artifacts"} {
		for i, row := range []struct {
			types    []string
			encoding string
			length   int64
			status   int
		}{
			{nil, "", 1, 415},
			{[]string{"application/json"}, "", 64 << 20, 415},
			{[]string{"multipart/form-data"}, "", 1, 415},
			{[]string{media, media}, "", 1, 415},
			{[]string{"multipart/form-data; boundary=" + strings.Repeat("a", 71)}, "", 1, 415},
			{[]string{media}, "gzip", 1, 415},
			{[]string{media}, "", uploadLimit + 1, 413},
		} {
			body := new(preflightBody)
			req := httptest.NewRequest("POST", origin+"/v1/"+path, body)
			req.ContentLength = row.length
			req.AddCookie(owner.cookie)
			req.Header.Set("Origin", origin)
			req.Header.Set("X-CSRF", owner.csrf)
			req.Header.Set("Idempotency-Key", "rejected-form")
			for _, typ := range row.types {
				req.Header.Add("Content-Type", typ)
			}
			if row.encoding != "" {
				req.Header.Set("Content-Encoding", row.encoding)
			}
			out := httptest.NewRecorder()
			s.ServeHTTP(out, req)
			if body.read || out.Code != row.status || len(s.uploads) != 0 {
				t.Fatalf("%s case=%d status=%d read=%v", path, i, out.Code, body.read)
			}
		}
	}
	if count("edition") != records || count("receipt") != receipts {
		t.Fatal("rejected form wrote state")
	}
}

type syntheticStream struct{}

func (syntheticStream) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestMultipartByteLimits(t *testing.T) {
	const mimeHeader = "--sample\r\nContent-Disposition: form-data; name=\"metadata\"\r\n\r\n"
	const fileHeader = "\r\n--sample\r\nContent-Disposition: form-data; name=\"file\"; filename=\"fixture\"\r\n\r\n"
	const end = "\r\n--sample--\r\n"
	for _, trial := range []struct {
		meta, file int
		valid      bool
	}{
		{8192, 64 << 20, true}, {8193, 1, false}, {2, 64<<20 + 1, false}, {2, 0, false},
	} {
		raw := strings.Repeat(" ", trial.meta-2) + "{}"
		prefix := mimeHeader + raw + fileHeader
		wire := io.MultiReader(strings.NewReader(prefix), io.LimitReader(syntheticStream{}, int64(trial.file)), strings.NewReader(end))
		metadata, content, e := readUpload(wire, "sample", int64(len(prefix)+trial.file+len(end)))
		if (e == nil) != trial.valid || trial.valid && (len(metadata) != trial.meta || len(content) != trial.file) {
			t.Fatal(trial, e)
		}
	}
	// The envelope cap applies to chunked input after the closing boundary.
	wire := mimeHeader + "{}" + fileHeader + "1" + end
	for _, extra := range []int64{0, 1} {
		tail := int64(uploadLimit-len(wire)) + extra
		input := io.MultiReader(strings.NewReader(wire), io.LimitReader(syntheticStream{}, tail))
		limited := http.MaxBytesReader(httptest.NewRecorder(), io.NopCloser(input), uploadLimit)
		_, _, e := readUpload(limited, "sample", -1)
		if (e != nil) != (extra > 0) {
			t.Fatal("epilogue", extra, e)
		}
	}
}

func TestMultipartFieldsAndKey(t *testing.T) {
	s := setup(t).app
	owner := manage(t, s)
	const meta = `{"title":"Synthetic","format":"text","rights":{"retain":true,"display":true,"basis":"CC0"}}`
	const meta2 = `{"rights":{"basis":"CC0","display":true,"retain":true},"format":"text","title":"Synthetic"}`
	send := func(id string, parts ...string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		for i := 0; i < len(parts); i += 2 {
			if e := form.WriteField(parts[i], parts[i+1]); e != nil {
				t.Fatal(e)
			}
		}
		if e := form.Close(); e != nil {
			t.Fatal(e)
		}
		typ := strings.Replace(form.FormDataContentType(), "multipart/form-data", "Multipart/Form-Data", 1)
		return owner.request("POST", "imports", id, &buf, typ)
	}
	for i, items := range [][]string{
		{"metadata", meta}, {"file", "file", "metadata", meta, "extra", "1"},
		{"metadata", meta, "metadata", meta}, {"file", "1", "file", "2"},
		{"file", "1", "metadata", "null"}, {"file", "1", "metadata", "[]"},
	} {
		if got := send(fmt.Sprintf("bad-form-%d", i), items...); got.Code != 422 {
			t.Fatal("malformed form", i, got.Code)
		}
	}
	const key = "same-actor-same-operation"
	one := send(key, "metadata", meta, "file", "a")
	two := send(key, "file", "a", "metadata", meta2)
	if one.Code != 201 || two.Code != 201 || !bytes.Equal(one.Body.Bytes(), two.Body.Bytes()) {
		t.Fatal("canonical identity", one.Code, two.Code)
	}
	if send(key, "file", "b", "metadata", meta).Code != 409 || send(key, "file", "a", "metadata", strings.Replace(meta, "Synthetic", "different", 1)).Code != 409 {
		t.Fatal("changed under same key")
	}
}

func TestInputEscapeChecks(t *testing.T) {
	s := setup(t).app
	owner := manage(t, s)
	for _, text := range []string{
		`{"original":"Study\ud800"}`, `{"original":"Study\udc00"}`,
		`{"original":"Study\u0000"}`,
		`{"original":"Study","sources":[],"\u017fources":["crossref"]}`,
	} {
		w := owner.request("POST", "searches", "input-checks", strings.NewReader(text))
		if w.Code != 422 {
			t.Fatal("ambiguous question", w.Code)
		}
	}
	valid := `{"original":"İzmir \ud834\udd1e","query":"İzmir","language":"tr"}`
	if got := owner.request("POST", "searches", "input-checks", strings.NewReader(valid)); got.Code != 201 {
		t.Fatal("failed question after rejection", got.Code)
	}
	rows, err := s.Store.Questions()
	if err != nil || len(rows) == 0 || rows[0].Original != "İzmir 𝄞" || rows[0].Query != "İzmir" {
		t.Fatal("question changed", err)
	}
}
