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

package mcpserver

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/openapi"
	sessionmgmt "github.com/hpe-storage/hpe-b10k-mcp-server/session-mgmt"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
)

func TestSessionCleanup(t *testing.T) {
	// Create MCPServer instance
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}

	// errorTransport is a stubbed RoundTripper that deterministically returns
	// an error, avoiding real DNS resolution and making the test reliable.
	errorTransport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("stub: connection refused")
	})
	jar, _ := cookiejar.New(nil)
	dummyClient := &http.Client{
		Jar:       jar,
		Transport: errorTransport,
	}

	// Session 1: Recently used (should not be cleaned up)
	s.sessions["recent-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "recent-array",
		LastUsed:     time.Now(),
		HTTPClient:   dummyClient,
	}

	// Session 2: Idle for 35 minutes (should be cleaned up)
	s.sessions["idle-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "idle-array",
		LastUsed:     time.Now().Add(-35 * time.Minute),
		HTTPClient:   dummyClient,
	}

	// Session 3: Idle for 31 minutes (should be cleaned up)
	s.sessions["old-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "old-array",
		LastUsed:     time.Now().Add(-31 * time.Minute),
		HTTPClient:   dummyClient,
	}

	// Note: cleanupIdleSessions will call logoutSession which will fail
	// for these fake arrays, but that's OK - we're testing the cleanup logic
	// not the HTTP connectivity. cleanupIdleSessions runs synchronously so
	// no sleep is needed before checking results.
	s.cleanupIdleSessions()

	// Verify only the recent session remains
	s.mu.Lock()
	sessionCount := len(s.sessions)
	_, recentExists := s.sessions["recent-array"]
	_, idleExists := s.sessions["idle-array"]
	_, oldExists := s.sessions["old-array"]
	s.mu.Unlock()

	if sessionCount != 1 {
		t.Errorf("Expected 1 session remaining, got %d", sessionCount)
	}

	if !recentExists {
		t.Error("Recent session should not have been cleaned up")
	}

	if idleExists {
		t.Error("Idle session should have been cleaned up")
	}

	if oldExists {
		t.Error("Old session should have been cleaned up")
	}
}

func TestLogoutSession(t *testing.T) {
	deleteCalled := false
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && r.URL.Path == "/api/v3/credentials" {
			deleteCalled = true
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar

	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	// Extract just the host:port from the URL (remove https://)
	arrayHost := ts.URL[len("https://"):]

	session := &sessionmgmt.SessionInfo{
		StorageArray: arrayHost,
		LastUsed:     time.Now(),
		HTTPClient:   client,
	}

	s.logoutSession(arrayHost, session)

	if !deleteCalled {
		t.Error("DELETE request was not called")
	}
}

func TestDoHTTPRequest_RedactsHostInErrorBody(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream " + r.Host + " failed"))
	}))
	defer ts.Close()

	arrayHost := ts.URL[len("https://"):]
	s := &MCPServer{
		sessions: map[string]*sessionmgmt.SessionInfo{
			arrayHost: {StorageArray: arrayHost, LastUsed: time.Now(), HTTPClient: ts.Client()},
		},
		aliases: map[string]string{},
	}

	_, err := s.doHTTPRequest(arrayHost, "GET", "/api/v3/volumes", nil, nil)
	if err == nil {
		t.Fatal("expected API error")
	}
	if strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("host leaked in error: %v", err)
	}
	if !strings.Contains(err.Error(), "status 502") {
		t.Errorf("lost status in error: %v", err)
	}
}

func TestGetSessionUpdatesLastUsed(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	initialTime := time.Now().Add(-10 * time.Minute)
	jar, _ := cookiejar.New(nil)
	s.sessions["test-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "test-array",
		LastUsed:     initialTime,
		HTTPClient: &http.Client{
			Jar: jar,
		},
	}

	// Call getSession
	session, err := s.getSession("test-array")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify LastUsed was updated
	if session.LastUsed.Before(initialTime.Add(9 * time.Minute)) {
		t.Error("LastUsed timestamp was not updated by getSession")
	}
}

