//go:build ignore

// Linux-only disposable rehearsal. Run in a private container network namespace.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const site = "https://library.example.org"

type M = map[string]any

var cmd *exec.Cmd
var csrf, cookie string
var logCapture bytes.Buffer
var canaries [][]byte
var count, egress int
var inbound int
var executable string
var client = &http.Client{Transport: &http.Transport{Proxy: nil, DisableCompression: true}, Timeout: 80 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func call(path string, data any, want int) []byte {
	method := "GET"
	typ := "application/json"
	var b []byte
	if data != nil {
		method = "POST"
		switch v := data.(type) {
		case string:
			b = []byte(v)
		case *bytes.Buffer:
			b = v.Bytes()
			typ = "multipart/form-data; boundary=studyfixture"
		default:
			b = library.JSON(data)
		}
	}
	r, e := http.NewRequest(method, "http://127.0.0.1:8762"+path, bytes.NewReader(b))
	must(e)
	r.Host = "library.example.org"
	r.Header.Set("Origin", site)
	r.Header.Set("Content-Type", typ)
	r.Header.Set("Idempotency-Key", library.ID("test"))
	if csrf != "" {
		r.Header.Set("X-CSRF", csrf)
		r.Header.Set("Cookie", cookie)
	}
	res, e := client.Do(r)
	must(e)
	defer res.Body.Close()
	if res.StatusCode != want {
		panic(fmt.Sprintf("expected %d got %d", want, res.StatusCode))
	}
	if path == "/v1/session" && method == "POST" && res.StatusCode == 200 {
		cookie = "lite=" + res.Cookies()[0].Value
	}
	body, e := io.ReadAll(res.Body)
	must(e)
	checkPrivate(body)
	checkPrivate(library.JSON(res.Header))
	count++
	inbound += len(b)
	egress += len(body)
	return body
}
func obj(b []byte) M { var v M; must(json.Unmarshal(b, &v)); return v }

var ownerSigningKey ed25519.PrivateKey

func start() {
	bootstrap := library.ID("one-time")
	cmd = exec.Command(executable, "serve", "--hosted", "--data", "/data", "--origin", site, "--volume-id", "fixture-volume-1")
	unattended := ownerSigningKey != nil
	if unattended {
		public := ownerSigningKey.Public().(ed25519.PublicKey)
		cmd.Args = append(cmd.Args, "--owner-key", base64.RawURLEncoding.EncodeToString(public))
	} else {
		cmd.Stdin = strings.NewReader(bootstrap)
		_, key, e := ed25519.GenerateKey(nil)
		must(e)
		ownerSigningKey = key
		canaries = append(canaries, key, []byte(base64.RawURLEncoding.EncodeToString(key.Seed())))
	}
	logCapture.Reset()
	cmd.Stdout, cmd.Stderr = &logCapture, &logCapture
	canaries = append(canaries, []byte(bootstrap))
	must(cmd.Start())
	until := time.Now().Add(10 * time.Second)
	for {
		r, _ := http.NewRequest("GET", "http://127.0.0.1:8762/readyz", nil)
		r.Host = "healthcheck.railway.app"
		res, e := client.Do(r)
		if e == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(until) {
			panic("readiness timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	call("/v1/runs/s1/hits", nil, 401)
	if unattended {
		info := obj(call("/v1/info", nil, 200))
		if info["origin"] != site || info["authentication"] != "ed25519" {
			panic("unattended sign-in")
		}
		msg := library.JSON([]string{"LiteScholar owner sign-in v1", site, info["challenge"].(string)})
		bootstrap = base64.RawURLEncoding.EncodeToString(ed25519.Sign(ownerSigningKey, msg))
		canaries = append(canaries, []byte(bootstrap))
	}
	csrf = obj(call("/v1/session", bootstrap, 200))["csrf"].(string)
	if unattended {
		call("/v1/session", bootstrap, 401)
		fmt.Println("Public key startup without stdin and one-use signature verified")
	}
}
func checkPrivate(b []byte) {
	for _, marker := range canaries {
		if bytes.Contains(b, marker) {
			panic("unexpected private value")
		}
	}
}
func finishService() error {
	e := cmd.Wait()
	checkPrivate(logCapture.Bytes())
	return e
}
func checkFiles() {
	must(filepath.Walk("/data", func(path string, f os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		checkPrivate([]byte(path))
		if f.IsDir() {
			return nil
		}
		if !f.Mode().IsRegular() || f.Size() > 32*library.MiB {
			panic("unexpected rehearsal object")
		}
		b, e := os.ReadFile(path)
		if e == nil {
			checkPrivate(b)
		}
		return e
	}))
}
func ephemeral() string {
	show := "/v1/owner/providers"
	bind := "/v1/owner/provider-bindings"
	before := obj(call(show, nil, 200))["ledger"].(M)["used"]
	handle := ""
	for _, source := range []string{"openalex", "crossref_polite"} {
		value := "fixture-" + library.ID("private")
		canaries = append(canaries, []byte(value))
		if source == "crossref_polite" {
			value += "@example.invalid"
		}
		add := obj(call(bind, M{"provider": source, "value": value, "handle": handle, "operation": library.ID("op")}, 200))
		if add["configured"] != true {
			panic("binding failed")
		}
		handle = add["handle"].(string)
		call("/v1/owner/provider-test", M{"provider": source, "handle": handle, "operation": library.ID("op")}, 200)
	}
	after := obj(call(show, nil, 200))["ledger"].(M)["used"]
	if library.Digest(before) != library.Digest(after) {
		panic("unexpected request during preview")
	}
	return handle
}
func sample(pid int) float64 {
	data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			v, _ := strconv.Atoi(strings.Fields(line)[1])
			return float64(v) * 1024
		}
	}
	return 0
}

// Use the actual parser and ledger against authored metadata. Trailing
// JSON whitespace controls decoded size without inventing a new schema.
type payload struct{ size, sent, received, starts int }

func (p *payload) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() != "api.crossref.org" {
		panic("unexpected synthetic destination")
	}
	resp, e := (provider.Fixture{}).RoundTrip(r)
	must(e)
	b, e := io.ReadAll(resp.Body)
	must(e)
	resp.Body.Close()
	if len(b) > p.size {
		panic("unexpected fixture size")
	}
	b = append(b, bytes.Repeat([]byte(" "), p.size-len(b))...)
	resp.ContentLength = int64(len(b))
	resp.Body = io.NopCloser(bytes.NewReader(b))
	p.sent += len(r.URL.RequestURI()) + len(r.URL.Host)
	p.received += len(b)
	p.starts++
	return resp, nil
}

func fresh() {
	marker, e := os.ReadFile("/data/.volume-id")
	must(e)
	files, e := os.ReadDir("/data")
	must(e)
	if strings.TrimSpace(string(marker)) != "fixture-volume-1" || len(files) != 1 {
		panic("new disposable mount required")
	}
}

func pressure() {
	fresh()
	tick := time.Now().UTC().Add(-10 * time.Minute)
	// Keep the entire synthetic day on one side of midnight.
	if tick.Hour() == 23 && tick.Minute() >= 50 {
		tick = tick.Truncate(24 * time.Hour).Add(12 * time.Hour)
	}
	now := func() time.Time { return tick }
	wait := func(ctx context.Context, d time.Duration) error { tick = tick.Add(max(d, 0)); return ctx.Err() }
	s, e := library.Open("/data", true)
	must(e)
	defer s.Close()
	s.Now = now
	l, e := policy.Open(s.Root, now)
	must(e)
	defer l.Close()
	_, e = s.Example()
	must(e)
	ctx := context.Background()
	for _, sc := range []provider.Scenario{
		{Sources: []string{"pmc_id", "pmc"}, Copy: true},
		{Sources: []string{"pmc_id", "pmc_cloud"}, CloudCopy: true},
	} {
		q, e := s.Save(library.Question{Original: "Synthetic canopy temperature", Query: "shade", Language: "en", Sources: sc.Sources})
		must(e)
		snap, e := sc.Discover(ctx, s, l, q, now, wait)
		must(e)
		if !snap.Complete {
			for _, c := range snap.Sources {
				fmt.Println(c.Source, c.Status, c.Reason)
			}
			panic("fixture file retrieval")
		}
	}
	t, e := provider.Translate(provider.Query{Provider: "crossref", Op: "resolve", ID: "10.0000/plot-a"})
	must(e)
	transport := &payload{}
	broker := provider.Broker{Ledger: l, Now: now, Wait: wait, Transport: transport, Authorize: func(g provider.Grant, x provider.Template, r *http.Request) bool {
		return g.Actor == "exercise" && g.Library == s.Library && g.Project == "synthetic" && g.Plan == library.Digest(t) && g.Plan == library.Digest(x)
	}}
	start := func(manual bool) provider.Grant {
		return provider.Grant{Actor: "exercise", Library: s.Library, Project: "synthetic", Run: library.ID("day"), Generation: "anonymous", Start: now(), Expiry: now().Add(time.Minute), Plan: library.Digest(t), Limits: policy.Default(), Manual: manual}
	}
	for _, manual := range []bool{false, true} {
		v, e := l.Status()
		must(e)
		calls, total := v.Automatic, v.AutomaticBytes
		if manual {
			calls, total = v.Remaining.Daily, v.Remaining.DailyBytes
		}
		if calls < 2 || total < t.MaxBytes {
			panic("unexpected headroom")
		}
		var g provider.Grant
		for i := 0; i < calls; i++ {
			if i%t.Cap == 0 {
				g = start(manual)
			}
			transport.size = t.MaxBytes
			if left := calls - i - 1; left > 0 {
				transport.size = (total - t.MaxBytes) / left
			}
			out := broker.Call(ctx, g, t)
			if out.Coverage.Status != "ok" || out.Coverage.Bytes != transport.size {
				panic("metadata accounting: " + out.Coverage.Status + " " + out.Coverage.Reason)
			}
			total -= transport.size
		}
		if total != 0 {
			panic("byte conservation")
		}
		denied := broker.Call(ctx, start(manual), t)
		if denied.Coverage.Attempts != 0 || denied.Coverage.Status != "partial" {
			panic("unbudgeted start")
		}
	}
	v, e := l.Status()
	must(e)
	u := v.Used
	if u.Files != 2 || u.Attempts != 144 || u.Auto != 96 || u.Bytes != 36*library.MiB || u.AutoBytes != 24*library.MiB {
		panic("installation accounting")
	}
	_, e = l.Reserve(policy.Request{Run: "extra", Host: "example.org", Route: "file", Start: now(), Max: policy.Default(), RouteCap: 1, Bytes: 1, Interval: time.Second, Manual: true, File: true, Confirmed: true, Free: true})
	if e == nil || e.Error() != "file limit" {
		panic("third transfer")
	}
	fmt.Printf("busy admission: %d starts %d metadata bytes, automated %d starts %d bytes, %d files %d bytes. Padded route request targets %d bytes over %d starts.\n", u.Attempts, u.Bytes, u.Auto, u.AutoBytes, u.Files, u.FileBytes, transport.sent, transport.starts)
	must(s.Check())
}

func groupValue(name string) float64 {
	b, e := os.ReadFile("/sys/fs/cgroup/" + name)
	if e != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if name == "cpu.stat" && !strings.HasPrefix(line, "usage_usec ") {
			continue
		}
		v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, "usage_usec ")), 64)
		return v
	}
	return 0
}

