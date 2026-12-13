package main

import (
	"errors"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func hosted(root, identity, origin string, init bool) (string, error) {
	fail := errors.New("host requires a matching private /data mount, explicit initialization and fixed HTTPS origin")
	if root != "/data" || identity == "" || len(identity) > 100 || os.Geteuid() == 0 {
		return "", fail
	}
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || origin != "https://"+u.Host || u.Hostname() == "healthcheck.railway.app" {
		return "", fail
	}
	mount, e := os.ReadFile("/proc/self/mountinfo")
	if e != nil {
		return "", fail
	}
	found := false
	for _, line := range strings.Split(string(mount), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 5 && fields[4] == root && strings.HasPrefix(fields[5], "rw") {
			found = true
		}
	}
	if !found {
		return "", fail
	}
	info, e := os.Lstat("/data/.volume-id")
	if e != nil || !info.Mode().IsRegular() || info.Size() > 128 {
		return "", fail
	}
	b, e := os.ReadFile("/data/.volume-id")
	if e != nil || strings.TrimSpace(string(b)) != identity {
		return "", fail
	}
	_, e = os.Stat("/data/library.sqlite")
	if init != os.IsNotExist(e) {
		return "", fail
	}
	port, e := strconv.Atoi(os.Getenv("PORT"))
	if e != nil || port < 1024 || port > 65535 {
		return "", errors.New("invalid injected port")
	}
	return "0.0.0.0:" + strconv.Itoa(port), nil
}
func loginCode() (string, error) {
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 130))
	secret := strings.TrimSpace(string(b))
	clear(b)
	if e != nil || len(secret) < 32 || len(secret) > 128 || strings.ContainsAny(secret, "\r\n ") {
		return "", errors.New("runtime bootstrap required on stdin")
	}
	return secret, nil
}
func reconcile(root string, l *policy.Ledger) error {
	data, e := os.ReadFile(filepath.Join(root, "reconcile"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	t, e := time.Parse(time.RFC3339, string(data))
	if e != nil {
		return e
	}
	return l.Hold(t)
}
