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
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/credentials"
	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const MaxResponseSize = 100 * 1024 * 1024 // 100MB

// SessionInfo holds information about an active storage array session
type SessionInfo struct {
	StorageArray string
	LastUsed     time.Time
	HTTPClient   *http.Client
	// Roles holds the array privilege roles returned by POST /api/v3/credentials
	// (e.g. "browse", "audit", "super"). Used for per-tool RBAC checks.
	Roles []string
}

// SessionSetter is an interface for storing session information
type SessionSetter interface {
	SetSession(array string, session *SessionInfo)
}

// SessionRemover is an interface for removing an active session.
// RemoveSession returns the removed SessionInfo (so the caller can send a
// logout request using its HTTPClient) or an error if no session exists.
type SessionRemover interface {
	RemoveSession(array string) (*SessionInfo, error)
}

// CredentialFunc looks up credentials for the given array hostname and optional
// username.  It returns an error if the credentials file cannot be read, has
// insecure permissions, or does not list the requested array/user combination.
type CredentialFunc func(array, username string) (credentials.SealedArrayCredential, error)

// ListFunc returns all configured arrays (without passwords).
type ListFunc func() ([]credentials.NamedCredential, error)

// SettingsFunc returns the current server-wide settings from the configuration
// file.
type SettingsFunc func() credentials.ServerSettings

// RegisterSessionTools registers all session management related tools.
// credFunc is called on every connect to retrieve credentials; it must not
// be nil.
func RegisterSessionTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, sessionSetter SessionSetter, sessionRemover SessionRemover, credFunc CredentialFunc, listFunc ListFunc, settingsFunc SettingsFunc) {

	srv.AddTool(mcp.Tool{
		Name:        "connect",
		Description: "Create a new session token for WS-APIv3. Credentials are read from the server-side credentials file; no username or password is accepted from the caller. The array parameter accepts either the hostname/IP or the alias name defined in the credentials file (e.g. \"lab\"). When multiple users are configured for the same array, specify the username parameter (e.g. \"connect to lab as alice\").",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"username": map[string]interface{}{
					"type":        "string",
					"description": "Username to connect as. Required when multiple users are configured for the same array. Omit when only one user is configured.",
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleConnect(request, sessionSetter, credFunc, settingsFunc)
	})

	srv.AddTool(mcp.Tool{
		Name:        "disconnect",
		Description: "Delete (logout) the session for the specified array, releasing the session token on both the MCP server and the storage array. The array parameter accepts either the hostname/IP or the alias name used during connect.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleDisconnect(request, sessionRemover)
	})

	srv.AddTool(mcp.Tool{
		Name:        "list-configured-arrays",
		Description: "List all arrays configured in the server-side credentials file, including their alias names, usernames and TLS settings. Hostnames and IP addresses are intentionally not returned. Passwords are never returned.",
		InputSchema: mcp.ToolInputSchema{
			Type:       "object",
			Properties: map[string]interface{}{},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleListConfiguredArrays(listFunc)
	})
}

func handleConnect(request mcp.CallToolRequest, sessionSetter SessionSetter, credFunc CredentialFunc, settingsFunc SettingsFunc) (*mcp.CallToolResult, error) {
	if credFunc == nil {
		return nil, fmt.Errorf("no credential source configured — add an array with: hpe-b10k-mcp-server add <name> <array> <username>")
	}
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	if !utils.IsValidArrayIdentifier(array) {
		return nil, fmt.Errorf("invalid array identifier: %s (must be valid IPv4, IPv6, or DNS name)", array)
	}

	username := request.GetString("username", "")

	cred, err := credFunc(array, username)
	if err != nil {
		log.Printf("credential lookup failed for %q: %v", array, err)
		return nil, fmt.Errorf("%s", utils.RedactHost(err.Error()))
	}

	// Snapshot settings once so UsePasswordStringMethod is read from a
	// consistent view.
	settings := credentials.ServerSettings{}
	if settingsFunc != nil {
		settings = settingsFunc()
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %v", err)
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: !cred.SSLConfiguration.VerifyHostCertificate, //nolint:gosec
	}
	if cred.SSLConfiguration.CACertPEM != "" {
		pool, err := credentials.ParseCACertPool(cred.SSLConfiguration.CACertPEM)
		if err != nil {
			return nil, fmt.Errorf("invalid pinned CA certificate for %s: %w", array, err)
		}
		// A pinned certificate implies verification against it, regardless
		// of the VerifyHostCertificate toggle.
		tlsConfig.RootCAs = pool
		tlsConfig.InsecureSkipVerify = false
	}

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
		Timeout: 30 * time.Second,
		Jar:     jar,
	}

	// Decrypt the password for this call only; clear it immediately after
	// marshalling into the request body.
	plaintext, err := cred.Password.GetPlainText()
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt credentials for %s: %v", array, err)
	}

	var authBody map[string]interface{}
	if settings.UsePasswordStringMethod {
		authBody = map[string]interface{}{
			"user":     cred.Username,
			"password": string(*plaintext),
		}
	} else {
		passwordChars := make([]string, len(*plaintext))
		for i, b := range *plaintext {
			passwordChars[i] = string([]byte{b})
		}
		authBody = map[string]interface{}{
			"user":     cred.Username,
			"password": passwordChars,
		}
	}

	bodyBytes, err := json.Marshal(authBody)
	// Zero the decrypted bytes now that they have been marshalled.
	cred.Password.ClearPlainText(plaintext)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal authentication body: %v", err)
	}

	loginURL := fmt.Sprintf("https://%s/api/v3/credentials", utils.FormatHostForURL(cred.Array))
	req, err := http.NewRequest("POST", loginURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %s", utils.RedactError(err, cred.Array))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "hpe-mcp-server")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connection failed: %s", utils.RedactError(err, cred.Array))
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %v", err)
	}

	if resp.StatusCode != 201 {
		// Log the body server-side only — never surface it to the AI agent, as
		// intermediaries (proxies, error pages) could theoretically echo
		// request content.
		log.Printf("authentication failed for %s: status %d, body: %s", loginURL, resp.StatusCode, string(respBody))
		return nil, fmt.Errorf("authentication failed for %s: status %d (details logged server-side)", array, resp.StatusCode)
	}

	// Parse roles from the login response for RBAC.
	roles, err := parseRoles(respBody)
	if err != nil {
		logoutAfterPrivilegeCheckFailure(loginURL, client)
		return nil, err
	}

	if err := enforceAllowedRoles(roles, loginURL, client); err != nil {
		return nil, err
	}

	sessionSetter.SetSession(array, &SessionInfo{
		StorageArray: cred.Array,
		LastUsed:     time.Now(),
		HTTPClient:   client,
		Roles:        roles,
	})

	return mcp.NewToolResultText(fmt.Sprintf(
		"Successfully connected to %s as %s\nAuthentication cookies stored.\nReady to execute commands.\nTip: use describe-resource to explore the field schema for any resource type (e.g. volumes, hosts, vluns).", array, cred.Username,
	)), nil
}

