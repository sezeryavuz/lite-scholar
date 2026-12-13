//go:build ignore

// Linux-only disposable rehearsal. Run in a private container network namespace.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"io"
	"math"
	"mime/multipart"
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
var count, egress int
var peak, idle, mem, n, cgroupPeak float64
var executable string
var client = &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 80 * time.Second}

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
	count++
	egress += len(body)
	return body
}
func obj(b []byte) M { var v M; must(json.Unmarshal(b, &v)); return v }
func start() {
	bootstrap := library.ID("one-time")
	cmd = exec.Command(executable, "serve", "--hosted", "--data", "/data", "--origin", site, "--volume-id", "fixture-volume-1")
	cmd.Stdin = strings.NewReader(bootstrap)
	cmd.Stderr = os.Stderr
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
	csrf = obj(call("/v1/session", bootstrap, 200))["csrf"].(string)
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
func group() float64 {
	b, _ := os.ReadFile("/sys/fs/cgroup/memory.current")
	v, _ := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	return v
}
func main() {
	if os.Getenv("PORT") != "8762" {
		panic("use disposable hosted fixture")
	}
	executable = filepath.Join(filepath.Dir(os.Args[0]), "lite-scholar")
	start()
	call("/v1/owner/providers", nil, 200)
	time.Sleep(time.Second)
	pid := cmd.Process.Pid
	idle = sample(pid)
	started := time.Now()
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		clock := time.NewTicker(100 * time.Millisecond)
		defer clock.Stop()
		for {
			select {
			case <-done:
				return
			case <-clock.C:
				m := sample(pid)
				peak = math.Max(m, peak)
				mem += m
				n++
				cgroupPeak = math.Max(cgroupPeak, group())
			}
		}
	}()
	for i := 0; i < 10; i++ {
		call("/v1/runs/s1/hits", nil, 200)
		call("/v1/editions/e2/passages?section=Results", nil, 200)
		call("/v1/evidence/ev1", nil, 200)
	}
	rev := obj(call("/v1/session", nil, 200))["revision"]
	preview := obj(call("/v1/exports", M{"run": "s1", "revision": rev, "audience": "local"}, 200))
	id := "/v1/exports/" + preview["id"].(string)
	digest := library.Hash(call(id+"/confirm", M{"digest": preview["digest"]}, 200))
	if digest != preview["digest"] {
		panic("digest mismatch")
	}
	if len(os.Args) > 1 {
		var data bytes.Buffer
		w := multipart.NewWriter(&data)
		must(w.SetBoundary("studyfixture"))
		pdf, e := os.ReadFile(os.Args[1])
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
	close(done)
	<-stopped
	cut := time.Now()
	must(cmd.Process.Signal(syscall.SIGTERM))
	must(cmd.Wait())
	elapsed := time.Since(started)
	cpu := (cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()).Seconds()
	fmt.Printf("calls %d body bytes %d idle %.0f mean %.0f peak %.0f cgroup peak %.0f CPU %.4f elapsed %.3f\n", count, egress, idle, mem/n, peak, cgroupPeak, cpu, elapsed.Seconds())
	start()
	retry := library.Hash(call(id, nil, 200))
	if retry != digest {
		panic("restart drift")
	}
	fmt.Printf("replacement downtime to verified read %s file %s\n", time.Since(cut), retry)
	must(cmd.Process.Signal(syscall.SIGTERM))
	must(cmd.Wait())
}
