// Command lite-scholar runs one research installation.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/server"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	syscall.Umask(0077)
	if e := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); e != nil {
		log.Fatal("could not disable core files")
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
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	home, e := os.UserHomeDir()
	if e != nil {
		home = "."
	}
	root := flags.String("data", filepath.Join(home, ".lite-scholar"), "private data directory")
	port := flags.Int("port", 8762, "loopback port")
	example := flags.Bool("example", false, "load the synthetic study in an empty directory")
	if len(os.Args) > 2 {
		if e = flags.Parse(os.Args[2:]); e != nil {
			return e
		}
	}
	if cmd != "serve" && cmd != "example" && cmd != "check" {
		return fmt.Errorf("use serve, example or check")
	}
	st, e := library.Open(*root, false)
	if e != nil {
		return e
	}
	defer st.Close()
	l, e := policy.Open(st.Root, st.Now)
	if e != nil {
		return e
	}
	defer l.Close()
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
	listener, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if e != nil {
		return e
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	app := server.New(st, l, origin)
	fmt.Printf("Open %s\nOne-time local code: %s\n", origin, app.Bootstrap)
	srv := http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); srv.Shutdown(context.Background()) }()
	if e = srv.Serve(listener); e == http.ErrServerClosed {
		return nil
	}
	return e
}
