// Command lite-scholar runs one research installation.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"github.com/sezeryavuz/lite-scholar/internal/server"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	syscall.Umask(0077)
	if e := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); e != nil {
		log.Fatal("could not disable core files")
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "client", "mcp":
			os.Exit(clientMain(os.Args[1], os.Args[2:]))
		case "--help", "help", "-h":
			fmt.Println("lite-scholar serve | client | mcp | tunnel | profiles | openapi | owner-new | owner-code | example | verify | check | convert | ocr | policy | storage | backup | restore\nUse client --help or mcp --help for scoped application access.")
			return
		}
	}
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "private" && len(os.Args) == 2 {
		return privateService()
	}
	if cmd == "tunnel" {
		return tunnel(os.Args[2:])
	}
	if cmd == "owner-new" || cmd == "owner-code" {
		return signIn(cmd, os.Args[2:])
	}
	if cmd == "verify" {
		return verify(os.Args[2:])
	}
	if cmd == "profiles" {
		_, err := os.Stdout.Write(library.Canonical(server.Catalog(time.Now().UTC())))
		return err
	}
	if cmd == "openapi" {
		_, err := os.Stdout.Write(library.Canonical(server.OpenAPI()))
		return err
	}
	if cmd == "ocr" {
		return ocr(os.Args[2:])
	}
	if cmd == "convert" {
		return convert(os.Args[2:])
	}
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	home, e := os.UserHomeDir()
	if e != nil {
		home = "."
	}
	root := flags.String("data", filepath.Join(home, ".lite-scholar"), "private data directory")
	announcements := flags.Bool("announcements", false, "allow owner-entered local announcement links without fetching posts")
	exercise := flags.Bool("practice-ui", false, "open the offline maintainer exercise interface")
	lab := flags.Bool("lab", false, "enable opt-in, scoped local screening roles")
	briefs := flags.Bool("briefs", false, "allow owner-only local summaries of inspected evidence")
	port := flags.Int("port", 8762, "loopback port")
	example := flags.Bool("example", false, "load the synthetic study in an empty directory")
	store := flags.Bool("system-credentials", false, "allow owner loading from a verified read-only systemd credential mount")
	watches := flags.Bool("watches", false, "enable previously approved recurring metadata watches")
	connections := flags.String("connect", "", "comma-separated public source IDs reviewed for this installation, off by default")
	owner := flags.String("owner-key", "", "Ed25519 owner public key for unattended startup")
	host := flags.Bool("hosted", false, "require verified volume and runtime authentication")
	fresh := flags.Bool("init-hosted", false, "initialize a new hosted volume once")
	volume := flags.String("volume-id", "", "expected non-secret mount marker")
	site := flags.String("origin", "", "exact trusted HTTPS origin")
	dest := flags.String("destination", "", "fresh offline backup destination")
	source := flags.String("source", "", "trusted backup directory")
	confirm := flags.String("confirm", "", "operator policy preview digest")
	digest := flags.String("digest", "", "independently stored inventory SHA-256")
	denied := flags.String("revoked", "", "comma-separated later deletion IDs")
	if len(os.Args) > 2 {
		if e = flags.Parse(os.Args[2:]); e != nil {
			return e
		}
	}
	if *exercise && (*host || *connections != "" || *watches || *owner != "" || cmd != "serve") {
		return fmt.Errorf("practice UI requires an offline local session")
	}
	if *connections != "" && cmd != "serve" {
		return fmt.Errorf("connections require serve")
	}
	if *announcements && (*host || cmd != "serve") {
		return fmt.Errorf("manual announcements require a local server")
	}
	if *briefs && (*host || cmd != "serve") {
		return fmt.Errorf("briefs require a local server")
	}
	if *owner != "" {
		if _, e = publicKey(*owner); e != nil || cmd != "serve" {
			return badOwner
		}
	}
	if cmd == "restore" {
		var revocations []string
		if *denied != "" {
			revocations = strings.Split(*denied, ",")
		}
		return library.Restore(*source, *root, *digest, revocations)
	}
	if cmd != "storage" && cmd != "policy" && cmd != "backup" && cmd != "serve" && cmd != "example" && cmd != "check" {
		return fmt.Errorf("use serve, example, check, policy, storage, backup, restore, ocr or convert")
	}
	address := fmt.Sprintf("127.0.0.1:%d", *port)
	bootstrap := ""
	if *host {
		address, e = hosted(*root, *volume, *site, *fresh)
		if e != nil {
			return e
		}
		if cmd == "serve" && *owner == "" {
			bootstrap, e = loginCode()
			if e != nil {
				return e
			}
		}
	} else if *fresh || *site != "" || *volume != "" {
		return fmt.Errorf("hosted flags require --hosted")
	}
	_, before := os.Stat(filepath.Join(*root, "library.sqlite"))
	if before == nil {
		if _, err := os.Stat(filepath.Join(*root, "admission.sqlite")); err != nil {
			return fmt.Errorf("provider usage history missing. Keep this library intact and restore a verified backup to a new directory")
		}
	}
	if (cmd == "backup" || cmd == "check" && !(*host && *fresh) || cmd == "storage" || cmd == "policy") && before != nil {
		return fmt.Errorf("library missing")
	}
	st, e := library.Open(*root, *host)
	if e != nil {
		return e
	}
	defer st.Close()
	l, e := policy.Open(st.Root, st.Now)
	if e != nil {
		return fmt.Errorf("cannot verify provider usage. Check the clock and data volume. Preserve the original and restore a verified backup to a new directory if needed (%w)", e)
	}
	defer l.Close()
	if e = reconcile(st.Root, l); e != nil {
		return e
	}
	if e = st.Expire(); e != nil {
		return e
	}
	if *host && st.Profile.Version != "hosted-small/1" {
		return fmt.Errorf("profile conflict, offline review required")
	}
	if cmd == "storage" {
		return storage(st, *confirm)
	}
	if cmd == "policy" {
		return operator(st, l, *confirm)
	}
	if cmd == "backup" {
		l.Close()
		id, e := st.Backup(*dest)
		if e == nil {
			if err := st.NoteBackup(); err != nil {
				fmt.Fprintln(os.Stderr, "Backup complete. Local age record unavailable.")
			}
			fmt.Println(id)
		}
		return e
	}
	if cleanup, err := st.Clean(""); err != nil {
		return err
	} else if len(cleanup.Items) > 0 {
		if _, e = st.Clean(cleanup.Digest); e != nil {
			return e
		}
	}
	if *example || cmd == "example" {
		if _, e = st.Example(); e != nil {
			return e
		}
		if cmd == "example" {
			out, e := st.Bundle(library.Export{Run: "s1", Audience: "local", Revision: st.Revision()})
			if e != nil {
				return e
			}
			_, e = os.Stdout.Write(library.Canonical(out))
			return e
		}
	}
	if cmd == "check" {
		return st.Check()
	}
	listener, e := net.Listen("tcp4", address)
	if e != nil {
		return e
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	if *host {
		origin = *site
	}
	app := server.New(st, l, origin)
	if app.Connections, e = provider.Connect(*connections, st.Now()); e != nil {
		return fmt.Errorf("unknown, unsupported or expired connection profile")
	}
	defer app.StopJobs()
	app.Watches = *watches
	if *store {
		app.RuntimeInput = runtimeInput
	}
	app.Announcements = *announcements && !*host && st.Profile.Version == "local/1"
	app.PracticeUI = *exercise
	app.Lab = *lab && !*host
	app.Briefs = *briefs && !*host && st.Profile.Version == "local/1"
	if *host {
		guard, err := volumeGuard(st.Root, *volume, "/proc/self/mountinfo")
		if err != nil {
			return err
		}
		app.VolumeOK = guard
		app.Bootstrap = bootstrap
	}
	if *owner != "" {
		key, _ := publicKey(*owner)
		if err := app.SetOwnerKey(key); err != nil {
			return badOwner
		}
		if !*host {
			fmt.Println("Open", origin)
		}
	} else if !*host {
		fmt.Printf("Open %s\nOne-time local code: %s\n", origin, app.Bootstrap)
	}
	srv := http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				app.Maintain()
			}
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		drain, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		defer cancel()
		srv.Shutdown(drain)
	}()
	if e = srv.Serve(listener); e == http.ErrServerClosed {
		<-done
		return nil
	}
	return e
}