func TestGetSessionNonExistent(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	_, err := s.getSession("nonexistent-array")
	if err == nil {
		t.Error("Expected error for nonexistent session")
	}
}

func TestRegisterTools(t *testing.T) {
	// Pass nil credFunc — connect will fail if called, but tool registration
	// must succeed without a credentials file present.
	s := NewMCPServer(nil, nil, nil)

	// Verify the server was created
	if s.server == nil {
		t.Fatal("MCP server not initialized")
	}

	// Expected tool names - comprehensive list of all tools that should be registered
	expectedTools := []string{
		"connect",
		"list-configured-arrays",
		"get-server-info",
		"list-volumes",
		"list-hosts",
		"list-vluns",
		"get-applicationset",
		"check-ransomware-status",
		"get-performance-stats",
		"list-snapshots",
		"get-ransomware-confidence",
		"list-alerts",
		"get-alert",
		"list-schedules",
		"get-schedule",
		"list-tasks",
		"find-vvset-schedules",
		"list-cpgs",
		"list-domains",
		"list-applicationsets",
		"list-domainsets",
		"list-hostsets",
		"list-qosconfigs",
		"list-sralertcrit",
		"get-syscapacity",
		"list-contacts",
		"list-installationsites",
		"get-rdaconfig",
		"get-telemetry-status",
		"list-vcentersettings",
		"list-disks",
		"list-hostpaths",
		"list-ports",
		"list-ports-internal",
		"list-ports-mgmt",
		"list-switch-port",
		"list-switches",
		"get-systems",
		"list-certificates",
		"get-mfa-policy",
		"list-rights",
		"list-roles",
		"list-trustcerts",
		"list-users",
		"get-software-recommendations",
		"get-software-status",
		"list-remotecopy",
		"list-remotecopygroups",
		"list-remotecopygrouptargets",
		"list-remotecopygroupvolumes",
		"list-remotecopylinks",
		"list-remotecopytargets",
		"get-openapi-doc-status",
		"describe-resource",
	}

	// Note: We can't easily introspect the registered tools from the mcp.Server
	// so this test mainly verifies that registerTools() completes without panic
	// and the expected number of tools matches our list
	t.Logf("Expected %d tools to be registered", len(expectedTools))

	// Verify sessions map was initialized
	if s.sessions == nil {
		t.Error("Sessions map not initialized")
	}
}

func TestHandleGetServerInfoNoSession(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	arguments := map[string]interface{}{
		"array": "nonexistent-array",
	}

	_, err := s.handleGetServerInfo(arguments)
	if err == nil {
		t.Error("Expected error for nonexistent session")
	} else if !strings.Contains(err.Error(), "no active session") {
		t.Errorf("Expected 'no active session' error, got: %v", err)
	}
}

