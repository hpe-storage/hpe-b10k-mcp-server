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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/alerts"
	"github.com/hpe-storage/hpe-b10k-mcp-server/appsets"
	"github.com/hpe-storage/hpe-b10k-mcp-server/auditlog"
	"github.com/hpe-storage/hpe-b10k-mcp-server/credentials"
	csusw "github.com/hpe-storage/hpe-b10k-mcp-server/csu-sw"
	"github.com/hpe-storage/hpe-b10k-mcp-server/dataprotection"
	"github.com/hpe-storage/hpe-b10k-mcp-server/eventlog"
	"github.com/hpe-storage/hpe-b10k-mcp-server/fileservices"
	"github.com/hpe-storage/hpe-b10k-mcp-server/hardware"
	"github.com/hpe-storage/hpe-b10k-mcp-server/openapi"
	"github.com/hpe-storage/hpe-b10k-mcp-server/ransomware"
	"github.com/hpe-storage/hpe-b10k-mcp-server/rbac"
	"github.com/hpe-storage/hpe-b10k-mcp-server/replication"
	"github.com/hpe-storage/hpe-b10k-mcp-server/security"
	sessionmgmt "github.com/hpe-storage/hpe-b10k-mcp-server/session-mgmt"
	"github.com/hpe-storage/hpe-b10k-mcp-server/storage"
	"github.com/hpe-storage/hpe-b10k-mcp-server/support"
	"github.com/hpe-storage/hpe-b10k-mcp-server/system"
	"github.com/hpe-storage/hpe-b10k-mcp-server/systemreporter"
	"github.com/hpe-storage/hpe-b10k-mcp-server/tasks"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolregistry"
	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/hpe-storage/hpe-b10k-mcp-server/vcenter"
	"github.com/hpe-storage/hpe-b10k-mcp-server/version"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const MaxResponseSize = 100 * 1024 * 1024 // 100MB
const MaxErrorBodySize = 2 * 1024         // 2KB truncation limit for error messages

// NewCredentialFunc starts a watched credentials store rooted at the binary's
// directory and returns a CredentialFunc, ListFunc, and SettingsFunc backed by
// it.  The server always starts successfully; a missing or invalid credentials
// file is reported when the connect tool is actually called.
func NewCredentialFunc() (sessionmgmt.CredentialFunc, sessionmgmt.ListFunc, sessionmgmt.SettingsFunc) {
	dir, err := credentials.BinaryDir()
	if err != nil {
		errFunc := func(array, username string) (credentials.SealedArrayCredential, error) {
			return credentials.SealedArrayCredential{}, fmt.Errorf("cannot determine binary directory: %v", err)
		}
		listErr := func() ([]credentials.NamedCredential, error) {
			return nil, fmt.Errorf("cannot determine binary directory: %v", err)
		}
		return errFunc, listErr, nil
	}
	ws := credentials.NewWatchedStore(dir)
	return ws.Credential, ws.ListArrays, ws.Settings
}

// MCPServer represents the HPE Alletra Storage MCP server
type MCPServer struct {
	server          *server.MCPServer
	sessions        map[string]*sessionmgmt.SessionInfo
	aliases         map[string]string // alias/input key → canonical StorageArray key
	sessionVersions map[string]string // canonicalArray → wsApiVersion (under mu)
	openAPICache    *openapi.Cache
	credFunc        sessionmgmt.CredentialFunc
	listFunc        sessionmgmt.ListFunc
	settingsFunc    sessionmgmt.SettingsFunc
	rbacPolicy      *rbac.Policy
	toolRegistry    *toolregistry.Registry
	toolConfig      *toolconfig.WatchedConfig
	mu              sync.Mutex
}

// RoleLookup returns the RBAC roles for the session identified by array.
func (s *MCPServer) RoleLookup(array string) ([]string, error) {
	session, err := s.getSession(array)
	if err != nil {
		return nil, err
	}
	return session.Roles, nil
}

