/*
 * Copyright (c) 2026, Hewlett Packard Enterprise Development LP.
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the “Software”), to
 * deal in the Software without restriction, including without limitation the
 * rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
 * sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in
 * all copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED “AS IS”, WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 * FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */

package credentials_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/credentials"
)

func writeCredFile(t *testing.T, dir string, content interface{}, perm os.FileMode) string {
	t.Helper()
	data, err := json.Marshal(content)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(dir, credentials.ConfigFileName)
	if err := os.WriteFile(path, data, perm); err != nil {
		t.Fatalf("write cred file: %v", err)
	}
	return path
}

func validContent() map[string]interface{} {
	return map[string]interface{}{
		"settings": map[string]interface{}{},
		"arrays": map[string]interface{}{
			"prod": map[string]interface{}{
				"array":    "prod.example.com",
				"username": "admin",
				"password": "secret",
				"SSLConfiguration": map[string]interface{}{
					"verifyHostCertificate": false,
				},
			},
			"lab": map[string]interface{}{
				"array":    "lab.example.com",
				"username": "admin",
				"password": "labpass",
			},
		},
	}
}

func TestLoadFromDir_Success(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, validContent(), 0600)

	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Arrays) != 2 {
		t.Errorf("expected 2 entries, got %d", len(cfg.Arrays))
	}
}

func TestLoadFromDir_FileNotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := credentials.LoadFromDir(dir)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadFromDir_InsecurePerms(t *testing.T) {
	for _, perm := range []os.FileMode{0640, 0644, 0604, 0660, 0666} {
		perm := perm
		t.Run(perm.String(), func(t *testing.T) {
			dir := t.TempDir()
			writeCredFile(t, dir, validContent(), perm)
			_, err := credentials.LoadFromDir(dir)
			if err == nil {
				t.Errorf("expected insecure-permissions error for mode %04o", perm)
			}
		})
	}
}

func TestLoadFromDir_OwnerReadOnly(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, validContent(), 0400)
	_, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Errorf("0400 (owner read-only) should be accepted, got: %v", err)
	}
}

func TestLoadFromDir_Symlink(t *testing.T) {
	dir := t.TempDir()
	// Write real file in a different dir
	other := t.TempDir()
	writeCredFile(t, other, validContent(), 0600)

	link := filepath.Join(dir, credentials.ConfigFileName)
	target := filepath.Join(other, credentials.ConfigFileName)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink (possibly unsupported): %v", err)
	}

	_, err := credentials.LoadFromDir(dir)
	if err == nil {
		t.Fatal("expected error for symlink credentials file")
	}
}

func TestLoadFromDir_DuplicateArrayDifferentUser(t *testing.T) {
	dir := t.TempDir()
	content := map[string]interface{}{
		"settings": map[string]interface{}{},
		"arrays": map[string]interface{}{
			"env1": map[string]interface{}{"array": "storage.example.com", "username": "alice", "password": "p"},
			"env2": map[string]interface{}{"array": "STORAGE.EXAMPLE.COM", "username": "bob", "password": "p2"},
		},
	}
	writeCredFile(t, dir, content, 0600)
	_, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("different users on same array should be allowed, got: %v", err)
	}
}

func TestLoadFromDir_DuplicateArraySameUser(t *testing.T) {
	dir := t.TempDir()
	content := map[string]interface{}{
		"settings": map[string]interface{}{},
		"arrays": map[string]interface{}{
			"env1": map[string]interface{}{"array": "storage.example.com", "username": "alice", "password": "p"},
			"env2": map[string]interface{}{"array": "STORAGE.EXAMPLE.COM", "username": "ALICE", "password": "p2"},
		},
	}
	writeCredFile(t, dir, content, 0600)
	_, err := credentials.LoadFromDir(dir)
	if err == nil {
		t.Fatal("expected error for duplicate (array, username) pair")
	}
}

func TestLoadFromDir_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, credentials.ConfigFileName)
	if err := os.WriteFile(path, []byte("not json"), 0600); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := credentials.LoadFromDir(dir)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestFindByArray(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, validContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	tests := []struct {
		query string
		found bool
	}{
		{"prod.example.com", true},
		{"PROD.EXAMPLE.COM", true}, // case-insensitive
		{"Prod.Example.Com", true}, // mixed case
		{"lab.example.com", true},
		{"missing.example.com", false},
		{"", false},
	}

	for _, tt := range tests {
		cred, ok := cfg.Arrays.FindByArray(tt.query)
		if ok != tt.found {
			t.Errorf("FindByArray(%q): got found=%v, want %v", tt.query, ok, tt.found)
		}
		if ok && cred == nil {
			t.Errorf("FindByArray(%q): returned ok=true but nil credential", tt.query)
		}
	}
}

func TestFindByArray_Alias(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, validContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// "prod" and "lab" are the alias keys; hostname match should still work.
	tests := []struct {
		query    string
		wantHost string
	}{
		{"prod", "prod.example.com"},             // alias lookup
		{"lab", "lab.example.com"},               // alias lookup
		{"prod.example.com", "prod.example.com"}, // hostname lookup
		{"LAB", "lab.example.com"},               // alias, case-insensitive
	}

	for _, tt := range tests {
		cred, ok := cfg.Arrays.FindByArray(tt.query)
		if !ok {
			t.Errorf("FindByArray(%q): not found", tt.query)
			continue
		}
		if cred.Array != tt.wantHost {
			t.Errorf("FindByArray(%q): got Array=%q, want %q", tt.query, cred.Array, tt.wantHost)
		}
	}
}