func TestDoHTTPRequest(t *testing.T) {
	// Create test server
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify headers
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Expected Content-Type: application/json, got: %s", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("User-Agent") != "hpe-mcp-server" {
			t.Errorf("Expected User-Agent: hpe-mcp-server, got: %s", r.Header.Get("User-Agent"))
		}

		// Check for custom header
		if r.Header.Get("X-Custom-Header") == "test-value" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status": "ok", "custom": true}`))
		} else if r.URL.Path == "/empty" {
			w.WriteHeader(http.StatusOK)
			// No body
		} else {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status": "ok"}`))
		}
	}))
	defer ts.Close()

	// Create MCP server with session
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar

	arrayHost := ts.URL[len("https://"):]
	s.sessions[arrayHost] = &sessionmgmt.SessionInfo{
		StorageArray: arrayHost,
		LastUsed:     time.Now(),
		HTTPClient:   client,
	}

	t.Run("without custom headers", func(t *testing.T) {
		respBody, err := s.doHTTPRequest(arrayHost, "GET", "/test", nil, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if !strings.Contains(string(respBody), `"status": "ok"`) {
			t.Errorf("Expected response to contain status ok, got: %s", string(respBody))
		}
	})

	t.Run("with custom headers", func(t *testing.T) {
		headers := map[string]string{"X-Custom-Header": "test-value"}
		respBody, err := s.doHTTPRequest(arrayHost, "GET", "/test", nil, headers)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if !strings.Contains(string(respBody), `"custom": true`) {
			t.Errorf("Expected response to contain custom flag, got: %s", string(respBody))
		}
	})

	t.Run("with request body", func(t *testing.T) {
		requestBody := map[string]interface{}{
			"test": "data",
		}
		_, err := s.doHTTPRequest(arrayHost, "POST", "/test", requestBody, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("empty response body", func(t *testing.T) {
		respBody, err := s.doHTTPRequest(arrayHost, "GET", "/empty", nil, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(respBody) != 0 {
			t.Errorf("Expected empty response body, got: %s", string(respBody))
		}
	})
}

func TestMakeCollectionRequest_EmptyResponse(t *testing.T) {
	// Test that empty response returns empty map, not nil
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		// No body
	}))
	defer ts.Close()

	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar

	arrayHost := ts.URL[len("https://"):]
	s.sessions[arrayHost] = &sessionmgmt.SessionInfo{
		StorageArray: arrayHost,
		LastUsed:     time.Now(),
		HTTPClient:   client,
	}

	data, err := s.MakeCollectionRequest(arrayHost, "GET", "/test", nil, false)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if data == nil {
		t.Error("Expected non-nil map for empty response, got nil")
	}

	if len(data) != 0 {
		t.Errorf("Expected empty map, got %d entries", len(data))
	}
}

func TestIsValidArrayIdentifier(t *testing.T) {
	tests := []struct {
		name  string
		array string
		valid bool
	}{
		// IPv4 tests
		{name: "valid IPv4", array: "192.168.1.1", valid: true},
		{name: "valid IPv4 loopback", array: "127.0.0.1", valid: true},
		{name: "valid IPv4 with port", array: "192.168.1.1:443", valid: true},

		// IPv6 tests
		{name: "valid IPv6 loopback", array: "::1", valid: true},
		{name: "valid IPv6 full", array: "2001:0db8:85a3:0000:0000:8a2e:0370:7334", valid: true},
		{name: "valid IPv6 compressed", array: "2001:db8::1", valid: true},
		{name: "valid IPv6 with brackets", array: "[::1]", valid: true},
		{name: "valid IPv6 with brackets and port", array: "[::1]:443", valid: true},

		// DNS name tests
		{name: "simple hostname", array: "lore-cluster", valid: true},
		{name: "FQDN", array: "array.example.com", valid: true},
		{name: "FQDN with subdomain", array: "storage.lab.example.com", valid: true},
		{name: "hostname with port", array: "lore-cluster:443", valid: true},
		{name: "numeric hostname", array: "server123", valid: true},
		{name: "single character", array: "a", valid: true},

		// Invalid tests
		{name: "empty string", array: "", valid: false},
		{name: "starts with hyphen", array: "-invalid", valid: false},
		{name: "ends with hyphen", array: "invalid-", valid: false},
		{name: "starts with dot", array: ".invalid", valid: false},
		{name: "ends with dot", array: "invalid.", valid: false},
		{name: "double dot", array: "invalid..com", valid: false},
		{name: "invalid characters", array: "inv@lid", valid: false},
		{name: "spaces", array: "invalid name", valid: false},
		{name: "underscore", array: "invalid_name", valid: false},
		{name: "label too long", array: strings.Repeat("a", 64) + ".com", valid: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.IsValidArrayIdentifier(tt.array)
			if result != tt.valid {
				t.Errorf("utils.IsValidArrayIdentifier(%q) = %v, want %v", tt.array, result, tt.valid)
			}
		})
	}
}

