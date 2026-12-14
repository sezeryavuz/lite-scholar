// SPDX-License-Identifier: Apache-2.0
package server

import (
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"time"
)

const apiVersion = "1.1.0"

// A public verifier lets the service restart without receiving a signing
// secret. Every signature is bound to the exact origin and a fresh challenge.
func (s *Server) SetOwnerKey(key ed25519.PublicKey) error {
	if len(key) != ed25519.PublicKeySize {
		return library.Invalid
	}
	s.ownerKey = append(ed25519.PublicKey(nil), key...)
	s.Bootstrap = ""
	return nil
}

func OwnerMessage(origin, challenge string) []byte {
	return library.JSON([]string{"LiteScholar owner sign-in v1", origin, challenge})
}

func (s *Server) identity() M {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := M{"service": "LiteScholar", "version": apiVersion, "contract": "/v1/openapi.json", "health": "/healthz", "ready": "/readyz", "authentication": "bootstrap", "credentials": "owner session or scoped bearer", "payable_usd": 0}
	if s.MetadataOnly {
		info["metadata_only"] = true
	}
	if len(s.ownerKey) > 0 {
		now := s.Store.Now()
		if s.challenge == "" || !now.Before(s.challengeUntil) {
			s.challenge = library.ID("challenge")
			s.challengeUntil = now.Add(5 * time.Minute)
		}
		info["authentication"] = "ed25519"
		info["challenge"] = s.challenge
		info["expires"] = s.challengeUntil
	}
	if s.Origin != "" {
		info["origin"] = s.Origin
	}
	return info
}

func (s *Server) login(b []byte) bool {
	if len(s.ownerKey) == 0 {
		return s.Bootstrap != "" && subtle.ConstantTimeCompare([]byte(s.Bootstrap), b) == 1
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(string(b))
	if err != nil || len(signature) != ed25519.SignatureSize || s.challenge == "" || !s.Store.Now().Before(s.challengeUntil) || !ed25519.Verify(s.ownerKey, OwnerMessage(s.Origin, s.challenge), signature) {
		return false
	}
	s.challenge = ""
	// A sign-in grants a fresh owner session. Do not carry forward secrets.
	for key, p := range s.sessions {
		if p.Role == "owner" {
			p.erase()
			s.cache.RemoveOwner(p.Actor)
			delete(s.sessions, key)
		}
	}
	return true
}
