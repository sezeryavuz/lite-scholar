// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// Serve a generated response via a single-use handle. Neither the discovery
// URL nor its headers are ever transmitted, even to the loopback peer.
type localTrace struct {
	pending      sync.Map
	count, bytes atomic.Int64
	delay        time.Duration
}

func (tr *localTrace) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	value, ok := tr.pending.LoadAndDelete(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	res := value.(*http.Response)
	defer res.Body.Close()
	tr.count.Add(1)
	if wait(r.Context(), tr.delay) != nil {
		return
	}
	for key, values := range res.Header {
		w.Header()[key] = values
	}
	w.WriteHeader(res.StatusCode)
	n, _ := io.Copy(w, res.Body)
	tr.bytes.Add(n)
}

func (tr *localTrace) attach(t *testing.T, sc *Scenario) func() {
	t.Helper()
	srv := httptest.NewServer(tr)
	addr := srv.Listener.Addr().(*net.TCPAddr)
	if !addr.IP.IsLoopback() {
		srv.Close()
		t.Fatal("non-loopback fixture")
	}
	transport := &http.Transport{
		DisableCompression: true,
		DialContext: func(ctx context.Context, network, host string) (net.Conn, error) {
			if host != addr.String() || network != "tcp" {
				return nil, errors.New("foreign destination")
			}
			return (&net.Dialer{}).DialContext(ctx, network, addr.String())
		},
	}
	sc.wrapFixture = func(f Fixture) http.RoundTripper {
		return round(func(r *http.Request) (*http.Response, error) {
			req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, srv.URL+"/"+library.ID("frame"), nil)
			if err != nil {
				return nil, err
			}
			response, err := f.RoundTrip(r)
			if err != nil {
				return nil, err
			}
			tr.pending.Store(req.URL.Path, response)
			defer func() {
				if leftover, ok := tr.pending.LoadAndDelete(req.URL.Path); ok {
					leftover.(*http.Response).Body.Close()
				}
			}()
			return transport.RoundTrip(req)
		})
	}
	return func() { transport.CloseIdleConnections(); srv.Close() }
}

type clockSample struct {
	first, snapshot, final time.Duration
	usage                  policy.Usage
	hits, throttles        int
}

