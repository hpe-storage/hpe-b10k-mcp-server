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

package sessionmgmt

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/credentials"
	"github.com/hpe-storage/hpe-b10k-mcp-server/encryption"
	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"

	"github.com/mark3labs/mcp-go/mcp"
)

// mockSessionSetter records the last SetSession call.
type mockSessionSetter struct {
	array   string
	session *SessionInfo
}

func (m *mockSessionSetter) SetSession(array string, session *SessionInfo) {
	m.array = array
	m.session = session
}

// mockSessionRemover records RemoveSession calls.
type mockSessionRemover struct {
	session *SessionInfo
	err     error
}

func (m *mockSessionRemover) RemoveSession(_ string) (*SessionInfo, error) {
	return m.session, m.err
}

// sealedCred builds a SealedArrayCredential with the given values for use in
// tests.  It fatally fails the test if the password cannot be sealed.
func sealedCred(t *testing.T, array, username, password string, verifyCert bool) credentials.SealedArrayCredential {
	t.Helper()
	sp, err := encryption.NewSealedPassword(password)
	if err != nil {
		t.Fatalf("failed to seal password: %v", err)
	}
	return credentials.SealedArrayCredential{
		Array:    array,
		Username: username,
		Password: sp,
		SSLConfiguration: credentials.SSLConfiguration{
			VerifyHostCertificate: verifyCert,
		},
	}
}

// ---------------------------------------------------------------------------
// handleConnect tests
// ---------------------------------------------------------------------------

func TestHandleConnect_NilCredFunc(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})
	_, err := handleConnect(req, &mockSessionSetter{}, nil, nil)
	if err == nil {
		t.Fatal("expected error for nil credFunc, got nil")
	}
	if !strings.Contains(err.Error(), "no credential source configured") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleConnect_MissingArrayParam(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{})
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return credentials.SealedArrayCredential{}, nil
	}
	_, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err == nil {
		t.Fatal("expected error for missing array parameter, got nil")
	}
	if !strings.Contains(err.Error(), "missing required parameter") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleConnect_InvalidArrayIdentifier(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "inv@lid!",
	})
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return credentials.SealedArrayCredential{}, nil
	}
	_, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err == nil {
		t.Fatal("expected error for invalid array identifier, got nil")
	}
	if !strings.Contains(err.Error(), "invalid array identifier") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleConnect_CredFuncErrorRedactsIP(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return credentials.SealedArrayCredential{}, fmt.Errorf("duplicate entry for 10.1.2.3")
	}
	_, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err == nil || strings.Contains(err.Error(), "10.1.2.3") {
		t.Errorf("expected redacted error, got %v", err)
	}
}

func TestHandleListConfiguredArrays_ErrorRedactsIP(t *testing.T) {
	_, err := handleListConfiguredArrays(func() ([]credentials.NamedCredential, error) {
		return nil, fmt.Errorf("bad entry for 10.1.2.3")
	})
	if err == nil || strings.Contains(err.Error(), "10.1.2.3") {
		t.Errorf("expected redacted error, got %v", err)
	}
}

func TestHandleConnect_CredFuncError(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return credentials.SealedArrayCredential{}, fmt.Errorf("array not found in config")
	}
	_, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err == nil {
		t.Fatal("expected error propagated from credFunc, got nil")
	}
	if !strings.Contains(err.Error(), "array not found") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleConnect_AuthFailure(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	// Strip the scheme and leading "//" to get host:port.
	host := strings.TrimPrefix(ts.URL, "https://")

	cred := sealedCred(t, host, "admin", "wrongpassword", false)
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	_, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err == nil {
		t.Fatal("expected authentication failure error, got nil")
	}
	if !strings.Contains(err.Error(), "authentication failed") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// browseOnlyResponse returns a minimal POST /api/v3/credentials response body
// in which every arrayPrivileges entry carries the "browse" role.
func browseOnlyResponse() []byte {
	return []byte(`{"arrayPrivileges":[{"role":"browse"}]}`)
}

// loginHandler returns an http.HandlerFunc that responds to
// POST /api/v3/credentials with status 201 and the given body, and to
// DELETE /api/v3/credentials with status 204.  All other requests get 404.
func loginHandler(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/credentials" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(body)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
}

func TestHandleConnect_Success(t *testing.T) {
	ts := httptest.NewTLSServer(loginHandler(browseOnlyResponse()))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	cred := sealedCred(t, host, "admin", "secret", false)
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	result, err := handleConnect(req, setter, credFunc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if setter.session == nil {
		t.Fatal("expected SetSession to be called")
	}
	if setter.session.StorageArray != host {
		t.Errorf("session StorageArray = %q, want %q", setter.session.StorageArray, host)
	}
	// Verify roles are populated from login response
	if len(setter.session.Roles) != 1 || setter.session.Roles[0] != "browse" {
		t.Errorf("session Roles = %v, want [browse]", setter.session.Roles)
	}
}

func TestHandleConnect_DoesNotExposeHost(t *testing.T) {
	ts := httptest.NewTLSServer(loginHandler(browseOnlyResponse()))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "myalias"})
	result, err := handleConnect(req, &mockSessionSetter{}, credFunc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := result.Content[0].(mcp.TextContent).Text
	if strings.Contains(text, "127.0.0.1") || strings.Contains(text, host) {
		t.Errorf("connect output exposes array host: %s", text)
	}
	if !strings.Contains(text, "myalias") || !strings.Contains(text, "admin") {
		t.Errorf("expected alias and username in output: %s", text)
	}
}

// certPEM encodes an *x509.Certificate as a PEM block for use as a pinned
// CACertPEM value in tests.
func certPEM(cert *x509.Certificate) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
}