// getSession retrieves session info for an array.  It tries a direct key
// lookup first, then falls back to an alias map populated when sessions are
// created, so callers can use either an alias or the canonical hostname
// interchangeably after connecting.
func (s *MCPServer) getSession(array string) (*sessionmgmt.SessionInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := array
	if canonical, ok := s.aliases[array]; ok {
		key = canonical
	}

	session, ok := s.sessions[key]
	if !ok {
		return nil, fmt.Errorf("no active session for array %s. Please connect first", array)
	}

	session.LastUsed = time.Now()
	return session, nil
}

// setSession stores session info for an array.  The session is keyed by
// session.StorageArray (canonical hostname).  If the caller-supplied key
// differs (i.e. it is an alias), an alias→canonical mapping is also stored
// so that getSession resolves either form.
func (s *MCPServer) setSession(array string, session *sessionmgmt.SessionInfo) {
	canonical := session.StorageArray

	// Extract existing session (if any) and store new session atomically.
	s.mu.Lock()
	existingSession, exists := s.sessions[canonical]
	s.sessions[canonical] = session
	if array != canonical {
		s.aliases[array] = canonical
	}
	// Evict the old version mapping if we are replacing an existing session.
	var oldVersion string
	if exists {
		oldVersion = s.sessionVersions[canonical]
		delete(s.sessionVersions, canonical)
	}
	s.mu.Unlock()

	if oldVersion != "" {
		s.evictVersionIfUnused(oldVersion)
	}

	// Logout from old session without holding the lock.
	if exists {
		s.logoutSession(canonical, existingSession)
	}

	// Async: fetch the OpenAPI doc for this array; bind version to session
	// only if the session is still the one we just stored.
	go s.fetchOpenAPIDocAsync(canonical, session)
}

// SetSession implements SessionSetter interface for session-mgmt package
func (s *MCPServer) SetSession(array string, session *sessionmgmt.SessionInfo) {
	s.setSession(array, session)
}

// RemoveSession implements SessionRemover interface for session-mgmt package.
// It removes the session (and associated aliases and OpenAPI cache entries) and
// returns the removed SessionInfo so the caller can send a logout request.
func (s *MCPServer) RemoveSession(array string) (*sessionmgmt.SessionInfo, error) {
	s.mu.Lock()

	key := array
	if canonical, ok := s.aliases[array]; ok {
		key = canonical
	}

	session, ok := s.sessions[key]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("no active session for array %s. Please connect first", array)
	}

	delete(s.sessions, key)
	version := s.sessionVersions[key]
	delete(s.sessionVersions, key)

	// Remove any aliases pointing to this canonical key.
	for alias, canonical := range s.aliases {
		if canonical == key {
			delete(s.aliases, alias)
		}
	}
	s.mu.Unlock()

	if version != "" {
		s.evictVersionIfUnused(version)
	}

	return session, nil
}

// startSessionCleanup launches a goroutine to periodically remove idle sessions
func (s *MCPServer) startSessionCleanup() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			s.cleanupIdleSessions()
		}
	}()
}

// cleanupIdleSessions removes sessions idle for more than 30 minutes
func (s *MCPServer) cleanupIdleSessions() {
	idleTimeout := 30 * time.Minute
	now := time.Now()

	// Find and remove expired sessions while holding the lock
	var expiredSessions []struct {
		array    string
		session  *sessionmgmt.SessionInfo
		idleTime time.Duration
		version  string
	}

	s.mu.Lock()
	for array, session := range s.sessions {
		if now.Sub(session.LastUsed) > idleTimeout {
			expiredSessions = append(expiredSessions, struct {
				array    string
				session  *sessionmgmt.SessionInfo
				idleTime time.Duration
				version  string
			}{array, session, now.Sub(session.LastUsed), s.sessionVersions[array]})
			delete(s.sessions, array)
			delete(s.sessionVersions, array)
			// Remove any aliases pointing to this canonical key.
			for alias, canonical := range s.aliases {
				if canonical == array {
					delete(s.aliases, alias)
				}
			}
		}
	}
	s.mu.Unlock()

	// Logout from expired sessions and evict unused cache docs (without holding the lock)
	for _, expired := range expiredSessions {
		s.logoutSession(expired.array, expired.session)
		if expired.version != "" {
			s.evictVersionIfUnused(expired.version)
		}
		log.Printf("Removed idle session for array %s (idle for %v)", expired.array, expired.idleTime)
	}
}

