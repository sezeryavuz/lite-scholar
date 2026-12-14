// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/server"
	"io"
	"net/url"
	"os"
	"strings"
)

var badOwner = errors.New("invalid owner key, trusted origin or challenge")

func publicKey(value string) (ed25519.PublicKey, error) {
	raw, e := base64.RawURLEncoding.Strict().DecodeString(value)
	if e != nil || len(raw) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(raw) != value {
		return nil, badOwner
	}
	return ed25519.PublicKey(raw), nil
}

// The seed stays with the operator. Read it only over a private pipe.
func signIn(cmd string, args []string) error {
	codec := base64.RawURLEncoding
	if cmd == "owner-new" {
		file, err := os.Stdout.Stat()
		if len(args) != 0 || err != nil || file.Mode()&os.ModeNamedPipe == 0 {
			return errors.New("pipe owner-new directly into a private credential manager")
		}
		pub, priv, e := ed25519.GenerateKey(nil)
		if e != nil {
			return badOwner
		}
		defer clear(priv)
		fmt.Fprintln(os.Stderr, "Owner public key", codec.EncodeToString(pub))
		_, e = fmt.Fprintln(os.Stdout, codec.EncodeToString(priv.Seed()))
		return e
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	origin := fs.String("origin", "", "trusted HTTPS or loopback origin")
	nonce := fs.String("challenge", "", "fresh service challenge")
	if fs.Parse(args) != nil || fs.NArg() != 0 || !strings.HasPrefix(*nonce, "challenge_") || len(*nonce) > 96 {
		return badOwner
	}
	u, e := url.Parse(*origin)
	if e != nil || u.Hostname() == "" || *origin != u.Scheme+"://"+u.Host || u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "127.0.0.1") {
		return badOwner
	}
	if in, e := os.Stdin.Stat(); e != nil || in.Mode()&os.ModeNamedPipe == 0 {
		return errors.New("supply the signing seed through a private pipe")
	}
	secret, e := readCode(os.Stdin)
	if e != nil {
		return badOwner
	}
	seed, e := codec.Strict().DecodeString(secret)
	if e != nil || len(seed) != ed25519.SeedSize {
		return badOwner
	}
	defer clear(seed)
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	_, e = fmt.Fprintln(os.Stdout, codec.EncodeToString(ed25519.Sign(key, server.OwnerMessage(*origin, *nonce))))
	return e
}
