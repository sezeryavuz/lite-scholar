package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

type manager struct {
	t      *testing.T
	s      *Server
	cookie *http.Cookie
	csrf   string
}

func manage(t *testing.T, s *Server) manager {
	t.Helper()
	req := httptest.NewRequest("POST", origin+"/v1/session", strings.NewReader(s.Bootstrap))
	req.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var body M
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatal(w.Code)
	}
	return manager{t, s, w.Result().Cookies()[0], body["csrf"].(string)}
}
func (a manager) call(path string, x M, want int) M {
	a.t.Helper()
	r := httptest.NewRequest("POST", origin+"/v1/owner/"+path, bytes.NewReader(library.JSON(x)))
	r.AddCookie(a.cookie)
	r.Header.Set("Origin", origin)
	r.Header.Set("X-CSRF", a.csrf)
	w := httptest.NewRecorder()
	a.s.ServeHTTP(w, r)
	var out M
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		a.t.Fatalf("owner/%s: %d", path, w.Code)
	}
	return out
}
func (a manager) user(role, alias string, passages bool) client {
	body := a.call("clients", M{"role": role, "alias": alias, "run": "s1", "passages": passages}, 201)
	return client{a.s, body["token"].(string)}
}
func (c client) vote(t *testing.T, path string, v M, revision, want int) M {
	t.Helper()
	req := httptest.NewRequest("POST", origin+"/v1/"+path, bytes.NewReader(library.JSON(v)))
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Idempotency-Key", library.ID("action"))
	if revision >= 0 {
		req.Header.Set("If-Match", strconv.Quote(strconv.Itoa(revision)))
	}
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, req)
	var out M
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("%s %d wanted %d", path, w.Code, want)
	}
	return out
}
func TestBlindedDecisionStreams(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	a.call("clients", M{"role": "reviewer", "alias": "north", "run": "s1"}, 403)
	s.Lab = true
	reader := a.user("reader", "viewer", false)
	op := a.user("operator", "ops", false)
	first := a.user("reviewer", "north", true)
	second := a.user("reviewer", "south", true)
	referee := a.user("adjudicator", "judge", true)
	a.call("clients", M{"role": "adjudicator", "alias": "north", "run": "s1"}, 409)
	for _, x := range []struct {
		c    client
		path string
		want int
	}{
		{reader, "editions/e2/passages", 403}, {op, "capacity", 200}, {op, "editions/e2", 403}, {op, "runs/s1", 403},
		{reader, "runs/s1/screening", 403}, {reader, "jobs/fake", 403}, {first, "runs/s1/reviews", 403},
		{second, "runs/s0", 404}, {referee, "owner/providers", 403}, {second, "evidence/ev1", 200},
	} {
		if w := x.c.do(x.path, "", ""); w.Code != x.want {
			t.Error(x.path, w.Code)
		}
	}
	v := M{"run": "s1", "edition": "e2", "rule": "3", "action": "exclude", "reason": "wrong setting", "stage": "title", "note": "PRIVATE_CHOICE"}
	rev := s.Store.Revision
	reader.vote(t, "decisions", v, rev(), 403)
	first.vote(t, "decisions", v, -1, 428)
	first.vote(t, "decisions", v, rev()-1, 412)
	one := first.vote(t, "decisions", v, rev(), 201)
	w := second.do("runs/s1/screening", "", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "PRIVATE_CHOICE") || !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatal("unblinded")
	}
	delete(v, "note")
	v["action"] = "include"
	v["reason"] = "in scope"
	two := second.vote(t, "decisions", v, rev(), 201)
	third := a.user("reviewer", "extra", true)
	third.vote(t, "decisions", v, rev(), 409)
	if body := referee.do("runs/s1/screening", "", "").Body.String(); !strings.Contains(body, "disagreement") || !strings.Contains(body, "PRIVATE_CHOICE") {
		t.Fatal("missing conflict")
	}
	v["resolves"] = []any{two["id"], one["id"]}
	referee.vote(t, "adjudications", v, rev(), 409)
	v["resolves"] = []any{one["id"], two["id"]}
	first.vote(t, "adjudications", v, rev(), 403)
	referee.vote(t, "adjudications", v, rev(), 201)
	referee.vote(t, "adjudications", v, rev(), 409)
	if !strings.Contains(referee.do("runs/s1/screening", "", "").Body.String(), "adjudicated") {
		t.Fatal("unresolved")
	}
	a.call("revoke-client", M{"actor": "lab_north"}, 200)
	if first.do("runs/s1", "", "").Code != 401 {
		t.Fatal("revocation")
	}
	// A change reopens adjudication. Original streams and resolution survive a restore.
	v["prior"] = two["id"]
	v["action"] = "uncertain"
	delete(v, "resolves")
	second.vote(t, "decisions", v, rev(), 201)
	backup := t.TempDir() + "/saved"
	s.Ledger.Close()
	digest, e := s.Store.Backup(backup)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir() + "/new"
	if e = library.Restore(backup, dir, digest, nil); e != nil {
		t.Fatal(e)
	}
	restored, e := library.Open(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer restored.Close()
	for _, id := range []any{one["id"], two["id"]} {
		if ev, e := restored.Event(id.(string)); e != nil || !ev.Blind {
			t.Fatal("missing original")
		}
	}
	queue, e := restored.Screening("s1", "", false)
	if e != nil || len(queue) != 1 || queue[0].State != "disagreement" || queue[0].Resolution != nil {
		t.Fatal("stale resolution", e)
	}
}
func TestBoundedReadAndExpiry(t *testing.T) {
	s := setup(t).app
	a := manage(t, s)
	c := a.user("client", "", true)
	for _, path := range []string{"runs/s1", "runs/s1/coverage", "evidence/ev1", "editions/e2"} {
		w := c.do(path, "", "")
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		for _, needle := range []string{"query.bibliographic", "Does shade reduce", "A. Example ·", `"reviewer"`, `"lineage"`, `"question"`, `"native"`} {
			if strings.Contains(w.Body.String(), needle) {
				t.Fatal(path, needle)
			}
		}
	}
	if w := c.do("runs/s1/hits?limit=101", "", ""); w.Code != 422 {
		t.Fatal(w.Code)
	}
	var page struct {
		Next string `json:"next_cursor,omitempty"`
	}
	json.Unmarshal(c.do("runs/s1/hits?limit=2", "", "").Body.Bytes(), &page)
	if page.Next == "" || c.do("runs/s1/hits?lane=research&cursor="+page.Next, "", "").Code != 422 {
		t.Fatal("filter drift")
	}
	if w := c.do("editions/e2/passages?section=Results", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), library.Hash([]byte(library.Text))) {
		t.Fatal("digest")
	}
	now := s.Store.Now()
	s.Store.Now = func() time.Time { return now.Add(16 * time.Minute) }
	if c.do("runs/s1", "", "").Code != 401 {
		t.Fatal("expired client")
	}
}
func TestTenMinuteHTTP(t *testing.T) {
	if os.Getenv("LITE_LAB") != "1" {
		t.Skip("set LITE_LAB=1 for a ten-minute localhost run")
	}
	s := setup(t).app
	s.Lab = true
	a := manage(t, s)
	users := []client{}
	for i := range 5 {
		users = append(users, a.user("reader", fmt.Sprintf("read%d", i), true))
	}
	users = append(users, a.user("reviewer", "writer", true))
	server := httptest.NewServer(s)
	defer server.Close()
	start := time.Now()
	deadline := start.Add(10 * time.Minute)
	var wg sync.WaitGroup
	read := make([][]time.Duration, 6)
	for idx, c := range users {
		wg.Go(func() {
			prior := ""
			period := time.Second
			if idx == 5 {
				period = 2 * time.Second
			}
			for at := start; at.Before(deadline); at = at.Add(period) {
				time.Sleep(time.Until(at))
				req, _ := http.NewRequest("GET", server.URL+"/v1/runs/s1/hits?lane=research", nil)
				want := 200
				if idx == 5 {
					want = 201
					body := library.JSON(M{"edition": "e2", "stage": "title", "run": "s1", "action": "uncertain", "rule": "3", "prior": prior})
					req, _ = http.NewRequest("POST", server.URL+"/v1/decisions", bytes.NewReader(body))
					req.Header.Set("Idempotency-Key", library.ID("review"))
					req.Header.Set("If-Match", strconv.Quote(strconv.Itoa(s.Store.Revision())))
				}
				req.Host = strings.TrimPrefix(origin, "http://")
				req.Header.Set("Authorization", "Bearer "+c.token)
				then := time.Now()
				res, e := server.Client().Do(req)
				if e != nil {
					t.Error(e)
					return
				}
				b, e := io.ReadAll(res.Body)
				res.Body.Close()
				if e != nil || res.StatusCode != want {
					t.Errorf("session %d %d", idx, res.StatusCode)
					return
				}
				if idx == 5 {
					var v M
					if json.Unmarshal(b, &v) != nil {
						t.Error("malformed")
						return
					}
					prior = v["id"].(string)
				}
				read[idx] = append(read[idx], time.Since(then))
			}
		})
	}
	wg.Wait()
	time.Sleep(time.Until(deadline))
	for _, item := range []struct {
		label string
		d     []time.Duration
		n     int
		limit time.Duration
	}{
		{"snapshot reads", slices.Concat(read[:5]...), 3000, time.Second / 2}, {"blind reviews", read[5], 300, time.Second},
	} {
		d := item.d
		if len(d) != item.n {
			t.Fatalf("completed %d/%d", len(d), item.n)
		}
		slices.Sort(d)
		t.Logf("%s n=%d p50=%v p95=%v max=%v", item.label, len(d), d[len(d)/2-1], d[len(d)*95/100-1], d[len(d)-1])
		if d[len(d)*95/100-1] > item.limit {
			t.Error("latency")
		}
	}
}