// fetchOpenAPIDocAsync fetches the OpenAPI document for the array in the
// background.  Once the fetch completes successfully, the wsApiVersion is
// associated with the session only if that session is still the active one,
// preventing stale writes after reconnects or evictions.
func (s *MCPServer) fetchOpenAPIDocAsync(canonical string, session *sessionmgmt.SessionInfo) {
	version, err := openapi.FetchForArray(s.openAPICache, canonical, session.HTTPClient)
	if err != nil {
		log.Printf("failed to cache OpenAPI doc for %s: %v", canonical, err)
		return
	}

	s.mu.Lock()
	active := s.sessions[canonical] == session
	if active {
		s.sessionVersions[canonical] = version
	}
	s.mu.Unlock()

	if !active {
		s.evictVersionIfUnused(version)
		return
	}

	if doc, ok := s.openAPICache.Get(version); ok {
		log.Printf("cached OpenAPI doc for %s (wsApiVersion: %s, size: %.1f KB)",
			canonical, version, float64(len(doc))/1024)
	} else {
		log.Printf("cached OpenAPI doc for %s (wsApiVersion: %s)", canonical, version)
	}
}

// evictVersionIfUnused removes the cached OpenAPI doc for version if no
// remaining active session references it.  Must be called without s.mu held.
func (s *MCPServer) evictVersionIfUnused(version string) {
	s.mu.Lock()
	for _, v := range s.sessionVersions {
		if v == version {
			s.mu.Unlock()
			return // still referenced by at least one session
		}
	}
	s.mu.Unlock()
	s.openAPICache.Evict(version)
}

// GetOpenAPIDocForArray returns the cached OpenAPI document for the given
// array (by hostname or alias).  This method is for INTERNAL SERVER-SIDE USE
// ONLY.  The raw document bytes must never be forwarded to the AI agent or
// wrapped in an MCP tool response; doing so would expose all API paths and
// operations.
func (s *MCPServer) GetOpenAPIDocForArray(array string) (version string, doc []byte, ok bool) {
	s.mu.Lock()
	canonical := array
	if c, found := s.aliases[array]; found {
		canonical = c
	}
	version = s.sessionVersions[canonical]
	s.mu.Unlock()

	if version == "" {
		return "", nil, false
	}
	doc, ok = s.openAPICache.Get(version)
	if !ok {
		return "", nil, false
	}
	return version, doc, true
}

// GetOpenAPIDocStatusForArray returns the wsApiVersion and cached document
// size for the given array.  This is the only OpenAPI accessor that may be
// used in MCP tool handlers — it never exposes document contents.
func (s *MCPServer) GetOpenAPIDocStatusForArray(array string) (version string, sizeBytes int, ok bool) {
	version, doc, ok := s.GetOpenAPIDocForArray(array)
	if !ok {
		return "", 0, false
	}
	return version, len(doc), true
}

// getDocBytesForArray returns the raw cached OpenAPI document for an array.
// FOR INTERNAL USE IN TOOL HANDLERS ONLY — must never forward bytes to AI.
func (s *MCPServer) getDocBytesForArray(array string) ([]byte, bool) {
	_, doc, ok := s.GetOpenAPIDocForArray(array)
	return doc, ok
}

