// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/server"
)

var privateErr = errors.New("private service verification failed")

const privateName = "private.litescholar.invalid"

func certificate(key ed25519.PrivateKey) (tls.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now().UTC()
	x := &x509.Certificate{SerialNumber: serial, DNSNames: []string{privateName}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(365 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	raw, e := x509.CreateCertificate(rand.Reader, x, x, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}, e
}

func privateTLS(client ed25519.PublicKey) (*tls.Config, string, error) {
	_, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		return nil, "", privateErr
	}
	cert, e := certificate(key)
	if e != nil {
		return nil, "", privateErr
	}
	verify := func(c tls.ConnectionState) error {
		if len(c.PeerCertificates) != 1 {
			return privateErr
		}
		leaf := c.PeerCertificates[0]
		k, ok := leaf.PublicKey.(ed25519.PublicKey)
		if !ok || !client.Equal(k) || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
			return privateErr
		}
		// TLS verifies possession of the pinned Ed25519 key.
		return nil
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, SessionTicketsDisabled: true, ClientAuth: tls.RequireAnyClientCert, VerifyConnection: verify}, base64.RawURLEncoding.EncodeToString(cert.Certificate[0]), nil
}

func tunnelTLS(trust string, seed []byte) (*tls.Config, error) {
	der, e := base64.RawURLEncoding.Strict().DecodeString(trust)
	if e != nil || len(seed) != 32 {
		return nil, privateErr
	}
	leaf, e := x509.ParseCertificate(der)
	if e != nil || leaf.VerifyHostname(privateName) != nil {
		return nil, privateErr
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	cert, e := certificate(ed25519.NewKeyFromSeed(seed))
	if e != nil {
		return nil, privateErr
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, RootCAs: roots, ServerName: privateName, VerifyConnection: func(c tls.ConnectionState) error {
		if len(c.PeerCertificates) != 1 || !bytes.Equal(der, c.PeerCertificates[0].Raw) {
			return privateErr
		}
		return nil
	}}, nil
}

func tunnel(args []string) error {
	fs := flag.NewFlagSet("tunnel", flag.ContinueOnError)
	address := fs.String("address", "", "protected TCP entry, host:port")
	trust := fs.String("trust", "", "current server certificate from authenticated operator logs")
	port := fs.Int("port", 18762, "fixed local loopback port matching the service")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *port != 18762 {
		return privateErr
	}
	if _, _, e := net.SplitHostPort(*address); e != nil {
		return privateErr
	}
	if st, e := os.Stdin.Stat(); e != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return privateErr
	}
	raw, e := readCode(os.Stdin)
	if e != nil {
		return privateErr
	}
	seed, e := base64.RawURLEncoding.Strict().DecodeString(raw)
	defer clear(seed)
	if e != nil {
		return privateErr
	}
	cfg, e := tunnelTLS(*trust, seed)
	if e != nil {
		return privateErr
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(*port))
	if e != nil {
		return e
	}
	defer listener.Close()
	fmt.Println("Local entry http://" + listener.Addr().String())
	slots := make(chan struct{}, 16)
	for {
		a, e := listener.Accept()
		if e != nil {
			return privateErr
		}
		select {
		case slots <- struct{}{}:
		default:
			a.Close()
			continue
		}
		go func() {
			defer func() { <-slots }()
			defer a.Close()
			remote, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", *address, cfg)
			if err != nil {
				return
			}
			defer remote.Close()
			limit := time.Now().Add(3 * time.Minute)
			remote.SetDeadline(limit)
			a.SetDeadline(limit)
			go func() { _, _ = io.Copy(remote, a); _ = remote.CloseWrite() }()
			_, _ = io.Copy(a, remote)
		}()
	}
}

func privateMount(root, marker string) (bool, error) {
	meta, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false, lostVolume
	}
	if _, err = mountIdentity(meta, root); err != nil {
		return false, lostVolume
	}
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() {
		return false, lostVolume
	}
	if _, err = os.Lstat(root + "/.volume-id"); !os.IsNotExist(err) {
		if _, err = volumeIdentity(root, marker, "/proc/self/mountinfo"); err != nil {
			return false, lostVolume
		}
		return false, nil
	}
	until, e := time.Parse(time.RFC3339, os.Getenv("LITE_INIT_UNTIL"))
	entries, ls := os.ReadDir(root)
	if e != nil || time.Until(until) <= 0 || time.Until(until) > time.Hour || ls != nil || library.Free(root) < 3072*library.MiB {
		return false, errors.New("explicit new volume window and 3 GiB free required")
	}
	for _, v := range entries {
		if v.Name() != "lost+found" || !v.IsDir() {
			return false, lostVolume
		}
	}
	if os.Geteuid() == 0 {
		if os.Chown(root, 10001, 10001) != nil {
			return false, errors.New("volume ownership unavailable")
		}
	} else if os.Chmod(root, 0700) != nil {
		return false, lostVolume
	}
	return true, nil
}