// newTLSServerWithFreshCert starts an httptest TLS server using a freshly
// generated self-signed certificate for "127.0.0.1" rather than Go's shared
// built-in test certificate, so distinct servers created in the same test
// binary have distinguishable certificates for pinning tests.
func newTLSServerWithFreshCert(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}

	ts := httptest.NewUnstartedServer(handler)
	ts.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	ts.StartTLS()
	return ts
}

func TestHandleConnect_PinnedCACert_Success(t *testing.T) {
	ts := newTLSServerWithFreshCert(t, loginHandler(browseOnlyResponse()))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	for _, verifyCert := range []bool{false, true} {
		t.Run(fmt.Sprintf("verifyHostCertificate=%t", verifyCert), func(t *testing.T) {
			cred := sealedCred(t, host, "admin", "secret", verifyCert)
			cred.SSLConfiguration.CACertPEM = certPEM(ts.Certificate())
			credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
				return cred, nil
			}

			setter := &mockSessionSetter{}
			req := testutils.NewMockCallToolRequest(map[string]interface{}{
				"array": host,
			})
			result, err := handleConnect(req, setter, credFunc, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatal("expected non-nil result")
			}
			if setter.session == nil {
				t.Fatal("expected SetSession to be called")
			}
		})
	}
}

func TestHandleConnect_PinnedCACert_WrongCertRejected(t *testing.T) {
	ts := newTLSServerWithFreshCert(t, loginHandler(browseOnlyResponse()))
	defer ts.Close()
	other := newTLSServerWithFreshCert(t, loginHandler(browseOnlyResponse()))
	defer other.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	cred := sealedCred(t, host, "admin", "secret", false)
	// Pin to a different server's certificate; the handshake should fail.
	cred.SSLConfiguration.CACertPEM = certPEM(other.Certificate())
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	_, err := handleConnect(req, setter, credFunc, nil)
	if err == nil {
		t.Fatal("expected error connecting with mismatched pinned certificate")
	}
}

func TestHandleConnect_PinnedCACert_InvalidPEM(t *testing.T) {
	ts := httptest.NewTLSServer(loginHandler(browseOnlyResponse()))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	cred := sealedCred(t, host, "admin", "secret", false)
	cred.SSLConfiguration.CACertPEM = "not a valid certificate"
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	_, err := handleConnect(req, setter, credFunc, nil)
	if err == nil {
		t.Fatal("expected error for invalid pinned CA certificate")
	}
}

func TestHandleConnect_RolesPopulated_AuditUser_Rejected(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"audit"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "auditor", "secret", false)

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})
	_, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected audit-only user to be rejected")
	}
	if !strings.Contains(err.Error(), "disallowed role") {
		t.Errorf("expected disallowed role error, got: %v", err)
	}
}

func TestHandleConnect_RolesPopulated_BrowseAndAudit_Rejected(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"},{"role":"audit"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "user", "secret", false)

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})
	_, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected browse+audit user to be rejected (audit is disallowed)")
	}
	if !strings.Contains(err.Error(), "disallowed role") {
		t.Errorf("expected disallowed role error, got: %v", err)
	}
}