func TestFindByArray_IPv6Brackets(t *testing.T) {
	dir := t.TempDir()
	content := map[string]interface{}{
		"settings": map[string]interface{}{},
		"arrays": map[string]interface{}{
			"ipv6lab": map[string]interface{}{
				"array":    "::1",
				"username": "u",
				"password": "p",
			},
		},
	}
	writeCredFile(t, dir, content, 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Both bare and bracketed IPv6 should resolve to the same credential.
	if _, ok := cfg.Arrays.FindByArray("::1"); !ok {
		t.Error("expected to find credential for bare IPv6 ::1")
	}
	if _, ok := cfg.Arrays.FindByArray("[::1]"); !ok {
		t.Error("expected to find credential for bracketed IPv6 [::1]")
	}
}

// ---------------------------------------------------------------------------
// AliasBase tests
// ---------------------------------------------------------------------------

func TestAliasBase(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"lab", "lab"},
		{"lab/alice", "lab"},
		{"lab/bob", "lab"},
		{"a/b/c", "a/b"}, // last slash wins
		{"/alice", ""},   // edge case
	}
	for _, tt := range tests {
		got := credentials.AliasBase(tt.key)
		if got != tt.want {
			t.Errorf("AliasBase(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

// ---------------------------------------------------------------------------
// FindByArrayAndUser tests
// ---------------------------------------------------------------------------

func multiUserContent() map[string]interface{} {
	return map[string]interface{}{
		"settings": map[string]interface{}{},
		"arrays": map[string]interface{}{
			"lab/alice": map[string]interface{}{
				"array":    "lab-cluster.example.com",
				"username": "alice",
				"password": "p1",
			},
			"lab/bob": map[string]interface{}{
				"array":    "lab-cluster.example.com",
				"username": "bob",
				"password": "p2",
			},
			"single": map[string]interface{}{
				"array":    "single-cluster.example.com",
				"username": "admin",
				"password": "p3",
			},
		},
	}
}

func TestFindByArrayAndUser_ByHostnameAndUser(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, multiUserContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	cred, found, ambiguous, _ := cfg.Arrays.FindByArrayAndUser("lab-cluster.example.com", "alice")
	if !found || ambiguous {
		t.Fatal("expected unique match for alice on lab-cluster")
	}
	if cred.Username != "alice" {
		t.Errorf("got username %q, want alice", cred.Username)
	}
}

func TestFindByArrayAndUser_ByAliasAndUser(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, multiUserContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	cred, found, ambiguous, _ := cfg.Arrays.FindByArrayAndUser("lab", "bob")
	if !found || ambiguous {
		t.Fatal("expected unique match for bob via alias lab")
	}
	if cred.Username != "bob" {
		t.Errorf("got username %q, want bob", cred.Username)
	}
}

func TestFindByArrayAndUser_AmbiguousNoUser(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, multiUserContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	_, found, ambiguous, usernames := cfg.Arrays.FindByArrayAndUser("lab-cluster.example.com", "")
	if found || !ambiguous {
		t.Fatal("expected ambiguous result when no username specified")
	}
	if len(usernames) != 2 {
		t.Errorf("expected 2 usernames, got %d: %v", len(usernames), usernames)
	}
}

func TestFindByArrayAndUser_UniqueNoUser(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, multiUserContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	cred, found, ambiguous, _ := cfg.Arrays.FindByArrayAndUser("single-cluster.example.com", "")
	if !found || ambiguous {
		t.Fatal("expected unique match for single-cluster with no username")
	}
	if cred.Username != "admin" {
		t.Errorf("got username %q, want admin", cred.Username)
	}
}

func TestFindByArrayAndUser_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeCredFile(t, dir, multiUserContent(), 0600)
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	_, found, ambiguous, _ := cfg.Arrays.FindByArrayAndUser("nonexistent.example.com", "alice")
	if found || ambiguous {
		t.Fatal("expected no match for nonexistent array")
	}
}

// selfSignedCertPEM generates a throwaway self-signed certificate PEM block
// for use in ParseCACertPool tests.
func selfSignedCertPEM(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestParseCACertPool_Success(t *testing.T) {
	pool, err := credentials.ParseCACertPool(selfSignedCertPEM(t))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pool == nil {
		t.Fatal("expected non-nil pool")
	}
}

func TestParseCACertPool_NoCertificates(t *testing.T) {
	if _, err := credentials.ParseCACertPool("not a certificate"); err == nil {
		t.Fatal("expected error for PEM data with no certificates")
	}
}

func TestParseCACertPool_InvalidCertificateBytes(t *testing.T) {
	bad := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("not-a-real-der-cert")})
	if _, err := credentials.ParseCACertPool(string(bad)); err == nil {
		t.Fatal("expected error for invalid certificate bytes")
	}
}