// logoutSession attempts to logout of the array session
func (s *MCPServer) logoutSession(array string, session *sessionmgmt.SessionInfo) {
	url := fmt.Sprintf("https://%s/api/v3/credentials", utils.FormatHostForURL(session.StorageArray))
	req, err := http.NewRequest("DELETE", url, nil)
	if err != nil {
		log.Printf("Failed to create logout request for %s: %v", array, err)
		return
	}

	req.Header.Set("User-Agent", "hpe-mcp-server")

	resp, err := session.HTTPClient.Do(req)
	if err != nil {
		log.Printf("Failed to logout from %s: %v", array, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != 204 && resp.StatusCode != 404 {
		log.Printf("Unexpected logout response from %s: status %d", array, resp.StatusCode)
	}
}

// LogoutAllSessions logs out from every active array session.  It is intended
// to be called during graceful shutdown so that server-side tokens are released
// rather than left to expire on the array.
func (s *MCPServer) LogoutAllSessions() {
	s.mu.Lock()
	snapshot := make(map[string]*sessionmgmt.SessionInfo, len(s.sessions))
	for k, v := range s.sessions {
		snapshot[k] = v
	}
	s.mu.Unlock()

	for array, session := range snapshot {
		log.Printf("Shutting down: logging out from %s", array)
		s.logoutSession(array, session)
	}
}

// doHTTPRequest performs the common HTTP request logic
func (s *MCPServer) doHTTPRequest(array, method, endpoint string, body interface{}, headers map[string]string) ([]byte, error) {
	if !utils.IsValidArrayIdentifier(array) {
		return nil, fmt.Errorf("invalid array identifier: %s (must be valid IPv4, IPv6, or DNS name)", array)
	}

	session, err := s.getSession(array)
	if err != nil {
		return nil, err
	}

	var bodyReader io.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %v", err)
		}
		bodyReader = bytes.NewReader(bodyBytes)
	}

	url := fmt.Sprintf("https://%s%s", utils.FormatHostForURL(session.StorageArray), endpoint)
	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %s", utils.RedactError(err, session.StorageArray))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "hpe-mcp-server")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := session.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %s", utils.RedactError(err, session.StorageArray))
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %v", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		totalSize := len(respBody)
		// Redact the full body before truncating so a host straddling the
		// cut-off cannot leak.
		errBody := utils.RedactHost(string(respBody), session.StorageArray)
		truncated := ""
		if len(errBody) > MaxErrorBodySize {
			errBody = errBody[:MaxErrorBodySize]
			truncated = fmt.Sprintf(" [truncated, %d bytes total]", totalSize)
		}
		return nil, fmt.Errorf("API error: status %d, body: %s%s", resp.StatusCode, errBody, truncated)
	}

	return respBody, nil
}

// MakeRequest performs an HTTP request to the HPE Alletra Storage array
func (s *MCPServer) MakeRequest(array, method, endpoint string, body interface{}) (map[string]interface{}, error) {
	respBody, err := s.doHTTPRequest(array, method, endpoint, body, nil)
	if err != nil {
		return nil, err
	}

	if len(respBody) == 0 {
		return map[string]interface{}{}, nil
	}
	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %v", err)
	}

	return result, nil
}

// MakeCollectionRequest performs an HTTP request with optional experimentalfilter support.
// When experimentalFilter is true, the query parameter MUST be included in the endpoint,
// and the response data is wrapped in [ ] brackets instead of the standard members structure.
func (s *MCPServer) MakeCollectionRequest(array, method, endpoint string, body interface{}, experimentalFilter bool) (map[string]interface{}, error) {
	var headers map[string]string
	if experimentalFilter {
		headers = map[string]string{"experimentalfilter": "true"}
	}

	respBody, err := s.doHTTPRequest(array, method, endpoint, body, headers)
	if err != nil {
		return nil, err
	}

	if len(respBody) == 0 {
		return map[string]interface{}{}, nil
	}

	// When experimentalfilter is true, response is an array, convert to map format
	if experimentalFilter {
		var arrayResult []interface{}
		if err := json.Unmarshal(respBody, &arrayResult); err != nil {
			return nil, fmt.Errorf("failed to parse experimental filter response: %v", err)
		}
		// Convert array to map[string]interface{} keyed by uid to match standard collection format
		members := make(map[string]interface{})
		for _, item := range arrayResult {
			if itemMap, ok := item.(map[string]interface{}); ok {
				if uid, ok := itemMap["uid"].(string); ok {
					members[uid] = itemMap
				}
			}
		}
		return map[string]interface{}{
			"members": members,
		}, nil
	}

	// Standard response format
	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %v", err)
	}

	return result, nil
}

