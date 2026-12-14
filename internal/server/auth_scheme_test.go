// SPDX-License-Identifier: Apache-2.0
package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeparateSessionCredentials(t *testing.T) {
	c := setup(t)
	owner := manage(t, c.app)
	token := strings.Join([]string{"Bearer", c.token}, " ")
	call := func(n int, extra string, headers ...string) int {
		r := httptest.NewRequest("GET", origin+"/v1/session", nil)
		for range n {
			r.AddCookie(owner.cookie)
		}
		if extra != "" {
			r.Header.Add("Cookie", extra)
		}
		for _, v := range headers {
			r.Header.Add("Authorization", v)
		}
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		return w.Code
	}
	for _, v := range []struct {
		name    string
		cookies int
		headers []string
	}{
		{"empty", 1, []string{""}},
		{"unsupported", 1, []string{"Basic"}},
		{"scheme_only", 1, []string{"Bearer"}},
		{"malformed", 1, []string{"malformed"}},
		{"mixed", 1, []string{token}},
		{"wrong_case", 1, []string{strings.ToLower(token)}},
		{"duplicate_cookie", 2, nil},
		{"duplicate_authorization", 0, []string{token, token}},
		{"trailing_header", 0, []string{token, ""}},
		{"space_at_end", 0, []string{token + " "}},
		{"space_at_start", 0, []string{" " + token}},
		{"two_spaces", 0, []string{strings.Replace(token, " ", "  ", 1)}},
		{"tab", 0, []string{strings.Replace(token, " ", "\t", 1)}},
	} {
		t.Run(v.name, func(t *testing.T) {
			if code := call(v.cookies, "", v.headers...); code != 401 {
				t.Fatal("ambiguous credential selected a session", code)
			}
		})
	}
	for name, v := range map[string]string{
		"malformed_cookie": "lite",
		"bad_quoted_value": "lite=\"unterminated",
		"many_cookies":     strings.Repeat("unrelated=1; ", 3001) + "lite=" + owner.cookie.Value,
		"split_cookie":     "lite=" + owner.cookie.Value,
	} {
		t.Run(name, func(t *testing.T) {
			if call(1, v) != 401 {
				t.Error("cookie selected a session")
			}
			if call(0, v, token) != 401 {
				t.Error("conflicting bearer selected a session")
			}
		})
	}
	for _, extra := range []string{"", "theme=dark"} {
		if call(1, extra) != 200 || call(0, extra, token) != 200 {
			t.Fatal("unambiguous access failed")
		}
	}
}