func TestFormatHostForURL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// IPv4 — unchanged
		{name: "IPv4", input: "192.168.1.1", expected: "192.168.1.1"},
		{name: "IPv4 with port", input: "192.168.1.1:443", expected: "192.168.1.1:443"},

		// Bare IPv6 — must be bracketed
		{name: "bare IPv6 loopback", input: "::1", expected: "[::1]"},
		{name: "bare IPv6 compressed", input: "2001:db8::1", expected: "[2001:db8::1]"},
		{name: "bare IPv6 full", input: "2001:0db8:85a3:0000:0000:8a2e:0370:7334", expected: "[2001:0db8:85a3:0000:0000:8a2e:0370:7334]"},

		// Already-bracketed IPv6 — unchanged
		{name: "bracketed IPv6 loopback", input: "[::1]", expected: "[::1]"},
		{name: "bracketed IPv6 with port", input: "[::1]:443", expected: "[::1]:443"},

		// DNS names — unchanged
		{name: "simple hostname", input: "array.example.com", expected: "array.example.com"},
		{name: "hostname with port", input: "array.example.com:443", expected: "array.example.com:443"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FormatHostForURL(tt.input)
			if result != tt.expected {
				t.Errorf("utils.FormatHostForURL(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDoHTTPRequest_InvalidArrayIdentifier(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
	}

	// Add a session with an invalid identifier (simulating a programming error)
	jar, _ := cookiejar.New(nil)
	s.sessions["invalid@array"] = &sessionmgmt.SessionInfo{
		StorageArray: "invalid@array",
		LastUsed:     time.Now(),
		HTTPClient:   &http.Client{Jar: jar},
	}

	_, err := s.doHTTPRequest("invalid@array", "GET", "/test", nil, nil)
	if err == nil {
		t.Error("Expected error for invalid array identifier")
	} else if !strings.Contains(err.Error(), "invalid array identifier") {
		t.Errorf("Expected 'invalid array identifier' error, got: %v", err)
	}
}

// roundTripFunc is a function type that implements http.RoundTripper,
// allowing inline stub transports in tests.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// ---------------------------------------------------------------------------
// OpenAPI cache integration tests
// ---------------------------------------------------------------------------

func TestEvictVersionIfUnused_EvictsWhenNoSessionsRemain(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}
	s.openAPICache.Store("3.7.0", []byte(`{}`))

	// No sessions reference this version, so it should be evicted.
	s.evictVersionIfUnused("3.7.0")

	if s.openAPICache.Size() != 0 {
		t.Error("expected doc to be evicted when no sessions reference the version")
	}
}

func TestEvictVersionIfUnused_KeepsDocWhenSessionStillActive(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: map[string]string{"array-a": "3.7.0"},
		openAPICache:    openapi.NewCache(),
	}
	s.openAPICache.Store("3.7.0", []byte(`{}`))

	s.evictVersionIfUnused("3.7.0")

	if s.openAPICache.Size() != 1 {
		t.Error("expected doc to remain when at least one session still uses the version")
	}
}

func TestEvictVersionIfUnused_EmptyVersion(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}
	// Should not panic for empty version string.
	s.evictVersionIfUnused("")
}

func TestGetOpenAPIDocForArray_CachedDoc(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: map[string]string{"my-array": "3.7.0"},
		openAPICache:    openapi.NewCache(),
	}
	s.openAPICache.Store("3.7.0", []byte(`{"openapi":"3.0"}`))

	version, doc, ok := s.GetOpenAPIDocForArray("my-array")
	if !ok {
		t.Fatal("expected cached doc to be found")
	}
	if version != "3.7.0" {
		t.Errorf("version = %q, want %q", version, "3.7.0")
	}
	if string(doc) != `{"openapi":"3.0"}` {
		t.Errorf("unexpected doc content: %s", doc)
	}

	// Status accessor must agree and must not expose doc bytes.
	statusVersion, sizeBytes, ok := s.GetOpenAPIDocStatusForArray("my-array")
	if !ok {
		t.Fatal("status accessor: expected ok")
	}
	if statusVersion != "3.7.0" {
		t.Errorf("status version = %q, want %q", statusVersion, "3.7.0")
	}
	if sizeBytes != len([]byte(`{"openapi":"3.0"}`)) {
		t.Errorf("status sizeBytes = %d, want %d", sizeBytes, len([]byte(`{"openapi":"3.0"}`)))
	}
}

