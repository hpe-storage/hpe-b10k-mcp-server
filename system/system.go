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

package system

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

// RegisterSystemTools registers all system information related tools
func RegisterSystemTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeRequest RequestFunc, makeCollectionRequest CollectionRequestFunc) {

	// Show health tool
	srv.AddTool(mcp.Tool{
		Name:        "get-health",
		Description: "Query the system health resource. Returns health check results grouped by category (Alert, File System, Port, Node, etc.) with issue descriptions, disposition flags, and corrective actions.",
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
		return handleGetHealth(request, makeCollectionRequest)
	})

	// Get server info tool
	srv.AddTool(mcp.Tool{
		Name:        "get-server-info",
		Description: "Query server information resources. Returns localization catalog, country codes, current time, locale, OS build details, product info, and hardware summaries.",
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
		return handleGetServerInfo(request, makeRequest)
	})

	// Get system capacity tool
	srv.AddTool(mcp.Tool{
		Name:        "get-syscapacity",
		Description: "Query system capacity resource. Use usableCapacitySummary for usable/free/used capacity comparisons — it is the authoritative source for usable capacity. capacitySummary is raw (pre-RAID overhead). capacityByTier.usableCapacity is a quick rollup only. Also returns efficiency ratios, deduplication savings, and compression metrics.",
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
		return handleGetSysCapacity(request, makeRequest)
	})

	// Get systems tool
	srv.AddTool(mcp.Tool{
		Name:        "get-systems",
		Description: "Query system resource. Returns comprehensive system information including branding, model, serial number, licenses, node configurations, software versions, OS build details, uptime, system part number, and WWN.",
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
		return handleGetSystems(request, makeCollectionRequest)
	})

	// List osinfo tool
	srv.AddTool(mcp.Tool{
		Name:        "list-osinfo",
		Description: "Query OS information resources. Returns OS configuration constants including supported host OS personas, maximum LUN ID, application set types, file service support flags, remote copy limits, and vCenter/datastore name length constraints.",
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
		return handleListOsInfo(request, makeCollectionRequest)
	})
}

func handleGetHealth(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/health", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Health check results for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleGetServerInfo(request mcp.CallToolRequest, makeRequest RequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeRequest(array, "GET", "/server/info", nil)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Server information for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleGetSysCapacity(request mcp.CallToolRequest, makeRequest RequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeRequest(array, "GET", "/api/v3/syscapacity", nil)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("System capacity for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleGetSystems(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/systems", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("System information for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleListOsInfo(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/osinfo", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("OS information for %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}
