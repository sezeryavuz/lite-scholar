// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestSnapshotSharingRechecked(t *testing.T) {
	for _, cause := range []string{"sharing removed", "display expired", "withdrawn"} {
		t.Run(cause, func(t *testing.T) {
			app := setup(t).app
			app.Lab = true
			st := app.Store
			a := manage(t, app)
			reviewer := a.user("reviewer", "west", true)
			reader := a.user("client", "", true)
			ballot := M{"run": "s1", "edition": "eb", "rule": "3", "action": "uncertain", "stage": "title", "reason": "synthetic check"}
			reviewer.vote(t, "decisions", ballot, st.Revision(), 201)
			old := reader.do("runs/s1/hits", "", "")
			if old.Code != 200 || old.Header().Get("ETag") == "" {
				t.Fatal("missing original")
			}
			m, e := st.Edition("e2")
			if e != nil {
				t.Fatal(e)
			}
			switch cause {
			case "sharing removed":
				m.Rights.Lab = false
			case "display expired":
				m.Rights.Until = st.Now().Add(-time.Second).Format(time.RFC3339)
			case "withdrawn":
				e = st.Revoke("e2")
			}
			if cause != "withdrawn" {
				_, e = st.DB.Exec("update edition set meta=? where id='e2'", library.JSON(m))
			}
			if e != nil {
				t.Fatal(e)
			}
			rev := st.Revision()
			for _, path := range []string{"runs/s1", "runs/s1/hits", "runs/s1/coverage", "runs/s1/screening", "editions/e2", "editions/eb", "editions/e2/passages", "editions/e2/integrity", "evidence/ev1"} {
				req := httptest.NewRequest("GET", origin+"/v1/"+path, nil)
				req.Header.Set("Authorization", "Bearer "+reviewer.token)
				if path == "runs/s1/hits" {
					req.Header.Set("If-None-Match", old.Header().Get("ETag"))
				}
				w := httptest.NewRecorder()
				app.ServeHTTP(w, req)
				if w.Code != 404 || w.Header().Get("ETag") != "" || bytes.Contains(w.Body.Bytes(), []byte("plot A")) {
					t.Errorf("%s status %d", path, w.Code)
				}
			}
			reviewer.vote(t, "decisions", ballot, rev, 403)
			a.call("clients", M{"role": "client", "run": "s1"}, 403)
			if st.Revision() != rev {
				t.Fatal("write after narrowed rights")
			}
			if cause == "sharing removed" && a.request("GET", "editions/e2", "", nil).Code != 200 {
				t.Fatal("owner access lost")
			}
		})
	}
}

func TestNarrowerRoleDoesNotRevealScreeningNotes(t *testing.T) {
	app := setup(t).app
	app.Lab = true
	a := manage(t, app)
	full := a.user("reviewer", "morning", true)
	vote := M{"run": "s1", "edition": "e2", "rule": "3", "action": "uncertain", "stage": "full text", "reason": "FULL_REVIEW_NOTE"}
	send := func(c client, status int) {
		r := httptest.NewRequest("POST", origin+"/v1/decisions", bytes.NewReader(library.JSON(vote)))
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set("Idempotency-Key", "first-choice")
		r.Header.Set("If-Match", strconv.Quote("15"))
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("replay status %d", w.Code)
		}
	}
	send(full, 201)
	send(full, 201)
	judge := a.user("adjudicator", "limited", false)
	a.call("revoke-client", M{"actor": "lab_morning"}, 200)
	narrow := a.user("reviewer", "morning", false)
	send(narrow, 403)
	for _, c := range []client{judge, narrow} {
		w := c.do("runs/s1/screening", "", "")
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("FULL_REVIEW_NOTE")) || !bytes.Contains(w.Body.Bytes(), []byte("\"items\":[]")) {
			t.Errorf("narrow projection of full-text votes %d", w.Code)
		}
	}
	if w := a.user("adjudicator", "permitted", true).do("runs/s1/screening", "", ""); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("FULL_REVIEW_NOTE")) {
		t.Fatal("authorized adjudication failed")
	}
}

func TestProjectionHasOnlyApprovedFields(t *testing.T) {
	app := setup(t).app
	a := manage(t, app)
	granted := a.user("client", "", true)
	st := app.Store
	const value = "PERSONAL_FIELD"
	r, e := st.Run("s1")
	if e != nil {
		t.Fatal(e)
	}
	r.Recipe = value
	r.Hits[0].Why = "synthetic route " + value
	r.Hits[0].Study = value
	r.Hits[0].Family = value
	r.Hits[0].Votes = map[string]int{value: 1}
	r.Sources[0].Loss = value
	r.Sources[0].Reason = value
	r.Sources[0].Checkpoint = value
	r.Sources[0].NextExpiry = value
	if _, e = st.DB.Exec("update run set content=? where id='s1'", library.JSON(r)); e != nil {
		t.Fatal(e)
	}
	m, e := st.Edition("e2")
	if e != nil {
		t.Fatal(e)
	}
	m.Native = value
	m.Supersedes = value
	m.Work = value
	m.Study = value
	m.Rights.Reviewer = value
	m.Rights.Limits = value
	if _, e = st.DB.Exec("update edition set meta=? where id='e2'", library.JSON(m)); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"runs/s1/hits", "runs/s1/coverage", "editions/e2", "evidence/ev1"} {
		w := granted.do(path, "", "")
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(value)) {
			t.Errorf("unapproved fields in %s", path)
		}
	}
	var hit library.Run
	if json.Unmarshal(granted.do("runs/s1", "", "").Body.Bytes(), &hit) != nil || len(hit.Hits) != len(r.Hits) || hit.Hits[0].Edition != "e2" || hit.Hits[0].Hash == "" || hit.Sources[0].Status == "" {
		t.Fatal("approved fields lost")
	}
}