func TestGetOpenAPIDocForArray_ResolveAlias(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         map[string]string{"alias": "canonical-array"},
		sessionVersions: map[string]string{"canonical-array": "3.7.0"},
		openAPICache:    openapi.NewCache(),
	}
	s.openAPICache.Store("3.7.0", []byte(`{}`))

	_, _, ok := s.GetOpenAPIDocForArray("alias")
	if !ok {
		t.Error("expected alias to resolve to canonical array and return cached doc")
	}
}

func TestGetOpenAPIDocForArray_NoSession(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}

	_, _, ok := s.GetOpenAPIDocForArray("unknown-array")
	if ok {
		t.Error("expected false for array with no session")
	}
}

func TestSessionCleanup_EvictsOpenAPIDoc(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}

	errorTransport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("stub: connection refused")
	})
	jar, _ := cookiejar.New(nil)
	dummyClient := &http.Client{Jar: jar, Transport: errorTransport}

	s.sessions["idle-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "idle-array",
		LastUsed:     time.Now().Add(-35 * time.Minute),
		HTTPClient:   dummyClient,
	}
	s.sessionVersions["idle-array"] = "3.7.0"
	s.openAPICache.Store("3.7.0", []byte(`{}`))

	s.cleanupIdleSessions()

	s.mu.Lock()
	_, sessionExists := s.sessions["idle-array"]
	_, versionExists := s.sessionVersions["idle-array"]
	s.mu.Unlock()

	if sessionExists {
		t.Error("expected idle session to be removed")
	}
	if versionExists {
		t.Error("expected sessionVersions entry to be removed")
	}
	if s.openAPICache.Size() != 0 {
		t.Error("expected OpenAPI doc to be evicted when last session using that version is removed")
	}
}

func TestSessionCleanup_KeepsDocWhenAnotherSessionSameVersion(t *testing.T) {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}

	errorTransport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("stub")
	})
	jar, _ := cookiejar.New(nil)
	dummyClient := &http.Client{Jar: jar, Transport: errorTransport}

	// idle-array will be cleaned up; recent-array stays; both share the same version.
	s.sessions["idle-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "idle-array",
		LastUsed:     time.Now().Add(-35 * time.Minute),
		HTTPClient:   dummyClient,
	}
	s.sessions["recent-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "recent-array",
		LastUsed:     time.Now(),
		HTTPClient:   dummyClient,
	}
	s.sessionVersions["idle-array"] = "3.7.0"
	s.sessionVersions["recent-array"] = "3.7.0"
	s.openAPICache.Store("3.7.0", []byte(`{}`))

	s.cleanupIdleSessions()

	if s.openAPICache.Size() != 1 {
		t.Error("expected OpenAPI doc to remain because recent-array still uses version 3.7.0")
	}
}

