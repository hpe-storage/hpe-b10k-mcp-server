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

package support

import (
	"context"
	"fmt"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterSupportTools registers all support and call home related tools
func RegisterSupportTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// List contacts tool
	srv.AddTool(mcp.Tool{
		Name:        "list-contacts",
		Description: "Query all contact resources for Call Home. Returns contact information including names, phone numbers, email addresses, and notification preferences for support escalation and alerting.",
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
		return handleListContacts(request, makeCollectionRequest)
	})

	// List installation sites tool
	srv.AddTool(mcp.Tool{
		Name:        "list-installationsites",
		Description: "Query all installation site resources for Call Home. Returns physical location details including site names, addresses, customer information, and support contract associations.",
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
		return handleListInstallationSites(request, makeCollectionRequest)
	})

	// Get RDA config tool
	srv.AddTool(mcp.Tool{
		Name:        "get-rdaconfig",
		Description: "Query Remote Device Access (RDA) configuration resource. Returns RDA status, connection settings, proxy configuration, and remote support access permissions for HPE support connectivity.",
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
		return handleGetRDAConfig(request, makeCollectionRequest)
	})

	// Get telemetry status tool
	srv.AddTool(mcp.Tool{
		Name:        "get-telemetry-status",
		Description: "Query telemetry status resource. Returns Call Home connectivity state, last successful data transmission timestamp, file transfer status, and RDA connection health.",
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
		return handleGetTelemetryStatus(request, makeCollectionRequest)
	})
}

func handleListContacts(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/contacts", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No contacts configured on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d contacts on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListInstallationSites(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/installationsites", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No installation sites configured on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d installation sites on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetRDAConfig(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/rdaconfig", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("RDA configuration for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleGetTelemetryStatus(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/telemetry-status", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Telemetry status for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}
