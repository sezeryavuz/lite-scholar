// SPDX-License-Identifier: Apache-2.0
package server

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadinessAndVolumeLoss(t *testing.T) {
	c := setup(t)
	request := func(path string, want int) {
		t.Helper()
		req := httptest.NewRequest("GET", origin+path, nil)
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(path, w.Code, want)
		}
	}
	request("/readyz", 200)
	request("/healthz", 200)
	c.app.VolumeOK = func() bool { return false }
	request("/healthz", 200)
	request("/readyz", 503)
	request("/", 503)
	if w := c.do("searches", "", ""); w.Code != 503 {
		t.Fatal("data accessible")
	}
	c.app.VolumeOK = func() bool { return true }
	request("/readyz", 200)
	if _, e := c.app.Store.DB.Exec("update config set v='other' where k='library'"); e != nil {
		t.Fatal(e)
	}
	request("/readyz", 503)
	if _, e := c.app.Store.DB.Exec("update config set v=? where k='library'", c.app.Store.Library); e != nil {
		t.Fatal(e)
	}
	request("/readyz", 200)
	c.app.Ledger.Close()
	request("/readyz", 503)
	request("/healthz", 200)
}

// Delayed body completion must not confer authority if the volume is lost.
func TestBootstrapLosesVolume(t *testing.T) {
	s := setup(t).app
	var absent atomic.Bool
	s.VolumeOK = func() bool { return !absent.Load() }
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	req := httptest.NewRequest("POST", origin+"/v1/session", r)
	req.Header.Set("Origin", origin)
	code := s.Bootstrap
	out := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); s.ServeHTTP(out, req) }()
	if _, err := io.Copy(w, strings.NewReader(code)); err != nil {
		t.Fatal(err)
	}
	absent.Store(true)
	w.Close()
	<-done
	if out.Code != 401 || s.Bootstrap != code || out.Header().Get("Set-Cookie") != "" {
		t.Fatal("login admitted on lost mount")
	}
}
func TestReadinessHonorsCancellationAndClock(t *testing.T) {
	s := setup(t).app
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if s.Store.Ready(ctx) || s.Ledger.Ready(ctx) {
		t.Fatal("ignored cancelled check")
	}
	now := s.Ledger.Now()
	s.Ledger.Now = func() time.Time { return now.Add(-time.Hour) }
	if s.Ledger.Ready(t.Context()) {
		t.Fatal("clock rollback unreported")
	}
	s.Ledger.Now = func() time.Time { return now }
	if !s.Ledger.Ready(t.Context()) {
		t.Fatal("unexpected write during readiness check")
	}
}
