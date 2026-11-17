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

package fileservices

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterFileServiceTools registers all File Services (fileservice, fileshares,
// filesharesettings, filesystems) related tools
func RegisterFileServiceTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// List file services tool
	srv.AddTool(mcp.Tool{
		Name:        "list-fileservice",
		Description: "Query all File Service resources. Returns per-node File Service state including enablement, ransomware detection status, and aggregate File Service capacity summary.",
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
		return handleListFileService(request, makeCollectionRequest)
	})

	// Get file service tool
	srv.AddTool(mcp.Tool{
		Name:        "get-fileservice",
		Description: "Query a specific File Service resource by uid. Returns File Service enablement, ransomware detection status, and capacity summary.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"uid": map[string]interface{}{
					"type":        "string",
					"description": "Unique identifier of the File Service resource",
				},
			},
			Required: []string{"array", "uid"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetFileService(request, makeCollectionRequest)
	})

	// List file shares tool
	srv.AddTool(mcp.Tool{
		Name:        "list-fileshares",
		Description: "Query all File Share resources. Returns share name, protocol, mount path, host IP, associated filesystem and file share setting, and overall state.",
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
		return handleListFileShares(request, makeCollectionRequest)
	})

	// Get file share tool
	srv.AddTool(mcp.Tool{
		Name:        "get-fileshare",
		Description: "Query a specific File Share resource by uid. Returns share name, protocol, mount path, host IP, associated filesystem and file share setting, and overall state.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"uid": map[string]interface{}{
					"type":        "string",
					"description": "Unique identifier of the File Share resource",
				},
			},
			Required: []string{"array", "uid"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetFileShare(request, makeCollectionRequest)
	})

	// List file share settings tool
	srv.AddTool(mcp.Tool{
		Name:        "list-filesharesettings",
		Description: "Query all File Share Setting resources. Returns client access rules, associated host count, share count, and overall state for each setting.",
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
		return handleListFileShareSettings(request, makeCollectionRequest)
	})

	// Get file share setting tool
	srv.AddTool(mcp.Tool{
		Name:        "get-filesharesetting",
		Description: "Query a specific File Share Setting resource by uid. Returns client access rules, associated host count, share count, and overall state.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"uid": map[string]interface{}{
					"type":        "string",
					"description": "Unique identifier of the File Share Setting resource",
				},
			},
			Required: []string{"array", "uid"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetFileShareSetting(request, makeCollectionRequest)
	})

	// List filesystems tool
	srv.AddTool(mcp.Tool{
		Name:        "list-filesystems",
		Description: "Query all FileSystem resources. Returns filesystem name, size, provisioning type, dedupe/compression/reduce settings, snapshot schedules, and overall state. Includes base filesystems and snapshots.",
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
		return handleListFileSystems(request, makeCollectionRequest)
	})

	// Get filesystem tool
	srv.AddTool(mcp.Tool{
		Name:        "get-filesystem",
		Description: "Query a specific FileSystem resource by uid. Returns filesystem name, size, provisioning type, dedupe/compression/reduce settings, snapshot schedules and expiration/retention times, and overall state.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"uid": map[string]interface{}{
					"type":        "string",
					"description": "Unique identifier of the FileSystem resource",
				},
			},
			Required: []string{"array", "uid"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetFileSystem(request, makeCollectionRequest)
	})
}

func handleListFileService(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/fileservice", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d File Service resource(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetFileService(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	uid := request.GetString("uid", "")
	if array == "" || uid == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/fileservice/%s", url.PathEscape(uid))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("File Service %s on %s:\n\n%s", uid, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleListFileShares(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/fileshares", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d File Share(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetFileShare(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	uid := request.GetString("uid", "")
	if array == "" || uid == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/fileshares/%s", url.PathEscape(uid))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("File Share %s on %s:\n\n%s", uid, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleListFileShareSettings(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/filesharesettings", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d File Share Setting(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetFileShareSetting(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	uid := request.GetString("uid", "")
	if array == "" || uid == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/filesharesettings/%s", url.PathEscape(uid))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("File Share Setting %s on %s:\n\n%s", uid, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleListFileSystems(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/filesystems", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d FileSystem(s) on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetFileSystem(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	uid := request.GetString("uid", "")
	if array == "" || uid == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/filesystems/%s", url.PathEscape(uid))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("FileSystem %s on %s:\n\n%s", uid, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}
