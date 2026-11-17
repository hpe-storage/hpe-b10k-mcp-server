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

// Package credentials loads array login credentials from a JSON file stored
// next to the server binary.  The file must be readable only by its owner
// (permission bits 0600 or equivalent – no group or other access).
package credentials

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hpe-storage/hpe-b10k-mcp-server/encryption"
)

// ConfigFileName is the name of the configuration file that must reside in
// the same directory as the MCP server binary.
const ConfigFileName = "mcpserver-configuration.json"

// SSLConfiguration mirrors the SSLConfiguration block found in JetBrains
// http-client.private.env.json files.
type SSLConfiguration struct {
	VerifyHostCertificate bool `json:"verifyHostCertificate"`

	// CACertPEM holds one or more PEM-encoded certificates (a leaf certificate
	// and/or CA chain) that the array's presented TLS certificate must chain
	// to. When set, this pins the connection to the supplied certificate(s)
	// instead of the system trust store, and verification is enforced
	// regardless of VerifyHostCertificate.
	CACertPEM string `json:"caCertPEM,omitempty"`
}

// ParseCACertPool decodes pemData (one or more PEM-encoded certificates) into
// an *x509.CertPool suitable for use as tls.Config.RootCAs. It returns an
// error if pemData contains no valid certificates.
func ParseCACertPool(pemData string) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	rest := []byte(pemData)
	count := 0
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			return nil, fmt.Errorf("unexpected PEM block type %q", block.Type)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse certificate: %w", err)
		}
		pool.AddCert(cert)
		count++
	}
	if count == 0 {
		return nil, fmt.Errorf("no PEM-encoded certificates found")
	}
	return pool, nil
}

// ArrayCredential holds the login credentials for a single storage array.
type ArrayCredential struct {
	Array            string           `json:"array"`
	Username         string           `json:"username"`
	Password         string           `json:"password"`
	SSLConfiguration SSLConfiguration `json:"SSLConfiguration"`
}

// Store maps arbitrary alias names (e.g. "prod", "lab") to their credentials.
type Store map[string]ArrayCredential

// ServerSettings holds server-wide configuration options.
type ServerSettings struct {
	// UsePasswordStringMethod sends the password as a plain string rather than
	// a character array.  Set to true for arrays that require it.
	UsePasswordStringMethod bool `json:"usePasswordStringMethod"`
}

// Config is the top-level structure of mcpserver-configuration.json.
type Config struct {
	Settings ServerSettings `json:"settings"`
	Arrays   Store          `json:"arrays"`
}

// obfuscationPrefix marks a password field in the JSON file as base64-encoded.
// It provides shoulder-surf protection only — it is not cryptographic security.
const obfuscationPrefix = "b64:"

// obfuscatePassword encodes plain as base64 with a "b64:" prefix.
func obfuscatePassword(plain string) string {
	return obfuscationPrefix + base64.StdEncoding.EncodeToString([]byte(plain))
}

// deobfuscatePassword reverses obfuscatePassword.  Passwords without the
// prefix are returned as-is for backward compatibility with existing files.
func deobfuscatePassword(stored string) string {
	if strings.HasPrefix(stored, obfuscationPrefix) {
		decoded, err := base64.StdEncoding.DecodeString(stored[len(obfuscationPrefix):])
		if err == nil {
			return string(decoded)
		}
	}
	return stored
}

// SealedArrayCredential is the in-memory representation of an array
// credential.  The password is encrypted with a per-process AES-GCM key and
// is never held in plaintext after loading.
type SealedArrayCredential struct {
	Array            string
	Username         string
	Password         *encryption.SecurePassword
	SSLConfiguration SSLConfiguration
}

// SealStore converts a Store (loaded from disk) into a map of
// SealedArrayCredentials.  Each password is encrypted immediately; the
// original Store (with plaintext passwords) should not be retained.
func SealStore(store Store) (map[string]SealedArrayCredential, error) {
	sealed := make(map[string]SealedArrayCredential, len(store))
	for alias, cred := range store {
		sp, err := encryption.NewSealedPassword(cred.Password)
		if err != nil {
			return nil, fmt.Errorf("failed to seal credentials for %q: %w", alias, err)
		}
		sealed[alias] = SealedArrayCredential{
			Array:            cred.Array,
			Username:         cred.Username,
			Password:         sp,
			SSLConfiguration: cred.SSLConfiguration,
		}
	}
	return sealed, nil
}

// BinaryDir returns the directory that contains the running executable,
// resolving any symlinks so the path is canonical.
func BinaryDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to determine executable path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("failed to resolve executable symlinks: %w", err)
	}
	return filepath.Dir(resolved), nil
}