type usage struct {
	rss, helper, cgroup          float64
	live, temporary, diagnostics int64
}

func inspect(pid int) usage {
	u := usage{rss: sample(pid), cgroup: groupValue("memory.current")}
	// The fixture namespace contains just the driver, one child and possibly
	// its PDF reader. Count only the child and its own children as the service.
	tasks, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))
	seen := map[int]bool{}
	for _, name := range tasks {
		b, _ := os.ReadFile(name)
		for _, id := range strings.Fields(string(b)) {
			child, _ := strconv.Atoi(id)
			if !seen[child] {
				u.helper += sample(child)
				seen[child] = true
			}
		}
	}
	u.rss += u.helper
	_ = filepath.Walk("/data", func(path string, info os.FileInfo, e error) error {
		if e != nil || !info.Mode().IsRegular() {
			return nil
		}
		size := info.Sys().(*syscall.Stat_t).Blocks * 512
		switch {
		case strings.Contains(path, "/diagnostics/"):
			u.diagnostics += size
		case strings.Contains(path, "/staging/") || strings.HasSuffix(path, "-journal"):
			u.temporary += size
		default:
			u.live += size
		}
		return nil
	})
	return u
}

func measure(child *exec.Cmd, label string, action func()) {
	begin := time.Now()
	cpu := groupValue("cpu.stat")
	pid := os.Getpid()
	if child != nil {
		pid = child.Process.Pid
	}
	initial := inspect(pid)
	previous, at := initial, begin
	peak := initial
	var count int
	var rss, ram, disk float64
	sample := func(next usage, stamp time.Time) {
		elapsed := stamp.Sub(at).Seconds()
		rss += previous.rss * elapsed
		ram += previous.cgroup * elapsed
		disk += float64(previous.live+previous.temporary+previous.diagnostics) * elapsed
		previous, at = next, stamp
		count++
		peak.rss = max(peak.rss, next.rss)
		peak.helper = max(peak.helper, next.helper)
		peak.cgroup = max(peak.cgroup, next.cgroup)
		peak.live = max(peak.live, next.live)
		peak.temporary = max(peak.temporary, next.temporary)
		peak.diagnostics = max(peak.diagnostics, next.diagnostics)
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		clock := time.NewTicker(10 * time.Millisecond)
		defer clock.Stop()
		for {
			select {
			case <-done:
				return
			case <-clock.C:
				sample(inspect(pid), time.Now())
			}
		}
	}()
	action()
	close(done)
	<-stopped
	last := inspect(pid)
	sample(last, time.Now())
	elapsed := at.Sub(begin).Seconds()
	seconds := (groupValue("cpu.stat") - cpu) / 1e6
	var processSeconds float64
	var processPeak int64
	if child != nil {
		processSeconds = (child.ProcessState.UserTime() + child.ProcessState.SystemTime()).Seconds()
		processPeak = child.ProcessState.SysUsage().(*syscall.Rusage).Maxrss * 1024
	} else {
		// For the stopped operator phase the sampler itself runs the drill.
		var stats syscall.Rusage
		must(syscall.Getrusage(syscall.RUSAGE_SELF, &stats))
		processSeconds = float64(stats.Utime.Sec+stats.Stime.Sec) + float64(stats.Utime.Usec+stats.Stime.Usec)/1e6
		processPeak = stats.Maxrss * 1024
	}
	fmt.Printf("phase %s time %.4fs samples %d cgroup CPU %.5fs mean %.5f vCPU process lifetime CPU %.5fs\n", label, elapsed, count, seconds, seconds/elapsed, processSeconds)
	if child == nil {
		fmt.Printf("operator RSS: mean %.0f peak %.0f CLI peak %.0f driver lifetime high water %d\n", rss/elapsed, peak.rss, peak.helper, processPeak)
	} else {
		fmt.Printf("service RSS: mean %.0f peak %.0f helper peak %.0f largest process high water %d\n", rss/elapsed, peak.rss, peak.helper, processPeak)
	}
	fmt.Printf("cgroup bytes: mean %.0f sampled peak %.0f kernel peak %.0f\n", ram/elapsed, peak.cgroup, groupValue("memory.peak"))
	fmt.Printf("allocated bytes: mean %.0f initial %d end %d max saved %d max transient %d max diagnostics %d\n", disk/elapsed, initial.live, last.live, peak.live, peak.temporary, peak.diagnostics)
	if groupValue("memory.peak") > 1024*library.MiB || peak.rss > 1024*library.MiB || peak.helper > 512*library.MiB || peak.cgroup > 1024*library.MiB || peak.live > 1024*library.MiB || peak.diagnostics > 10*library.MiB {
		panic("resource ceiling")
	}
}