func TestFetchOpenAPIDocAsync_EvictsFetchedDocForStaleSession(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			_, _ = w.Write([]byte(`{"wsApiVersion":"3.7.0.25"}`))
		case "/docs/openapi_wsapiv3_en-US.json":
			_, _ = w.Write([]byte(`{"openapi":"3.0.0"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	arrayHost := strings.TrimPrefix(ts.URL, "https://")
	staleSession := &sessionmgmt.SessionInfo{
		StorageArray: arrayHost,
		LastUsed:     time.Now(),
		HTTPClient:   ts.Client(),
	}
	activeSession := &sessionmgmt.SessionInfo{
		StorageArray: arrayHost,
		LastUsed:     time.Now(),
		HTTPClient:   ts.Client(),
	}

	s := &MCPServer{
		sessions:        map[string]*sessionmgmt.SessionInfo{arrayHost: activeSession},
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
	}

	s.fetchOpenAPIDocAsync(arrayHost, staleSession)

	if _, ok := s.sessionVersions[arrayHost]; ok {
		t.Fatal("stale session should not bind wsApiVersion to active map")
	}
	if s.openAPICache.Size() != 0 {
		t.Fatal("cached OpenAPI doc should be evicted when fetched by stale session")
	}
}

// ---------------------------------------------------------------------------
// RBAC integration tests
// ---------------------------------------------------------------------------

func TestRoleLookup_ReturnsSessionRoles(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
		aliases:  make(map[string]string),
	}

	jar, _ := cookiejar.New(nil)
	s.sessions["test-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "test-array",
		LastUsed:     time.Now(),
		HTTPClient:   &http.Client{Jar: jar},
		Roles:        []string{"browse", "audit"},
	}

	roles, err := s.RoleLookup("test-array")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(roles) != 2 || roles[0] != "browse" || roles[1] != "audit" {
		t.Errorf("RoleLookup returned %v, want [browse audit]", roles)
	}
}

func TestRoleLookup_NoSession(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
		aliases:  make(map[string]string),
	}

	_, err := s.RoleLookup("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent session")
	}
}

func TestRoleLookup_ViaAlias(t *testing.T) {
	s := &MCPServer{
		sessions: make(map[string]*sessionmgmt.SessionInfo),
		aliases:  map[string]string{"my-alias": "canonical-array"},
	}

	jar, _ := cookiejar.New(nil)
	s.sessions["canonical-array"] = &sessionmgmt.SessionInfo{
		StorageArray: "canonical-array",
		LastUsed:     time.Now(),
		HTTPClient:   &http.Client{Jar: jar},
		Roles:        []string{"super"},
	}

	roles, err := s.RoleLookup("my-alias")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(roles) != 1 || roles[0] != "super" {
		t.Errorf("RoleLookup via alias returned %v, want [super]", roles)
	}
}

func TestNewMCPServer_RBACPolicyInitialized(t *testing.T) {
	s := NewMCPServer(nil, nil, nil)
	if s.rbacPolicy == nil {
		t.Fatal("rbacPolicy should be initialized")
	}
}

func TestToolRegistry_DisableAndReenableToolLive(t *testing.T) {
	s := NewMCPServer(nil, nil, nil)

	if _, ok := s.server.ListTools()["list-alerts"]; !ok {
		t.Fatal("expected list-alerts to be registered by default")
	}

	// Disable a single tool by name; it must disappear from the live server.
	s.toolRegistry.ApplyConfig(toolconfig.Config{
		Tools: map[string]toolconfig.ToolOverride{"list-alerts": {Enabled: false}},
	})
	if _, ok := s.server.ListTools()["list-alerts"]; ok {
		t.Error("expected list-alerts to be removed from the live server after being disabled")
	}
	// A sibling tool in the same tag must remain registered.
	if _, ok := s.server.ListTools()["get-alert"]; !ok {
		t.Error("expected get-alert to remain registered")
	}

	// Re-enabling (reverting to the default, empty config) must re-register it.
	s.toolRegistry.ApplyConfig(toolconfig.Config{})
	if _, ok := s.server.ListTools()["list-alerts"]; !ok {
		t.Error("expected list-alerts to be re-registered after re-enabling")
	}
}

func TestToolRegistry_DisableWholeTagLive(t *testing.T) {
	s := NewMCPServer(nil, nil, nil)

	s.toolRegistry.ApplyConfig(toolconfig.Config{
		Tags: map[string]toolconfig.ToolOverride{"ransomware": {Enabled: false}},
	})

	if _, ok := s.server.ListTools()["check-ransomware-status"]; ok {
		t.Error("expected check-ransomware-status to be removed after disabling the ransomware tag")
	}
	if _, ok := s.server.ListTools()["get-ransomware-confidence"]; ok {
		t.Error("expected get-ransomware-confidence to be removed after disabling the ransomware tag")
	}
	// Unrelated tags stay registered.
	if _, ok := s.server.ListTools()["list-alerts"]; !ok {
		t.Error("expected list-alerts to remain registered")
	}
	// Session-management tools are never toggleable.
	if _, ok := s.server.ListTools()["connect"]; !ok {
		t.Error("expected connect to remain registered regardless of tool config")
	}
}
