package main

import (
	"errors"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"io"
	"net"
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
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || origin != "https://"+u.Host || strings.EqualFold(u.Hostname(), "healthcheck.railway.app") || strings.HasSuffix(u.Host, ":") {
		return "", fail
	}
	if _, e = volumeIdentity(root, identity, "/proc/self/mountinfo"); e != nil {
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
	return net.JoinHostPort("0.0.0.0", strconv.Itoa(port)), nil
}
func loginCode() (string, error) {
	return readCode(os.Stdin)
}
func readCode(input io.Reader) (string, error) {
	b, e := io.ReadAll(io.LimitReader(input, 131))
	defer clear(b)
	secret := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if e != nil || len(secret) < 32 || len(secret) > 128 || strings.IndexFunc(secret, func(c rune) bool { return c < 33 || c > 126 }) != -1 {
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