func TestHandleConnect_RolesPopulated_DuplicatesDeduped(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"},{"role":"browse"},{"role":"browse"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "user", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})
	_, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(setter.session.Roles) != 1 {
		t.Errorf("expected duplicate roles to be deduped, got: %v", setter.session.Roles)
	}
}

func TestHandleConnect_Success_UseStringMethod(t *testing.T) {
	ts := httptest.NewTLSServer(loginHandler(browseOnlyResponse()))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	cred := sealedCred(t, host, "admin", "secret", false)
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}
	settingsFunc := func() credentials.ServerSettings {
		return credentials.ServerSettings{UsePasswordStringMethod: true}
	}

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	result, err := handleConnect(req, setter, credFunc, settingsFunc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// TestHandleConnect_AliasUsesCanonicalArray verifies that when an alias is
// supplied as the array parameter, the session is stored under the canonical
// array hostname (cred.Array), not the alias.
func TestHandleConnect_AliasUsesCanonicalArray(t *testing.T) {
	ts := httptest.NewTLSServer(loginHandler(browseOnlyResponse()))
	defer ts.Close()

	canonicalHost := strings.TrimPrefix(ts.URL, "https://")
	alias := "my-alias"

	// cred.Array is the canonical hostname, but the caller passes an alias.
	cred := sealedCred(t, canonicalHost, "admin", "secret", false)
	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		return cred, nil
	}

	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": alias,
	})
	_, err := handleConnect(req, setter, credFunc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// SetSession is called with the alias as the key, but StorageArray is the
	// canonical hostname. The MCPServer.setSession implementation then stores
	// the session under the canonical key and records the alias mapping.
	if setter.session == nil {
		t.Fatal("expected SetSession to be called")
	}
	if setter.session.StorageArray != canonicalHost {
		t.Errorf("StorageArray = %q, want canonical %q", setter.session.StorageArray, canonicalHost)
	}
	if setter.array != alias {
		t.Errorf("SetSession key = %q, want alias %q", setter.array, alias)
	}
}

// ---------------------------------------------------------------------------
// Browse-only privilege enforcement tests
// ---------------------------------------------------------------------------

// trackingHandler wraps loginHandler and tracks whether a DELETE was received.
type trackingHandler struct {
	inner      http.Handler
	deleteSeen bool
}

func (h *trackingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete && r.URL.Path == "/api/v3/credentials" {
		h.deleteSeen = true
	}
	h.inner.ServeHTTP(w, r)
}

func TestHandleConnect_AllowedRoles_AllRolesBrowse(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"},{"role":"browse"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || setter.session == nil {
		t.Fatal("expected successful connect")
	}
}

func TestHandleConnect_AllowedRoles_SuperAllowed(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"super"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || setter.session == nil {
		t.Fatal("expected successful connect for super role")
	}
	if len(setter.session.Roles) != 1 || setter.session.Roles[0] != "super" {
		t.Errorf("session Roles = %v, want [super]", setter.session.Roles)
	}
}

func TestHandleConnect_AllowedRoles_BrowseAndSuper(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"},{"role":"super"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || setter.session == nil {
		t.Fatal("expected successful connect for browse+super")
	}
}

func TestHandleConnect_AllowedRoles_NonAllowedRole_Rejected(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"all"}]}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for disallowed role")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("unexpected error message: %v", err)
	}
	if !strings.Contains(err.Error(), `"all"`) {
		t.Errorf("error message should mention the offending role: %v", err)
	}
	if !strings.Contains(err.Error(), "No session was stored") {
		t.Errorf("error message should confirm no session was stored: %v", err)
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent after privilege check failure")
	}
}

func TestHandleConnect_AllowedRoles_MixedRoles_Rejected(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"},{"role":"edit"}]}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for mixed roles with disallowed role")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent after privilege check failure")
	}
}

func TestHandleConnect_AllowedRoles_EmptyBody_Rejected(t *testing.T) {
	th := &trackingHandler{inner: loginHandler(nil)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for empty response body")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("unexpected error message: %v", err)
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent")
	}
}