func clockCase(t *testing.T, sc Scenario, fault bool, delay time.Duration) clockSample {
	t.Helper()
	started := time.Now()
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return base.Add(time.Since(started)) }
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	st, err := library.Open(root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Now = now
	l, err := policy.Open(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	q, err := st.Save(library.Question{Original: "synthetic study", Query: "shade", Language: "en", Sources: sc.Sources})
	if err != nil {
		t.Fatal(err)
	}
	tr := &localTrace{delay: delay}
	closePeer := tr.attach(t, &sc)
	start := now()
	run, err := sc.Discover(t.Context(), st, l, q, now, wait)
	end := now()
	closePeer()
	if err != nil || run.Complete == fault || len(run.Hits) == 0 || fault && run.Status != "partial" {
		t.Fatalf("fixture state: %v complete=%t status=%s hits=%d", err, run.Complete, run.Status, len(run.Hits))
	}
	var earliest, last time.Time
	throttles := 0
	for _, page := range run.Sources {
		if page.Attempts == 0 {
			continue
		}
		finish, err := time.Parse(time.RFC3339Nano, page.Finished)
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("LITE_TRACE_CLOCK") == "1" {
			began, err := time.Parse(time.RFC3339Nano, page.Started)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s %s page=%d entered=%v finished=%v status=%d attempts=%d bytes=%d", page.Source, page.Operation, page.Page, began.Sub(start), finish.Sub(start), page.HTTP, page.Attempts, page.Bytes)
		}
		if page.HTTP == http.StatusOK && (earliest.IsZero() || finish.Before(earliest)) {
			earliest = finish
		}
		if finish.After(last) {
			last = finish
		}
		if page.HTTP == http.StatusTooManyRequests {
			throttles++
		}
	}
	if earliest.IsZero() || fault != (throttles > 0) || earliest.Sub(start) < delay || last.Sub(start) > time.Minute || end.Sub(last) > 2*time.Second || end.Before(last) {
		t.Fatalf("first=%v last=%v final=%v throttles=%d", earliest.Sub(start), last.Sub(start), end.Sub(last), throttles)
	}
	snapshot, err := l.Status()
	u := snapshot.Used
	if err != nil || u.Attempts > 48 || u.Bytes > 12*library.MiB || u.Files > 2 || int(tr.count.Load()) != u.Attempts+u.Files || int(tr.bytes.Load()) != u.Bytes+u.FileBytes {
		t.Fatalf("ledger=%+v response count=%d bytes=%d err=%v", u, tr.count.Load(), tr.bytes.Load(), err)
	}
	t.Logf("first=%v snapshot=%v final=%v metadata=%d bytes=%d files=%d file_bytes=%d throttles=%d hits=%d", earliest.Sub(start), end.Sub(start), end.Sub(last), u.Attempts, u.Bytes, u.Files, u.FileBytes, throttles, len(run.Hits))
	return clockSample{earliest.Sub(start), end.Sub(start), end.Sub(last), u, len(run.Hits), throttles}
}

func TestLoopbackAccounting(t *testing.T) {
	for _, fault := range []bool{false, true} {
		sc := Scenario{Sources: []string{"nasa", "mit"}}
		if fault {
			sc.Offline = []string{"mit"}
		}
		clockCase(t, sc, fault, 10*time.Millisecond)
	}
}

func TestTimedLoopback(t *testing.T) {
	if os.Getenv("LITE_LOOPBACK") != "1" {
		t.Skip("set LITE_LOOPBACK=1 for 30 paced loopback trials and three faults")
	}
	var first, snapshot, final []time.Duration
	sc := Scenario{Sources: []string{"openalex", "crossref", "hn_search", "hn_official", "mit", "trt", "nasa", "datacite", "pmc_cloud", "pmc_id", "pmc"}, TwoPages: true, Copy: true, Bilingual: true}
	const delay = 200 * time.Millisecond
	for i := range 30 {
		t.Run(fmt.Sprintf("healthy-%02d", i+1), func(t *testing.T) {
			sample := clockCase(t, sc, false, delay)
			if sample.usage.Files != 1 || sample.usage.Attempts != 20 || sample.usage.Bytes < 96*1024 || sample.hits != 111 {
				t.Fatal("insufficient coverage")
			}
			first = append(first, sample.first)
			snapshot = append(snapshot, sample.snapshot)
			final = append(final, sample.final)
		})
	}
	for _, test := range []struct {
		name            string
		gap             string
		outages         []string
		hits, throttles int
	}{
		{"interrupted-page", "crossref", nil, 110, 1},
		{"community-interruption", "", []string{"hn_search", "hn_official"}, 57, 2},
		{"mixed-interruption", "", []string{"openalex", "trt", "pmc_cloud"}, 109, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			broken := sc
			broken.PageGap = test.gap
			broken.Offline = test.outages
			sample := clockCase(t, broken, true, delay)
			if sample.hits != test.hits || sample.throttles != test.throttles {
				t.Error("unexpected gap or lost results")
			}
		})
	}
	if t.Failed() || len(first) != 30 {
		return
	}
	for _, metric := range []struct {
		name   string
		d      []time.Duration
		target time.Duration
	}{
		{"first", first, 3 * time.Second}, {"snapshot", snapshot, 30 * time.Second}, {"final", final, 2 * time.Second},
	} {
		slices.Sort(metric.d)
		t.Logf("%s p50=%v p95=%v max=%v", metric.name, metric.d[14], metric.d[28], metric.d[29])
		if metric.d[28] > metric.target {
			t.Error(metric.name, "over target")
		}
	}
}