// LoadFromDir reads and parses the configuration file from dir.
//
// Security checks performed:
//   - The path must not be a symlink.
//   - The file must be a regular file.
//   - After opening, the file descriptor is stat-ed to avoid TOCTOU races.
//   - No group or other permission bits may be set (effectively 0600).
//   - No two array entries may name the same array (case-insensitive).
func LoadFromDir(dir string) (Config, error) {
	path := filepath.Join(dir, ConfigFileName)

	// Reject symlinks before opening.
	linfo, err := os.Lstat(path)
	if err != nil {
		return Config{}, fmt.Errorf("configuration file not found at %s: %w", path, err)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return Config{}, fmt.Errorf("configuration file %s must not be a symlink", path)
	}
	if !linfo.Mode().IsRegular() {
		return Config{}, fmt.Errorf("configuration file %s must be a regular file", path)
	}

	// Open the file and stat it via the file descriptor to avoid TOCTOU.
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("failed to open configuration file %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	finfo, err := f.Stat()
	if err != nil {
		return Config{}, fmt.Errorf("failed to stat configuration file %s: %w", path, err)
	}
	if finfo.Mode().Perm()&0077 != 0 {
		return Config{}, fmt.Errorf(
			"configuration file %s has insecure permissions %04o (must have no group or other access, e.g. 0600)",
			path, finfo.Mode().Perm(),
		)
	}

	var cfg Config
	if err := json.NewDecoder(f).Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("failed to parse configuration file %s: %w", path, err)
	}

	// Decode obfuscated passwords and check for duplicate (array, username) pairs.
	type arrayUser struct{ array, user string }
	seen := make(map[arrayUser]string) // (normalised array, lower username) -> alias
	for alias, cred := range cfg.Arrays {
		cred.Password = deobfuscatePassword(cred.Password)
		cfg.Arrays[alias] = cred

		key := arrayUser{normalizeArrayID(cred.Array), strings.ToLower(cred.Username)}
		if existing, ok := seen[key]; ok {
			return Config{}, fmt.Errorf(
				"configuration file %s contains duplicate credentials for user %q (entries %q and %q)",
				path, cred.Username, existing, alias,
			)
		}
		seen[key] = alias
	}

	return cfg, nil
}

// SaveToDir writes cfg to the configuration file in dir atomically (via a
// temp file + rename) and sets permissions to 0600.  Array passwords are
// obfuscated with base64 encoding before writing so they are not stored in
// plain text.
func SaveToDir(dir string, cfg Config) error {
	path := filepath.Join(dir, ConfigFileName)

	// Build an obfuscated copy of arrays — do not modify the caller's config.
	obfuscated := Config{Settings: cfg.Settings, Arrays: make(Store, len(cfg.Arrays))}
	for k, v := range cfg.Arrays {
		v.Password = obfuscatePassword(v.Password)
		obfuscated.Arrays[k] = v
	}

	data, err := json.MarshalIndent(obfuscated, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal credentials: %w", err)
	}

	// Write to a temp file in the same directory so rename is atomic.
	tmp, err := os.CreateTemp(dir, ".mcpserver-configuration-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	// Set restrictive permissions before writing any data.
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to set permissions on temp file: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write credentials: %w", err)
	}

	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

// hostname/IP.  Matching is case-insensitive and bracket-insensitive for IPv6
// (e.g. "::1" and "[::1]" are considered the same).  Returns false if no
// match is found.
//
// FindByArray matches against both the Array hostname field and the environment
// name (alias, e.g. "lab").  Hostname matches take priority over alias
// matches, so passing either "lab" or "lab-cluster.example.com" will
// find the same credential.
func (s Store) FindByArray(array string) (*ArrayCredential, bool) {
	key := normalizeArrayID(array)

	// First pass: match by the Array hostname field.
	for _, cred := range s {
		if normalizeArrayID(cred.Array) == key {
			c := cred
			return &c, true
		}
	}

	// Second pass: match by alias (the map key, e.g. "lab").
	for name, cred := range s {
		if normalizeArrayID(name) == key {
			c := cred
			return &c, true
		}
	}

	return nil, false
}

// FindByArrayAndUser looks up credentials matching both an array identifier and
// a username.  When username is empty it matches any username but returns
// ambiguous=true when multiple entries match the same array.
//
// Matching order: hostname first, then alias base (same as FindByArray).
func (s Store) FindByArrayAndUser(array, username string) (cred *ArrayCredential, found bool, ambiguous bool, usernames []string) {
	norm := normalizeArrayID(array)
	uLower := strings.ToLower(username)

	// Collect matches in two passes: hostname first, then alias.
	var matches []*ArrayCredential
	for _, entry := range s {
		if normalizeArrayID(entry.Array) == norm {
			if username == "" || strings.ToLower(entry.Username) == uLower {
				c := entry
				matches = append(matches, &c)
			}
		}
	}
	if len(matches) == 0 {
		for key, entry := range s {
			aliasNorm := normalizeArrayID(AliasBase(key))
			if aliasNorm == norm || normalizeArrayID(key) == norm {
				if username == "" || strings.ToLower(entry.Username) == uLower {
					c := entry
					matches = append(matches, &c)
				}
			}
		}
	}

	switch len(matches) {
	case 0:
		return nil, false, false, nil
	case 1:
		return matches[0], true, false, nil
	default:
		seen := make(map[string]bool)
		for _, m := range matches {
			if !seen[strings.ToLower(m.Username)] {
				seen[strings.ToLower(m.Username)] = true
				usernames = append(usernames, m.Username)
			}
		}
		return nil, false, true, usernames
	}
}

// normalizeArrayID returns a canonical form used only for identity comparison:
// lowercase, with IPv6 brackets stripped.
func normalizeArrayID(array string) string {
	s := strings.ToLower(strings.TrimSpace(array))
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return s
}

// AliasBase extracts the alias portion from a config key.  Composite keys use
// the format "alias/username" (e.g. "lab/alice"); this function returns
// "lab".  Plain keys (e.g. "lab") are returned as-is.
func AliasBase(key string) string {
	if i := strings.LastIndex(key, "/"); i >= 0 {
		return key[:i]
	}
	return key
}
