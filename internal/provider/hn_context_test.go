// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHNWideThread(t *testing.T) {
	b, c, g := harness(t)
	kids := []int{}
	for id := 702; id <= 741; id++ {
		kids = append(kids, id)
	}
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/701.json") {
			return Fixture{}.RoundTrip(r)
		}
		raw := fmt.Sprintf(`{"id":701,"type":"story","title":"Shade","time":1796893200,"kids":%s}`, library.JSON(kids))
		return &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	x := b.Context(t.Context(), g, Thread{Pending: []Node{{ID: "701"}}}, false, "")
	if len(x.Visited) != 12 {
		t.Fatal("first", len(x.Visited))
	}
	c.t = c.t.Add(6 * time.Second)
	g.Start = c.t
	g.Expiry = c.t.Add(time.Minute)
	g.Run = "wide"
	first := library.Digest(x)
	next := b.Context(t.Context(), g, x, false, "")
	if library.Digest(x) != first {
		t.Fatal("mutated prior thread")
	}
	x = next
	if len(x.Pending) != 0 || len(x.Excluded) != 25 || len(x.Coverage.Frontier) != 25 || x.Starts != 16 || x.Excluded[0] != "717" {
		t.Error("unreported limit", x.Starts, len(x.Excluded))
	}
	c.t = c.t.Add(time.Minute)
	g.Start = c.t
	g.Expiry = c.t.Add(time.Minute)
	g.Run = "third"
	if again := b.Context(t.Context(), g, x, false, ""); again.Coverage.Attempts != 0 || len(again.Visited) != 16 || again.Coverage.Status != "partial" {
		t.Error("second resume crossed structural budget")
	}
	if len(x.Visited) != 16 || x.Coverage.Attempts != 4 || x.Coverage.Status != "partial" {
		t.Error("structural ceiling", len(x.Visited), x.Coverage.Attempts, x.Coverage.Status)
	}
}
func TestHNContextContradiction(t *testing.T) {
	for _, reply := range []string{
		`{"id":702,"parent":900,"time":1796894100,"type":"comment","kids":[901]}`,
		`{"id":702,"time":1796894100,"title":"Unrelated","type":"story","kids":[901]}`,
	} {
		b, _, g := harness(t)
		count := 0
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			count++
			body := `{"id":701,"type":"story","title":"Shade","time":1796893200,"kids":[702]}`
			if strings.HasSuffix(r.URL.Path, "/702.json") {
				body = reply
			} else if count != 1 {
				t.Error("unauthorized branch")
			}
			return &http.Response{StatusCode: 200, Request: r, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		x := b.Context(t.Context(), g, Thread{Pending: []Node{{ID: "701"}}}, false, "")
		if count != 2 || len(x.Items) != 1 || x.Coverage.Status != "partial" || len(x.Excluded) != 1 || x.Excluded[0] != "702" || len(x.Pending) > 0 {
			t.Error("unverified parent", x.Coverage.Status)
		}
	}
}
func TestHNContextBoundaryRetry(t *testing.T) {
	for _, code := range []int{404, 429, 500} {
		b, _, g := harness(t)
		starts := 0
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			starts++
			return (Fixture{Failures: map[string]int{r.URL.Hostname(): code}}).RoundTrip(r)
		})
		x := b.Context(t.Context(), g, Thread{Starts: 15, Pending: []Node{{ID: "701"}}}, false, "")
		if x.Starts != 16 || x.Coverage.Attempts != 1 || starts != 1 || x.Coverage.Status != "partial" || len(x.Pending) != 0 || len(x.Excluded) != 1 || x.Excluded[0] != "701" {
			t.Error("retry beyond remaining slot", code, x.Starts, x.Coverage.Attempts, starts)
		}
	}
}

func TestHNContextDepth(t *testing.T) {
	b, _, g := harness(t)
	id := 700
	b.Transport = round(func(r *http.Request) (*http.Response, error) {
		id++
		if !strings.HasSuffix(r.URL.Path, fmt.Sprintf("/%d.json", id)) {
			t.Fatal("unexpected branch")
		}
		body := fmt.Sprintf(`{"id":%d,"parent":%d,"time":1796894100,"type":"comment","kids":[%d]}`, id, id-1, id+1)
		if id == 701 {
			body = `{"id":701,"type":"story","title":"Shade","time":1796893200,"kids":[702]}`
		}
		return &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	x := b.Context(t.Context(), g, Thread{Pending: []Node{{ID: "701"}}}, false, "")
	if id != 705 || len(x.Items) != 5 || len(x.Excluded) != 1 || x.Excluded[0] != "706" || len(x.Pending) != 0 || x.Coverage.Status != "partial" {
		t.Fatal("depth four", id)
	}
}