// loginPrivilege represents a single entry in the arrayPrivileges list returned
// by POST /api/v3/credentials.
type loginPrivilege struct {
	Role string `json:"role"`
}

// loginResp captures the privilege fields from the POST /api/v3/credentials
// response body.
type loginResp struct {
	ArrayPrivileges []loginPrivilege `json:"arrayPrivileges"`
}

// parseRoles extracts the role strings from the login response body.
// Returns an error if the body is empty, unparseable, or contains no privileges.
func parseRoles(respBody []byte) ([]string, error) {
	if len(respBody) == 0 {
		return nil, fmt.Errorf(
			"connection failed. Login response contained no privilege information; " +
				"cannot determine user roles. No session was stored",
		)
	}

	var lr loginResp
	if err := json.Unmarshal(respBody, &lr); err != nil {
		return nil, fmt.Errorf(
			"connection failed. Could not parse login response (%v); "+
				"cannot determine user roles. No session was stored",
			err,
		)
	}

	if len(lr.ArrayPrivileges) == 0 {
		return nil, fmt.Errorf(
			"connection failed. Login response contained no array privileges; " +
				"cannot determine user roles. No session was stored",
		)
	}

	seen := make(map[string]bool, len(lr.ArrayPrivileges))
	var roles []string
	for _, p := range lr.ArrayPrivileges {
		if !seen[p.Role] {
			seen[p.Role] = true
			roles = append(roles, p.Role)
		}
	}
	return roles, nil
}

// allowedLoginRoles is the set of roles that are permitted to authenticate.
var allowedLoginRoles = map[string]bool{
	"browse": true,
	"super":  true,
}