func TestHandleConnect_AllowedRoles_MalformedJSON_Rejected(t *testing.T) {
	body := []byte(`{not valid json}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("unexpected error message: %v", err)
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent")
	}
}

func TestHandleConnect_AllowedRoles_EmptyPrivileges_Rejected(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[]}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for empty arrayPrivileges")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("unexpected error message: %v", err)
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent")
	}
}

func TestHandleConnect_AllowedRoles_MissingPrivilegesField_Rejected(t *testing.T) {
	body := []byte(`{"key":"sometoken","userName":"admin"}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error for missing arrayPrivileges field")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("unexpected error message: %v", err)
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent")
	}
}

func TestHandleConnect_AllowedRoles_NilSettingsFunc_EnforcesCheck(t *testing.T) {
	// enforceAllowedRoles is always applied regardless of settings.
	body := []byte(`{"arrayPrivileges":[{"role":"all"}]}`)
	th := &trackingHandler{inner: loginHandler(body)}
	ts := httptest.NewTLSServer(th)
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "admin", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{"array": host})

	result, err := handleConnect(req, setter, func(a, u string) (credentials.SealedArrayCredential, error) { return cred, nil }, nil)
	if err == nil {
		t.Fatal("expected error when settingsFunc is nil and role is disallowed")
	}
	if result != nil {
		t.Error("expected nil result on privilege check failure")
	}
	if setter.session != nil {
		t.Error("SetSession must not be called when the privilege check fails")
	}
	if !th.deleteSeen {
		t.Error("expected logout (DELETE) to be sent")
	}
}

// ---------------------------------------------------------------------------
// handleListConfiguredArrays tests
// ---------------------------------------------------------------------------

