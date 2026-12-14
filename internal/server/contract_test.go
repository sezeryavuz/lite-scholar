package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestOpenAPI(t *testing.T) {
	spec := OpenAPI()
	artifact, e := os.ReadFile("../../api/openapi.json")
	if e != nil || !bytes.Equal(artifact, library.Canonical(spec)) {
		t.Fatal("refresh the reference with make contract")
	}
	var document M
	if json.Unmarshal(artifact, &document) != nil || document["openapi"] != "3.1.0" {
		t.Fatal("invalid JSON")
	}
	var check func(any)
	check = func(v any) {
		switch x := v.(type) {
		case M:
			if raw, ok := x["$ref"].(string); ok {
				var target any = document
				if !strings.HasPrefix(raw, "#/components/schemas/") {
					t.Fatal(raw)
				}
				for _, k := range strings.Split(strings.TrimPrefix(raw, "#/"), "/") {
					if target = target.(M)[k]; target == nil {
						t.Fatal("missing reference", raw)
					}
				}
			}
			for _, item := range x {
				check(item)
			}
		case []any:
			for _, item := range x {
				check(item)
			}
		}
	}
	check(document)
	ids, paths := map[string]bool{}, map[string]bool{}
	for _, op := range operations {
		key := op.Method + op.Path
		if ids[op.Name] || paths[key] || op.Permission == "" || op.Name == "" || op.Summary == "" {
			t.Fatal("ambiguous operation", op)
		}
		ids[op.Name] = true
		paths[key] = true
		path := "/v1" + strings.Replace(op.Path, "{id}", "sample-7_9", 1)
		if !route(op.Method, path) || route(op.Method, path+"/") || route(op.Method, path+"/unknown/operation/extra") {
			t.Fatal("misrouted", path)
		}
		if strings.Contains(op.Path, "{id}") && (route(op.Method, "/v1"+strings.Replace(op.Path, "{id}", "", 1)) || route(op.Method, "/v1"+strings.Replace(op.Path, "{id}", "../abc", 1))) {
			t.Fatal("invalid path id")
		}
	}
	t.Logf("%d versioned operations", len(ids))
}
func TestRouteClosure(t *testing.T) {
	c := setup(t)
	revision := c.app.Store.Revision()
	for _, url := range []string{"/v1/decisions/unexpected", "/v1/alerts/id/ack/extra", "/v1/imports/", "/v1/editions/e2/artifacts/extra", "/v1/editions/e2/locate?url=redacted", "/v1/subscriptions/id/revoke", "/v1/owner/provider-bindings/unknown", "/v1/decisions%2Fextra"} {
		req := httptest.NewRequest("POST", origin+url, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Idempotency-Key", "operation-1")
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, req)
		if w.Code != 404 && w.Code != 422 {
			t.Fatal(url, w.Code)
		}
	}
	var n int
	if c.app.Store.DB.QueryRow("select count(*) from receipt").Scan(&n) != nil || n != 0 || c.app.Store.Revision() != revision {
		t.Fatal("unknown path produced a write")
	}
}

func TestReceiptDoesNotOutliveAudience(t *testing.T) {
	s := setup(t).app
	s.Lab = true
	manager := manage(t, s)
	c := manager.user("reviewer", "observer", true)
	action := M{"run": "s1", "edition": "e2", "rule": "3", "action": "uncertain", "stage": "title", "reason": "wrong setting"}
	send := func(client client, key string) int {
		req := httptest.NewRequest("POST", origin+"/v1/decisions", bytes.NewReader(library.JSON(action)))
		req.Header.Set("Authorization", "Bearer "+client.token)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("If-Match", strings.TrimSpace(string(library.JSON(fmt.Sprint(s.Store.Revision())))))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w.Code
	}
	if n := send(c, "reused-alias"); n != 201 {
		t.Fatal(n)
	}
	manager.call("revoke-client", M{"actor": "lab_observer"}, 200)
	next := manager.call("clients", M{"role": "reviewer", "alias": "observer", "run": "s0", "passages": true}, 201)
	if send(client{s, next["token"].(string)}, "reused-alias") != 403 {
		t.Fatal("old response escaped")
	}
}
func TestOpaqueCursorBoundToReader(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	first, second := a.user("client", "", false), a.user("client", "", false)
	var page struct {
		Token string `json:"next_cursor"`
	}
	raw := first.do("runs/s1/hits?limit=2", "", "")
	if json.Unmarshal(raw.Body.Bytes(), &page) != nil || page.Token == "" || strings.Contains(page.Token, ".") {
		t.Fatal("cursor")
	}
	path := "runs/s1/hits?limit=2&cursor=" + page.Token
	if first.do(path, "", "").Code != 200 || second.do(path, "", "").Code != 422 || first.do(path+"x", "", "").Code != 422 {
		t.Fatal("cursor not scoped")
	}
}