// enforceAllowedRoles verifies that every role in the session is one of the
// allowed login roles (browse, super).  If any disallowed role is present, it
// performs a best-effort logout and returns an error.
func enforceAllowedRoles(roles []string, loginURL string, client *http.Client) error {
	var disallowed []string
	for _, r := range roles {
		if !allowedLoginRoles[r] {
			disallowed = append(disallowed, fmt.Sprintf("%q", r))
		}
	}
	if len(disallowed) > 0 {
		logoutAfterPrivilegeCheckFailure(loginURL, client)
		return fmt.Errorf(
			"connection failed. The account has disallowed role(s): %s. "+
				"Only browse and super roles are permitted. No session was stored",
			strings.Join(disallowed, ", "),
		)
	}

	return nil
}

// logoutAfterPrivilegeCheckFailure sends DELETE /api/v3/credentials to clean up
// the session that was just created.  Errors are logged server-side only.
func logoutAfterPrivilegeCheckFailure(loginURL string, client *http.Client) {
	req, err := http.NewRequest("DELETE", loginURL, nil)
	if err != nil {
		log.Printf("privilege check: failed to build logout request for %s: %v", loginURL, err)
		return
	}
	req.Header.Set("User-Agent", "hpe-mcp-server")
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("privilege check: logout request failed for %s: %v", loginURL, err)
		return
	}
	_ = resp.Body.Close()
}

func handleDisconnect(request mcp.CallToolRequest, sessionRemover SessionRemover) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	if !utils.IsValidArrayIdentifier(array) {
		return nil, fmt.Errorf("invalid array identifier: %s (must be valid IPv4, IPv6, or DNS name)", array)
	}

	if sessionRemover == nil {
		return nil, fmt.Errorf("no session manager configured")
	}

	session, err := sessionRemover.RemoveSession(array)
	if err != nil {
		return nil, err
	}

	// Send DELETE /api/v3/credentials to release the session token on the array.
	logoutURL := fmt.Sprintf("https://%s/api/v3/credentials", utils.FormatHostForURL(session.StorageArray))
	req, err := http.NewRequest("DELETE", logoutURL, nil)
	if err != nil {
		log.Printf("disconnect: failed to build logout request for %s: %v", array, err)
		return mcp.NewToolResultText(fmt.Sprintf(
			"Session for %s removed locally, but failed to send logout to array: %s", array, utils.RedactError(err, session.StorageArray),
		)), nil
	}
	req.Header.Set("User-Agent", "hpe-mcp-server")

	resp, err := session.HTTPClient.Do(req)
	if err != nil {
		log.Printf("disconnect: logout request failed for %s: %v", array, err)
		return mcp.NewToolResultText(fmt.Sprintf(
			"Session for %s removed locally, but logout request to array failed: %s", array, utils.RedactError(err, session.StorageArray),
		)), nil
	}
	_ = resp.Body.Close()

	if resp.StatusCode != 200 && resp.StatusCode != 204 && resp.StatusCode != 404 {
		log.Printf("disconnect: unexpected logout response from %s: status %d", array, resp.StatusCode)
		return mcp.NewToolResultText(fmt.Sprintf(
			"Session for %s removed locally, but array logout returned unexpected status %d", array, resp.StatusCode,
		)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Successfully disconnected from %s", array)), nil
}

func handleListConfiguredArrays(listFunc ListFunc) (*mcp.CallToolResult, error) {
	if listFunc == nil {
		return nil, fmt.Errorf("no credential source configured — add an array with: hpe-b10k-mcp-server add <name> <array> <username>")
	}
	arrays, err := listFunc()
	if err != nil {
		log.Printf("listing configured arrays failed: %v", err)
		return nil, fmt.Errorf("%s", utils.RedactHost(err.Error()))
	}

	if len(arrays) == 0 {
		return mcp.NewToolResultText(
			"No arrays configured.\n\nAdd one with:\n  hpe-b10k-mcp-server add <name> <array-hostname> <username>",
		), nil
	}

	var sb strings.Builder
	sb.WriteString("Configured arrays:\n\n")
	for _, a := range arrays {
		verifyCert := "no"
		if a.SSLConfiguration.VerifyHostCertificate {
			verifyCert = "yes"
		}
		_, _ = fmt.Fprintf(&sb, "  name:        %s\n", a.Name)
		_, _ = fmt.Fprintf(&sb, "  username:    %s\n", a.Username)
		_, _ = fmt.Fprintf(&sb, "  verify cert: %s\n", verifyCert)
		caCertPinned := "no"
		if a.SSLConfiguration.CACertPEM != "" {
			caCertPinned = "yes"
		}
		_, _ = fmt.Fprintf(&sb, "  ca cert pin: %s\n", caCertPinned)
		sb.WriteString("\n")
	}
	return mcp.NewToolResultText(sb.String()), nil
}
