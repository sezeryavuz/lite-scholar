package server

import (
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestReadOnlyAtQuota(t *testing.T) {
	c := setup(t)
	s := c.app.Store
	u, e := s.Space()
	if e != nil {
		t.Fatal(e)
	}
	s.Profile.Saved = u.Saved
	if w := c.do("searches/q1/runs", "quota-run", "{}"); w.Code != 507 {
		t.Fatal("write", w.Code)
	}
	if w := c.do("editions/e2/passages?section=Results", "", ""); w.Code != 200 {
		t.Fatal("read", w.Code)
	}
	rev := s.Revision()
	for _, audience := range []string{"local", "share"} {
		tail := "?revision=" + strconv.Itoa(rev) + "&audience=" + audience
		preview := c.do("runs/s1/stream-preview"+tail, "", "")
		var meta struct {
			Digest string
			Saved  bool
		}
		if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &meta) != nil || meta.Saved {
			t.Fatal(preview.Code)
		}
		expected, err := s.Bundle(library.Export{Run: "s1", Revision: rev, Audience: audience})
		if err != nil || library.Digest(expected) != meta.Digest {
			t.Fatal("mismatched digest", err)
		}
		download := func(token, tag string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("GET", origin+"/v1/runs/s1/stream"+tail, nil)
			req.Header.Set("If-Match", tag)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			c.app.ServeHTTP(w, req)
			return w
		}
		if download(c.token, "").Code != 428 || download(c.token, "*").Code != 412 {
			t.Fatal("preview bypass")
		}
		tag := strconv.Quote(meta.Digest)
		restricted := c.app.issue(Principal{Actor: "scoped", Audience: "s1", Library: s.Library, Expiry: s.Now().Add(time.Hour), Scopes: []string{"records:read", "export:create"}})
		if download(restricted, tag).Code != 403 {
			t.Fatal("scope")
		}
		response := download(c.token, tag)
		if response.Code != 200 || library.Hash(response.Body.Bytes()) != meta.Digest {
			t.Fatal("streaming integrity", response.Code)
		}
		if after, e := s.Space(); e != nil || after.Saved != u.Saved {
			t.Fatal("stream changed storage")
		}
		if audience == "share" {
			if err := s.Revoke("e2"); err != nil {
				t.Fatal(err)
			}
			if download(c.token, tag).Code != 412 {
				t.Fatal("withheld data remained downloadable")
			}
		}
	}
}
