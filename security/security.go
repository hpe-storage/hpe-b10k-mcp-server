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

package security

import (
	"context"
	"fmt"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RequestFunc is a function that makes HTTP requests to the storage array
type RequestFunc func(array, method, path string, body interface{}) (map[string]interface{}, error)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterSecurityTools registers all security and access related tools
func RegisterSecurityTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeRequest RequestFunc, makeCollectionRequest CollectionRequestFunc) {

	// List certificates tool
	srv.AddTool(mcp.Tool{
		Name:        "list-certificates",
		Description: "Query all certificate resources. Returns SSL/TLS certificates for array services including issuer, subject, validity dates, fingerprints, certificate chains, and associated service types.",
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
		return handleListCertificates(request, makeCollectionRequest)
	})

	// List LDAP configuration tool
	srv.AddTool(mcp.Tool{
		Name:        "list-ldap-config",
		Description: "Query all LDAP authentication configuration parameters. Returns the active settings including server addresses, binding method (simple or SASL), user and group DN bases, attribute mappings, role-group maps, and optional 2FA certificate fields used for user authentication and authorization.",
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
		return handleListLDAPConfig(request, makeCollectionRequest)
	})

	// List LDAP metadata tool
	srv.AddTool(mcp.Tool{
		Name:        "list-ldap-metadata",
		Description: "Query schema metadata for all supported LDAP configuration parameters. Returns each parameter's name, display name, value type, legal values, default value, and flags indicating whether it represents an authorization role mapping or a multi-value (map) field.",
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
		return handleListLDAPMetadata(request, makeCollectionRequest)
	})

	// Get MFA policy tool
	srv.AddTool(mcp.Tool{
		Name:        "get-mfa-policy",
		Description: "Query the system MFA (Multi-Factor Authentication) policy. Returns current policy setting: MFA_POLICY_NONE (disabled) or MFA_POLICY_ENFORCE (required for all users).",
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
		return handleGetMFAPolicy(request, makeRequest)
	})

	// List rights tool
	srv.AddTool(mcp.Tool{
		Name:        "list-rights",
		Description: "Query all rights (permission) resources. Returns available permission definitions for authorization including right names, descriptions, categories, and required privileges for array operations.",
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
		return handleListRights(request, makeCollectionRequest)
	})

	// List roles tool
	srv.AddTool(mcp.Tool{
		Name:        "list-roles",
		Description: "Query all role resources. Returns user roles with assigned rights, permission scopes, domain restrictions, and predefined role types (admin, operator, etc.) for RBAC.",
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
		return handleListRoles(request, makeCollectionRequest)
	})

	// List trust certificates tool
	srv.AddTool(mcp.Tool{
		Name:        "list-trustcerts",
		Description: "Query all trust certificate resources. Returns trusted CA certificates used to establish secure connections between the array and remote devices/services like LDAP, vCenter, or backup systems.",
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
		return handleListTrustCerts(request, makeCollectionRequest)
	})

	// List users tool
	srv.AddTool(mcp.Tool{
		Name:        "list-users",
		Description: "Query all user account resources. Returns user configurations with usernames, assigned roles, domain access, account status (enabled/disabled), authentication types (local/LDAP), and last login timestamps.",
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
		return handleListUsers(request, makeCollectionRequest)
	})
}

func handleListCertificates(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/certificates", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No certificates configured on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d certificate(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

// memberCount returns the number of items in data["members"] and true if the
// field is present as either a map (typical WSAPI collection shape) or a
// slice (some endpoints return a bare JSON array). It returns (0, false) if
// the field is absent or of an unexpected type.
func memberCount(data map[string]interface{}) (int, bool) {
	switch members := data["members"].(type) {
	case map[string]interface{}:
		return len(members), true
	case []interface{}:
		return len(members), true
	default:
		return 0, false
	}
}

func handleListLDAPConfig(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/ldap", nil, false)
	if err != nil {
		return nil, err
	}

	count, ok := memberCount(data)
	if ok {
		if count == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No LDAP configuration parameters found on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d LDAP configuration parameter(s) on %s:\n\n%s", count, array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListLDAPMetadata(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/ldapmetadata", nil, false)
	if err != nil {
		return nil, err
	}

	count, ok := memberCount(data)
	if ok {
		if count == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No LDAP metadata parameters found on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d LDAP metadata parameter(s) on %s:\n\n%s", count, array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetMFAPolicy(request mcp.CallToolRequest, makeRequest RequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeRequest(array, "GET", "/api/v3/mfa/policy", nil)
	if err != nil {
		return nil, err
	}

	policy, ok := data["policy"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid response: missing policy field")
	}

	result := fmt.Sprintf("MFA policy for %s: %s", array, policy)
	return mcp.NewToolResultText(result), nil
}

func handleListRights(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/rights", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d rights on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRoles(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/roles", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d roles on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListTrustCerts(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/trustcerts", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No trust certificates configured on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d trust certificate(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListUsers(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/users", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d users on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}