func TestHandleListConfiguredArrays_NilListFunc(t *testing.T) {
	_, err := handleListConfiguredArrays(nil)
	if err == nil {
		t.Fatal("expected error for nil listFunc, got nil")
	}
	if !strings.Contains(err.Error(), "no credential source configured") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleListConfiguredArrays_ListFuncError(t *testing.T) {
	listFunc := func() ([]credentials.NamedCredential, error) {
		return nil, fmt.Errorf("credentials file not found")
	}
	_, err := handleListConfiguredArrays(listFunc)
	if err == nil {
		t.Fatal("expected error propagated from listFunc, got nil")
	}
	if !strings.Contains(err.Error(), "credentials file not found") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleListConfiguredArrays_Empty(t *testing.T) {
	listFunc := func() ([]credentials.NamedCredential, error) {
		return []credentials.NamedCredential{}, nil
	}
	result, err := handleListConfiguredArrays(listFunc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	if !strings.Contains(textContent.Text, "No arrays configured") {
		t.Errorf("expected 'No arrays configured' in output, got: %s", textContent.Text)
	}
}

func TestHandleListConfiguredArrays_WithArrays(t *testing.T) {
	listFunc := func() ([]credentials.NamedCredential, error) {
		return []credentials.NamedCredential{
			{
				Name:     "lab",
				Array:    "lab-array.example.com",
				Username: "admin",
				SSLConfiguration: credentials.SSLConfiguration{
					VerifyHostCertificate: false,
				},
			},
			{
				Name:     "prod",
				Array:    "prod.example.com",
				Username: "svcuser",
				SSLConfiguration: credentials.SSLConfiguration{
					VerifyHostCertificate: true,
				},
			},
		}, nil
	}

	result, err := handleListConfiguredArrays(listFunc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	text := textContent.Text

	for _, want := range []string{"lab", "admin", "prod", "svcuser"} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q in output, got: %s", want, text)
		}
	}
	for _, hidden := range []string{"lab-array.example.com", "prod.example.com"} {
		if strings.Contains(text, hidden) {
			t.Errorf("array hostname %q must not be exposed, got: %s", hidden, text)
		}
	}
	// verifyHostCertificate=true is reflected as "yes" in the output
	if !strings.Contains(text, "yes") {
		t.Errorf("expected 'yes' for verifyHostCertificate=true, got: %s", text)
	}
}

// ---------------------------------------------------------------------------
// RegisterSessionTools tests
// ---------------------------------------------------------------------------

func TestRegisterSessionTools_RegistersAllTools(t *testing.T) {
	mock := testutils.NewMockServer()
	RegisterSessionTools(mock, &mockSessionSetter{}, &mockSessionRemover{}, nil, nil, nil)

	if _, ok := mock.Tools["connect"]; !ok {
		t.Error("connect tool not registered")
	}
	if _, ok := mock.Tools["disconnect"]; !ok {
		t.Error("disconnect tool not registered")
	}
	if _, ok := mock.Tools["list-configured-arrays"]; !ok {
		t.Error("list-configured-arrays tool not registered")
	}
}

func TestRegisterSessionTools_ConnectHandlerNilCredFunc(t *testing.T) {
	mock := testutils.NewMockServer()
	RegisterSessionTools(mock, &mockSessionSetter{}, &mockSessionRemover{}, nil, nil, nil)

	handler := mock.Handlers["connect"]
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})
	_, err := handler(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for nil credFunc, got nil")
	}
	if !strings.Contains(err.Error(), "no credential source configured") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRegisterSessionTools_ListHandlerNilListFunc(t *testing.T) {
	mock := testutils.NewMockServer()
	RegisterSessionTools(mock, &mockSessionSetter{}, &mockSessionRemover{}, nil, nil, nil)

	handler := mock.Handlers["list-configured-arrays"]
	req := testutils.NewMockCallToolRequest(map[string]interface{}{})
	_, err := handler(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for nil listFunc, got nil")
	}
	if !strings.Contains(err.Error(), "no credential source configured") {
		t.Errorf("unexpected error: %v", err)
	}
}

// ---------------------------------------------------------------------------
// handleDisconnect tests
// ---------------------------------------------------------------------------

func TestHandleDisconnect_MissingArrayParam(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{})
	_, err := handleDisconnect(req, &mockSessionRemover{})
	if err == nil {
		t.Fatal("expected error for missing array parameter, got nil")
	}
	if !strings.Contains(err.Error(), "missing required parameter") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleDisconnect_InvalidArrayIdentifier(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "inv@lid!",
	})
	_, err := handleDisconnect(req, &mockSessionRemover{})
	if err == nil {
		t.Fatal("expected error for invalid array identifier, got nil")
	}
	if !strings.Contains(err.Error(), "invalid array identifier") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleDisconnect_NoSession(t *testing.T) {
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})
	remover := &mockSessionRemover{
		err: fmt.Errorf("no active session for array test-array. Please connect first"),
	}
	_, err := handleDisconnect(req, remover)
	if err == nil {
		t.Fatal("expected error for no active session, got nil")
	}
	if !strings.Contains(err.Error(), "no active session") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestHandleDisconnect_Success(t *testing.T) {
	var logoutReceived bool
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && r.URL.Path == "/api/v3/credentials" {
			logoutReceived = true
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")

	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	remover := &mockSessionRemover{
		session: &SessionInfo{
			StorageArray: host,
			HTTPClient:   ts.Client(),
		},
	}
	result, err := handleDisconnect(req, remover)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !logoutReceived {
		t.Error("expected DELETE /api/v3/credentials to be sent")
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	if !strings.Contains(textContent.Text, "Successfully disconnected") {
		t.Errorf("unexpected result text: %s", textContent.Text)
	}
}

func TestHandleDisconnect_LogoutRequestFails(t *testing.T) {
	// Use a server that is immediately closed so the HTTP request fails.
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	client := ts.Client()
	host := strings.TrimPrefix(ts.URL, "https://")
	ts.Close()

	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": host,
	})
	remover := &mockSessionRemover{
		session: &SessionInfo{
			StorageArray: host,
			HTTPClient:   client,
		},
	}
	result, err := handleDisconnect(req, remover)
	if err != nil {
		t.Fatalf("expected no error (graceful degradation), got: %v", err)
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	if !strings.Contains(textContent.Text, "removed locally") {
		t.Errorf("expected graceful degradation message, got: %s", textContent.Text)
	}
}

// ---------------------------------------------------------------------------
// handleConnect with username tests
// ---------------------------------------------------------------------------

func TestHandleConnect_WithUsername(t *testing.T) {
	body := []byte(`{"arrayPrivileges":[{"role":"browse"}]}`)
	ts := httptest.NewTLSServer(loginHandler(body))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cred := sealedCred(t, host, "alice", "secret", false)
	setter := &mockSessionSetter{}
	req := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":    host,
		"username": "alice",
	})

	credFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
		if username != "alice" {
			return credentials.SealedArrayCredential{}, fmt.Errorf("unknown user: %s", username)
		}
		return cred, nil
	}

	result, err := handleConnect(req, setter, credFunc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if setter.session == nil {
		t.Fatal("expected session to be set")
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	if !strings.Contains(textContent.Text, "as alice") {
		t.Errorf("expected success message to mention username, got: %s", textContent.Text)
	}
}
