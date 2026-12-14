// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUnattendedOwner(t *testing.T) {
	s := setup(t).app
	old := s.Bootstrap
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil || s.SetOwnerKey(pub) != nil {
		t.Fatal("key")
	}
	now := s.Store.Now()
	s.Store.Now = func() time.Time { return now }
	login := func(token string, want int) {
		r := httptest.NewRequest("POST", origin+"/v1/session", bytes.NewBufferString(token))
		r.Header.Set("Origin", origin)
		r.Header.Set("Accept", "application/problem+json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || bytes.Contains(w.Body.Bytes(), []byte(token)) {
			t.Fatal(w.Code)
		}
		if want == 401 {
			var v M
			if w.Header().Get("Content-Type") != "application/problem+json" || json.Unmarshal(w.Body.Bytes(), &v) != nil || v["status"] != float64(401) || v["type"] != "about:blank" || v["error"] == nil {
				t.Fatal("problem")
			}
		}
	}
	code := func(site string) string {
		return base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, OwnerMessage(site, s.identity()["challenge"].(string))))
	}
	login(old, 401)
	login(code("https://other.invalid"), 401)
	first := code(origin)
	now = now.Add(5 * time.Minute)
	login(first, 401)
	second := code(origin)
	login(second, 200)
	login(second, 401)
	login(code(origin), 200)
	n := 0
	for _, p := range s.sessions {
		if p.Role == "owner" {
			n++
		}
	}
	if n != 1 {
		t.Fatal("old session survived new signature")
	}
}