// A reduced deployment serves a fixed loopback origin inside a mutually
// authenticated tunnel. No UI or API is ever served by the internal probe.
func privateService() error {
	owner, e := publicKey(os.Getenv("LITE_OWNER_PUBLIC"))
	if e != nil {
		return badOwner
	}
	peer, e := publicKey(os.Getenv("LITE_CLIENT_PUBLIC"))
	if e != nil || peer.Equal(owner) {
		return badOwner
	}
	rev := os.Getenv("LITE_REVISION")
	marker := os.Getenv("LITE_VOLUME_ID")
	if !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(rev) || !safeComponent.MatchString(marker) || len(marker) < 16 || len(marker) > 96 {
		return privateErr
	}
	port, e := strconv.Atoi(os.Getenv("PORT"))
	if e != nil || port < 1024 || port > 65535 || port == 9876 {
		return privateErr
	}
	exe, e := os.Executable()
	if e != nil {
		return privateErr
	}
	data, e := os.ReadFile(exe)
	if e != nil || library.Hash(data) != os.Getenv("LITE_BINARY_SHA256") {
		return errors.New("executable digest mismatch")
	}
	if e = privateLimits(); e != nil {
		return e
	}
	const root = "/data"
	fresh, e := privateMount(root, marker)
	if e != nil {
		return e
	}
	if os.Geteuid() == 0 {
		return dropPrivileges(exe)
	}
	if os.Geteuid() != 10001 || os.Getegid() != 10001 {
		return errors.New("expected uid and gid 10001")
	}
	if e = confinePrivate(); e != nil {
		return e
	}
	if fresh {
		f, err := os.OpenFile(root+"/.volume-id", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return lostVolume
		}
		_, err = f.WriteString(marker + "\n")
		if err != nil || f.Sync() != nil || f.Close() != nil {
			return lostVolume
		}
	}
	if _, err := volumeIdentity(root, marker, "/proc/self/mountinfo"); err != nil {
		return lostVolume
	}
	const study = root + "/study"
	if !fresh {
		for _, name := range []string{"library.sqlite", "admission.sqlite"} {
			f, err := os.Lstat(filepath.Join(study, name))
			if err != nil || !library.SingleFile(f) {
				return lostVolume
			}
		}
	}
	st, e := library.Open(study, true)
	if e != nil {
		return errors.New("private library initialization failed")
	}
	defer st.Close()
	if st.Profile.Version != "hosted-small/1" || st.Check() != nil {
		return errors.New("library check failed")
	}
	l, e := policy.Open(st.Root, st.Now)
	if e != nil {
		return errors.New("usage history unavailable")
	}
	if e = reconcile(st.Root, l); e != nil {
		l.Close()
		return privateErr
	}
	if name := os.Getenv("LITE_COPY"); name != "" {
		if !safeComponent.MatchString(name) || len(name) > 64 || fresh {
			return privateErr
		}
		dest := filepath.Join(root, "copy-"+name)
		if _, err := os.Lstat(dest); os.IsNotExist(err) {
			l.Close()
			id, err := st.Backup(dest)
			if err != nil || st.NoteBackup() != nil {
				return errors.New("offline copy unavailable")
			}
			fmt.Println("Copy inventory SHA-256", id)
			l, err = policy.Open(st.Root, st.Now)
			if err != nil {
				return privateErr
			}
		}
	}
	defer l.Close()
	if st.Expire() != nil {
		return privateErr
	}
	guard, e := guardAt(root, study, marker, "/proc/self/mountinfo")
	if e != nil {
		return lostVolume
	}
	app := server.New(st, l, "http://127.0.0.1:18762")
	defer app.StopJobs()
	app.VolumeOK = guard
	app.MetadataOnly = true
	if app.SetOwnerKey(owner) != nil {
		return badOwner
	}
	conf, pin, e := privateTLS(peer)
	if e != nil {
		return privateErr
	}
	listen, e := net.Listen("tcp4", "0.0.0.0:9876")
	if e != nil {
		return privateErr
	}
	defer listen.Close()
	health, e := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if e != nil {
		return privateErr
	}
	defer health.Close()
	probe := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/readyz" {
			http.NotFound(w, r)
			return
		}
		r.Host = "127.0.0.1:18762"
		app.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	srv := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	closed := make(chan error, 2)
	go func() { closed <- probe.Serve(health) }()
	go func() { closed <- srv.Serve(tls.NewListener(listen, conf)) }()
	fmt.Println("Private metadata service", rev, os.Getenv("LITE_BINARY_SHA256"), "uid", os.Geteuid(), "free", library.Free(root))
	fmt.Println("Public tunnel certificate", pin)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			app.Maintain()
		case <-closed:
			return privateErr
		case <-ctx.Done():
			deadline, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			probe.Close()
			return srv.Shutdown(deadline)
		}
	}
}