// NewMCPServer creates a new MCP server instance.  Pass nil funcs only in
// tests where connect will not be invoked.
func NewMCPServer(credFunc sessionmgmt.CredentialFunc, listFunc sessionmgmt.ListFunc, settingsFunc sessionmgmt.SettingsFunc) *MCPServer {
	s := newMCPServerCore(credFunc, listFunc, settingsFunc)

	// Tool-enablement config lives next to the credentials file.  A missing
	// or unreadable file (or an inability to locate the binary directory) is
	// tolerated — every tool simply stays enabled, matching how a missing
	// credentials file is tolerated elsewhere in this server.
	if dir, err := credentials.BinaryDir(); err == nil {
		s.toolConfig = toolconfig.NewWatchedConfig(dir, s.toolRegistry.ApplyConfig)
	} else {
		log.Printf("tools-config: cannot determine binary directory, tool enable/disable is unavailable: %v", err)
	}

	s.registerTools()
	s.startSessionCleanup()

	return s
}

// NewCatalogServer builds an MCPServer purely to enumerate its registered
// tools (name, tag, description, enabled state) via ToolCatalog(). Unlike
// NewMCPServer, it does not start the tools-config.json fsnotify watcher or
// the idle-session cleanup goroutine, and it applies any on-disk
// tools-config.json overrides once (a static snapshot) without hot-reload.
// It is intended for short-lived CLI use (the `tools` subcommand) where
// starting background goroutines and watcher log output would be wasted
// work, and is never Run().
func NewCatalogServer() *MCPServer {
	s := newMCPServerCore(nil, nil, nil)

	if dir, err := credentials.BinaryDir(); err == nil {
		if cfg, err := toolconfig.LoadFromDir(dir); err == nil {
			s.toolRegistry.ApplyConfig(cfg)
		}
	}

	s.registerTools()
	return s
}

// newMCPServerCore builds the underlying server.MCPServer and tool registry
// shared by NewMCPServer and NewCatalogServer, without registering tools,
// starting the config watcher, or starting session cleanup.
func newMCPServerCore(credFunc sessionmgmt.CredentialFunc, listFunc sessionmgmt.ListFunc, settingsFunc sessionmgmt.SettingsFunc) *MCPServer {
	s := &MCPServer{
		sessions:        make(map[string]*sessionmgmt.SessionInfo),
		aliases:         make(map[string]string),
		sessionVersions: make(map[string]string),
		openAPICache:    openapi.NewCache(),
		credFunc:        credFunc,
		listFunc:        listFunc,
		settingsFunc:    settingsFunc,
		rbacPolicy:      rbac.NewDefaultPolicy(),
	}

	mcpServer := server.NewMCPServer(
		//This is the desired name - short for HPE Alletra MP MCP server.  This might change as moved towards a releasable product
		"hpe-b10k-mcp-server",
		version.Version,
		server.WithInstructions(
			"The array's local timezone can be obtained from the timeZone field "+
				"returned by the get-server-info tool, or inferred from the tz offset in currentTime.tz. Do not assume UTC."),
		server.WithInstructions(
			"When performing any timezone conversion or displaying timestamps, always use the array's local "+
				"timezone unless the user explicitly specifies a different timezone.",
		),
		server.WithInstructions(
			"When the provides times or dates, always use the array's local "+
				"timezone unless the user explicitly specifies a different timezone.",
		),
	)

	s.server = mcpServer
	s.toolRegistry = toolregistry.New(s.server)
	return s
}

