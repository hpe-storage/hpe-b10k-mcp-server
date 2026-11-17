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

package replication

import (
	"context"
	"fmt"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterReplicationTools registers all replication related tools
func RegisterReplicationTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// List remote copy tool
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopy",
		Description: "Query all remote copy system resources. Returns remote copy system configurations with system WWNs, display names, modes, status, and async replication capabilities.",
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
		return handleListRemoteCopy(request, makeCollectionRequest)
	})

	// List remote copy groups
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopygroups",
		Description: "Query all remote copy group resources. Returns replication group configurations with group names, policies, synchronization modes, volume memberships, and target array associations.",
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
		return handleListRemoteCopyGroups(request, makeCollectionRequest)
	})

	// List remote copy group targets
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopygrouptargets",
		Description: "Query all remote copy group target resources. Returns target array associations for replication groups with target system information, replication modes, and sync status.",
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
		return handleListRemoteCopyGroupTargets(request, makeCollectionRequest)
	})

	// List remote copy group volumes
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopygroupvolumes",
		Description: "Query all remote copy group volume resources. Returns volume memberships in replication groups with source/target volume mappings, replication status, and synchronization states.",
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
		return handleListRemoteCopyGroupVolumes(request, makeCollectionRequest)
	})

	// List remote copy links
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopylinks",
		Description: "Query all remote copy link resources. Returns physical or logical link configurations between arrays with link types, bandwidth, status, and connection details.",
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
		return handleListRemoteCopyLinks(request, makeCollectionRequest)
	})

	// List remote copy targets
	srv.AddTool(mcp.Tool{
		Name:        "list-remotecopytargets",
		Description: "Query all remote copy target resources. Returns configured target array systems for replication with target names, WWNs, addresses, policies, and replication capabilities.",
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
		return handleListRemoteCopyTargets(request, makeCollectionRequest)
	})
}

func handleListRemoteCopy(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopy", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy system(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRemoteCopyGroups(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopygroups", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy group(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRemoteCopyGroupTargets(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopygrouptargets", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy group target(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRemoteCopyGroupVolumes(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopygroupvolumes", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy group volume(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRemoteCopyLinks(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopylinks", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy link(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListRemoteCopyTargets(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/remotecopytargets", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d remote copy target(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}