func main() {
	if os.Getenv("PORT") != "8762" || os.Geteuid() == 0 || len(os.Args) != 2 {
		panic("use the dedicated disposable hosted container")
	}
	if value := groupValue("memory.max"); value <= 0 || value > 1024*library.MiB {
		panic("missing memory limit")
	}
	mounts, e := os.ReadFile("/proc/self/mountinfo")
	must(e)
	if !bytes.Contains(mounts, []byte(" /data rw")) {
		panic("missing writable data mount")
	}
	nets, e := net.Interfaces()
	must(e)
	loopback := false
	for _, device := range nets {
		if device.Flags&net.FlagUp == 0 {
			continue
		}
		if device.Flags&net.FlagLoopback == 0 {
			panic("use network none")
		}
		loopback = true
	}
	routes, e := os.ReadFile("/proc/net/route")
	must(e)
	if !loopback || len(strings.Split(strings.TrimSpace(string(routes)), "\n")) != 1 {
		panic("loopback-only route table required")
	}
	syscall.Umask(0077)
	executable = filepath.Join(filepath.Dir(os.Args[0]), "lite-scholar")
	busy := os.Args[1] == "busy"
	fresh()
	switch os.Args[1] {
	case "pressure":
		pressure()
		return
	case "busy":
		side := exec.Command(os.Args[0], "pressure")
		side.Stdout, side.Stderr = os.Stdout, os.Stderr
		must(side.Start())
		measure(side, "synthetic-day", func() { must(side.Wait()) })
	case "ordinary":
		init := exec.Command(executable, "example", "--hosted", "--init-hosted", "--data", "/data", "--origin", site, "--volume-id", "fixture-volume-1")
		init.Stderr = os.Stderr
		gold, e := init.Output()
		must(e)
		if library.Hash(gold) != "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14" {
			panic("unexpected example")
		}
	default:
		panic("unknown rehearsal")
	}
	setup := time.Now()
	start()
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = finishService()
		}
	}()
	fmt.Printf("startup to authenticated response %s\n", time.Since(setup))
	if msg, e := exec.Command(executable, "check", "--data", "/data").CombinedOutput(); e == nil || !bytes.Contains(msg, []byte("library in use")) {
		panic("writer lock")
	}
	for _, test := range []struct {
		host, path string
		status     int
	}{
		{"healthcheck.railway.app", "/healthz", 403},
		{"healthcheck.railway.app", "/v1/session", 403},
		{"invalid.example.org", "/readyz", 403},
		{"library.example.org", "/healthz", 200},
	} {
		r, e := http.NewRequest("GET", "http://127.0.0.1:8762"+test.path, nil)
		must(e)
		r.Host = test.host
		res, e := client.Do(r)
		must(e)
		_, e = io.Copy(io.Discard, res.Body)
		must(e)
		res.Body.Close()
		if res.StatusCode != test.status {
			panic("host policy")
		}
	}
	settings := obj(call("/v1/owner/providers", nil, 200))
	if settings["persistence"] != "disabled" || settings["history_available"] != true || settings["operations_available"] != true {
		panic("settings")
	}
	time.Sleep(time.Second)
	idle := sample(cmd.Process.Pid)
	if idle == 0 || idle > 120*library.MiB {
		panic("idle ceiling")
	}
	fmt.Printf("idle service %.0f bytes\n", idle)
	var id, digest string
	var cut time.Time
	measure(cmd, os.Args[1], func() {
		for i := 0; i < 10; i++ {
			call("/v1/runs/s1/hits", nil, 200)
			call("/v1/editions/e2/passages?section=Results", nil, 200)
			call("/v1/evidence/ev1", nil, 200)
		}
		rev := obj(call("/v1/session", nil, 200))["revision"]
		preview := obj(call("/v1/exports", M{"run": "s1", "revision": rev, "audience": "local"}, 200))
		id = "/v1/exports/" + preview["id"].(string)
		digest = library.Hash(call(id+"/confirm", M{"digest": preview["digest"]}, 200))
		if digest != preview["digest"] || digest != "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14" {
			panic("digest mismatch")
		}
		if busy {
			for range 30 {
				if library.Hash(call(id, nil, 200)) != digest {
					panic("repeat drift")
				}
			}
			var data bytes.Buffer
			w := multipart.NewWriter(&data)
			must(w.SetBoundary("studyfixture"))
			pdf, e := os.ReadFile(filepath.Join(filepath.Dir(os.Args[0]), "table.pdf"))
			must(e)
			meta := M{"title": "Table fixture", "format": "pdf", "version": "2", "rights": library.ExampleRights()}
			must(w.WriteField("metadata", string(library.JSON(meta))))
			f, e := w.CreateFormFile("file", "test.pdf")
			must(e)
			_, e = f.Write(pdf)
			must(e)
			must(w.Close())
			ed := obj(call("/v1/imports", &data, 201))["edition"].(string)
			for range 5 {
				call("/v1/editions/"+ed+"/page?number=4", nil, 200)
			}
		}

		time.Sleep(time.Second)
		cut = time.Now()
		client.CloseIdleConnections()
		must(cmd.Process.Signal(syscall.SIGTERM))
		must(finishService())
	})
	fmt.Printf("client calls %d request body bytes %d response body bytes %d\n", count, inbound, egress)
	for _, abrupt := range []bool{false, true} {
		if abrupt {
			cut = time.Now()
			must(cmd.Process.Kill())
			if finishService() == nil {
				panic("expected interruption")
			}
		}
		start()
		retry := library.Hash(call(id, nil, 200))
		if retry != digest {
			panic("restart drift")
		}
		fmt.Printf("replacement abrupt=%t downtime since restart request %s to verified digest %s\n", abrupt, time.Since(cut), retry)
	}
	handle := ephemeral()
	if library.Hash(call(id, nil, 200)) != digest {
		panic("binding affected export")
	}
	// The marker is exclusively owned by this newly created disposable
	// mount. Simulate losing it while the library remains open.
	marker := []byte("fixture-volume-1")
	must(os.WriteFile("/data/.volume-id", []byte("different-fixture"), 0600))
	call("/readyz", nil, 503)
	call("/v1/runs/s1/hits", nil, 503)
	call("/healthz", nil, 200)
	must(os.WriteFile("/data/.volume-id", marker, 0600))
	call("/readyz", nil, 503)
	must(cmd.Process.Signal(syscall.SIGTERM))
	must(finishService())
	start()
	if library.Hash(call(id, nil, 200)) != digest {
		panic("volume recovery drift")
	}
	end := obj(call("/v1/owner/providers", nil, 200))
	if end["binding"].(M)["configured"] != false || end["persistence"] != "disabled" {
		panic("unexpected restored binding")
	}
	call("/v1/owner/provider-test", M{"provider": "crossref_polite", "handle": handle, "operation": library.ID("op")}, 403)
	fmt.Println("runtime mount change blocked readiness and data access, restart verified the original export")
	must(cmd.Process.Signal(syscall.SIGTERM))
	must(finishService())
	checkFiles()
	fmt.Println("session-only rotation and two previews used zero attempts, prior handle denied, output and volume checked")
	measure(nil, "stopped-operator", func() { stoppedRecovery(digest) })
}
