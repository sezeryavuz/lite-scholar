// SPDX-License-Identifier: Apache-2.0
package server

// Isolated protocol exercise. All authority, ciphertext and synthetic keys
// are generated in this test. No key store or persistence path is linked
// into the application.
import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// The fake operator grants this unexported capability only to the runtime.
// A caller-supplied build ID, session name or role cannot substitute for it.
type runtimeAccess struct{ nonce [32]byte }
type sealedScope struct {
	Owner, Workspace, Project, Provider, Handle, Destination, Operation string
	Generation, Version                                                 int
}
type mockEnvelope struct {
	runtime *runtimeAccess
	keys    map[int]cipher.AEAD
	seen    map[int]map[[12]byte]bool
}

func (m *mockEnvelope) add(t *testing.T, version int) {
	t.Helper()
	if m.keys[version] != nil || m.seen[version] != nil {
		t.Fatal("version reused")
	}
	key := make([]byte, 32)
	rand.Read(key)
	defer clear(key)
	block, e := aes.NewCipher(key)
	if e != nil {
		t.Fatal("test block unavailable")
	}
	alg, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		t.Fatal("test AEAD unavailable")
	}
	m.keys[version] = alg
	m.seen[version] = map[[12]byte]bool{}
}
func (m *mockEnvelope) seal(access *runtimeAccess, scope sealedScope, secret []byte) []byte {
	alg := m.keys[scope.Version]
	if access == nil || access != m.runtime || alg == nil || len(secret) == 0 {
		return nil
	}
	out := alg.Seal(nil, nil, secret, library.JSON(scope))
	nonce := [12]byte(out[:12])
	if m.seen[scope.Version][nonce] {
		clear(out)
		return nil
	}
	m.seen[scope.Version][nonce] = true
	return out
}
func (m *mockEnvelope) read(access *runtimeAccess, scope sealedScope, record []byte) []byte {
	alg := m.keys[scope.Version]
	if access == nil || access != m.runtime || alg == nil {
		return nil
	}
	out, err := alg.Open(nil, nil, record, library.JSON(scope))
	if err != nil {
		clear(out)
		return nil
	}
	return out
}
func (m *mockEnvelope) rotate(access *runtimeAccess, scope sealedScope, record []byte, version int) []byte {
	if version <= scope.Version {
		return nil
	}
	original := m.read(access, scope, record)
	if original == nil {
		return nil
	}
	defer clear(original)
	next := scope
	next.Version = version
	pending := m.seal(access, next, original)
	verified := m.read(access, next, pending)
	defer clear(verified)
	if !bytes.Equal(original, verified) {
		clear(pending)
		return nil
	}
	delete(m.keys, scope.Version)
	return pending
}

func TestMockOperatorKeyBoundary(t *testing.T) {
	runtime := new(runtimeAccess)
	rand.Read(runtime.nonce[:])
	m := mockEnvelope{runtime: runtime, keys: map[int]cipher.AEAD{}, seen: map[int]map[[12]byte]bool{}}
	m.add(t, 1)
	scope := sealedScope{"owner", "workspace", "project", "source", "opaque", "fixture.invalid", "resolve", 1, 1}
	secret := []byte(library.ID("fixture"))
	defer clear(secret)
	var record []byte
	for range 4096 {
		record = m.seal(runtime, scope, secret)
		if len(record) != len(secret)+28 || bytes.Contains(record, secret) {
			t.Fatal("wrapping failed or repeated nonce")
		}
	}
	if len(m.seen[1]) != 4096 {
		t.Fatal("duplicate nonce")
	}
	untrusted := new(runtimeAccess)
	for _, access := range []*runtimeAccess{nil, untrusted} {
		if m.read(access, scope, record) != nil || m.seal(access, scope, secret) != nil || m.rotate(access, scope, record, 2) != nil {
			t.Fatal("build capability escaped")
		}
	}
	altered := []sealedScope{scope, scope, scope, scope, scope, scope, scope, scope, scope}
	altered[0].Owner = "user-2"
	altered[1].Workspace = "workspace-2"
	altered[2].Project = "project-2"
	altered[3].Provider = "other"
	altered[4].Handle = "another"
	altered[5].Destination = "other.invalid"
	altered[6].Operation = "download"
	altered[7].Generation++
	altered[8].Version++
	for i, x := range altered {
		if m.read(runtime, x, record) != nil {
			t.Fatal("scope substituted", i)
		}
	}
	for i := range record {
		corrupt := bytes.Clone(record)
		corrupt[i] ^= 1
		if m.read(runtime, scope, corrupt) != nil {
			t.Fatal("mutation accepted", i)
		}
	}
	if m.read(runtime, scope, record[:12]) != nil || m.read(runtime, scope, secret) != nil || m.rotate(runtime, scope, record, 1) != nil || m.rotate(runtime, scope, record, 2) != nil {
		t.Fatal("unsafe fallback")
	}
	original := m.read(runtime, scope, record)
	if !bytes.Equal(original, secret) {
		t.Fatal("old key prematurely retired")
	}
	clear(original)
	m.add(t, 2)
	replacement := m.rotate(runtime, scope, record, 2)
	if replacement == nil || bytes.Equal(record, replacement) || m.read(runtime, scope, record) != nil {
		t.Fatal("failed retirement")
	}
	scope.Version = 2
	opened := m.read(runtime, scope, replacement)
	defer clear(opened)
	if !bytes.Equal(opened, secret) || m.read(runtime, scope, record) != nil {
		t.Fatal("rotation verification")
	}
	delete(m.keys, 2)
	if m.read(runtime, scope, replacement) != nil {
		t.Fatal("recovered without operator")
	}
}