// Run starts the MCP server
func (s *MCPServer) Run() error {
	return server.ServeStdio(s.server)
}

// ToolCatalog returns a snapshot of every tool known to the server (name,
// tag, description, and current enabled state), for use by the `tools` CLI
// subcommand.
func (s *MCPServer) ToolCatalog() []toolregistry.Info {
	return s.toolRegistry.Catalog()
}

// registerTools registers all available tools.
//
// IMPORTANT: when you add or remove a tool (including inside a Register*Tools
// call), update the "Available Tools" section of README.md to match. The
// "tools" CLI subcommand's menu (both `tools list` and the interactive TUI)
// requires no separate update — it is generated live from this registry via
// ToolCatalog()/Catalog(), tagged automatically by the Go package the tool
// is registered from. After adding a tool, run `tools list` to confirm it
// appears with the expected tag before considering the work done.
func (s *MCPServer) registerTools() {
	// guardedFor wraps every AddTool call for the given tag with an RBAC
	// check and routes it through the tool registry, so tools registered
	// under that tag can later be enabled/disabled — individually or as a
	// whole tag — via tools-config.json (see the `tools` CLI subcommand).
	// Tools that take an "array" parameter have their handler gated on the
	// session roles.
	guardedFor := func(tag string) *rbac.GuardedServer {
		return rbac.NewGuardedServer(s.toolRegistry.Tagged(tag), s.rbacPolicy, s.RoleLookup)
	}

	// Session management tools are registered on the raw server — connect
	// and list-configured-arrays operate before/without a session, and must
	// always remain enabled, so they bypass both RBAC and the tool registry.
	sessionmgmt.RegisterSessionTools(s.server, s, s, s.credFunc, s.listFunc, s.settingsFunc)

	// All other tools go through the guarded, taggable registry.
	system.RegisterSystemTools(guardedFor("system"), s.MakeRequest, s.MakeCollectionRequest)
	storage.RegisterStorageTools(guardedFor("storage"), s.MakeCollectionRequest)
	appsets.RegisterAppSetTools(guardedFor("appsets"), s.MakeCollectionRequest)
	ransomware.RegisterRansomwareTools(guardedFor("ransomware"), s.MakeCollectionRequest)
	systemreporter.RegisterSystemReporterTools(guardedFor("systemreporter"), s.MakeRequest, s.MakeCollectionRequest)
	alerts.RegisterAlertTools(guardedFor("alerts"), s.MakeCollectionRequest)
	auditlog.RegisterAuditLogTools(guardedFor("auditlog"), s.MakeRequest)
	eventlog.RegisterEventLogTools(guardedFor("eventlog"), s.MakeRequest)
	tasks.RegisterTaskTools(guardedFor("tasks"), s.MakeCollectionRequest)
	support.RegisterSupportTools(guardedFor("support"), s.MakeCollectionRequest)
	vcenter.RegisterVCenterTools(guardedFor("vcenter"), s.MakeCollectionRequest)
	hardware.RegisterHardwareTools(guardedFor("hardware"), s.MakeCollectionRequest)
	security.RegisterSecurityTools(guardedFor("security"), s.MakeRequest, s.MakeCollectionRequest)
	csusw.RegisterCSUSWTools(guardedFor("csusw"), s.MakeCollectionRequest)
	replication.RegisterReplicationTools(guardedFor("replication"), s.MakeCollectionRequest)
	dataprotection.RegisterDataProtectionTools(guardedFor("dataprotection"), s.MakeCollectionRequest)
	fileservices.RegisterFileServiceTools(guardedFor("fileservices"), s.MakeCollectionRequest)
	openapi.RegisterOpenAPITools(guardedFor("openapi"), s.GetOpenAPIDocStatusForArray, s.getDocBytesForArray)
}

// Tool handlers

func (s *MCPServer) handleGetServerInfo(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	array, _ := arguments["array"].(string)
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := s.MakeRequest(array, "GET", "/server/info", nil)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Server information for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}
