// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestConnectedContextResume(t *testing.T) {
	for _, mode := range []string{"item", "recent"} {
		t.Run(mode, func(t *testing.T) {
			e, q, clock := connectedFixture(t, "hn_official")
			root := "701"
			if mode == "recent" {
				root = ""
			}
			seen := map[string]bool{}
			e.Connections.wire = round(func(r *http.Request) (*http.Response, error) {
				path := r.URL.Path
				if seen[path] {
					t.Fatal("repeated successful request", path)
				}
				seen[path] = true
				body := "[702,703,704,705,706,707,708,709,710,711,712,713,714,715,716]"
				if strings.HasSuffix(path, "/701.json") {
					body = `{"id":701,"type":"story","title":"Shade","time":1796893200,"kids":` + body + "}"
				} else if strings.Contains(path, "/item/") {
					id := strings.TrimSuffix(strings.TrimPrefix(path, "/v0/item/"), ".json")
					if mode == "item" {
						body = fmt.Sprintf(`{"id":%s,"type":"comment","parent":701,"time":1796893200}`, id)
					} else {
						body = fmt.Sprintf(`{"id":%s,"type":"story","title":"Shade","time":1796893200}`, id)
					}
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			p := Plan{Mode: "connected", Question: q.ID, Routes: []Query{{Provider: "hn_official", Op: mode, ID: root}}, Pages: 1, ContextItems: 15}
			first, err := e.Discover(t.Context(), p, q)
			if err != nil || first.Complete || first.Context == nil || first.Context.Starts != 12 || len(first.Context.Pending) == 0 || len(seen) != 12 {
				t.Fatal(err, len(seen), first.Sources)
			}
			clock.t = clock.t.Add(6 * time.Second)
			p.Base, p.Resume = first.ID, true
			next, err := e.Discover(t.Context(), p, q)
			n, items := 16, 16
			if mode == "recent" {
				n, items = 13, 12
			}
			if err != nil || next.Context == nil || next.Context.Starts != n || len(next.Context.Pending) > 0 || len(next.Observations) != items || len(seen) != n || mode == "recent" && next.Complete {
				t.Fatal(err, len(seen), len(next.Observations), next.Sources)
			}
		})
	}
}
