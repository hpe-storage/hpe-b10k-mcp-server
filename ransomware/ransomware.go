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

package ransomware

import (
	"context"
	"fmt"
	"net/url"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterRansomwareTools registers all ransomware related tools
func RegisterRansomwareTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// Check ransomware status tool
	srv.AddTool(mcp.Tool{
		Name:        "check-ransomware-status",
		Description: "Check ransomware protection status for all member volumes in an application set. Note: ransomware protection is a per-volume setting, not an application set-level flag.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"appset-name": map[string]interface{}{
					"type":        "string",
					"description": "Name of the application set",
				},
			},
			Required: []string{"array", "appset-name"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleCheckRansomwareStatus(request, makeCollectionRequest)
	})

	// Get ransomware confidence tool
	srv.AddTool(mcp.Tool{
		Name:        "get-ransomware-confidence",
		Description: "Query system resource to retrieve the rwareConfidence parameter. Returns the system-wide ransomware detection confidence level (low/medium/high) from system.parameters.rwareConfidence.",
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
		return handleGetRansomwareConfidence(request, makeCollectionRequest)
	})

	// Enable ransomware tool - DISABLED (MCP server should be read-only for now)
	// Uncomment below to enable ransomware protection modification capability
	// srv.AddTool(mcp.Tool{
	// 	Name:        "enable-ransomware",
	// 	Description: "Execute MODIFY_COMPLEX_APPSET batch action to enable ransomware protection for all volumes in an application set. Sets the ransomWare policy flag on each member volume.",
	// 	InputSchema: mcp.ToolInputSchema{
	// 		Type: "object",
	// 		Properties: map[string]interface{}{
	// 			"array": map[string]interface{}{
	// 				"type":        "string",
	// 				"description": "Hostname or IP of the HPE Alletra Storage array",
	// 			},
	// 			"appset-name": map[string]interface{}{
	// 				"type":        "string",
	// 				"description": "Name of the application set",
	// 			},
	// 		},
	// 		Required: []string{"array", "appset-name"},
	// 	},
	// }, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// 	return handleEnableRansomware(request, makeRequest)
	// })
}

func handleCheckRansomwareStatus(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	appsetName := request.GetString("appset-name", "")

	if array == "" || appsetName == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	// Get the application set to find member volumes
	endpoint := fmt.Sprintf("/api/v3/applicationsets?name=%s", url.QueryEscape(appsetName))
	appsetData, err := makeCollectionRequest(array, "GET", endpoint, nil, true)
	if err != nil {
		return nil, fmt.Errorf("failed to get application set: %v", err)
	}

	// Extract member volume names
	members, ok := appsetData["members"].(map[string]interface{})
	if !ok || len(members) == 0 {
		return nil, fmt.Errorf("application set '%s' not found", appsetName)
	}

	var volumeNames []string
	for _, v := range members {
		if appset, ok := v.(map[string]interface{}); ok {
			if name, ok := appset["name"].(string); ok && name != appsetName {
				continue
			}
			if memberList, ok := appset["members"].([]interface{}); ok {
				for _, m := range memberList {
					if volName, ok := m.(string); ok {
						volumeNames = append(volumeNames, volName)
					}
				}
			}
			break
		}
	}

	if len(volumeNames) == 0 {
		return mcp.NewToolResultText(fmt.Sprintf("Application set '%s' has no member volumes.", appsetName)), nil
	}

	// Get all volumes to check ransomware status
	volumesData, err := makeCollectionRequest(array, "GET", "/api/v3/volumes", nil, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get volumes: %v", err)
	}

	// Check ransomware status for member volumes
	volMembers, ok := volumesData["members"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid volumes response")
	}

	statusReport := fmt.Sprintf("Ransomware status for application set '%s' (%d volumes):\n\n", appsetName, len(volumeNames))
	for _, volName := range volumeNames {
		found := false
		for _, v := range volMembers {
			if vol, ok := v.(map[string]interface{}); ok {
				if vol["name"] == volName {
					found = true
					ransomwareEnabled := false
					if policy, ok := vol["policy"].(map[string]interface{}); ok {
						if rw, ok := policy["ransomWare"].(bool); ok {
							ransomwareEnabled = rw
						}
					}
					statusReport += fmt.Sprintf("  %s: %v\n", volName, ransomwareEnabled)
					break
				}
			}
		}
		if !found {
			statusReport += fmt.Sprintf("  %s: NOT FOUND\n", volName)
		}
	}

	return mcp.NewToolResultText(statusReport), nil
}

func handleGetRansomwareConfidence(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")

	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	// Get system information
	systemsData, err := makeCollectionRequest(array, "GET", "/api/v3/systems", nil, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get system information: %v", err)
	}

	members, ok := systemsData["members"].(map[string]interface{})
	if !ok || len(members) == 0 {
		return nil, fmt.Errorf("no system information available")
	}

	// Get the first system entry (there's typically only one)
	var confidenceLevel string
	for _, v := range members {
		if system, ok := v.(map[string]interface{}); ok {
			if params, ok := system["parameters"].(map[string]interface{}); ok {
				if conf, ok := params["rwareConfidence"].(string); ok {
					confidenceLevel = conf
					break
				}
			}
		}
	}

	if confidenceLevel == "" {
		return nil, fmt.Errorf("ransomware confidence level not found in system parameters")
	}

	result := fmt.Sprintf("System-wide ransomware detection confidence level: %s", confidenceLevel)
	return mcp.NewToolResultText(result), nil
}

// DISABLED - MCP server should be read-only for now
// func (s *MCPServer) handleEnableRansomware(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
// 	array := request.GetString("array", "")
// 	appsetName, _ := arguments["appset-name"].(string)
//
// 	if array == "" || appsetName == "" {
// 		return nil, fmt.Errorf("missing required parameters")
// 	}
//
// 	// Get the application set UID
// 	endpoint := fmt.Sprintf("/api/v3/applicationsets?name=%s", appsetName)
// 	appsetData, err := s.makeCollectionRequest(array, "GET", endpoint, nil, true)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to get application set: %v", err)
// 	}
//
// 	members, ok := appsetData["members"].(map[string]interface{})
// 	if !ok || len(members) == 0 {
// 		return nil, fmt.Errorf("application set '%s' not found", appsetName)
// 	}
//
// 	var appsetUID string
// 	for _, v := range members {
// 		if appset, ok := v.(map[string]interface{}); ok {
// 			// Check that the name matches exactly to avoid prefix matches
// 			if name, ok := appset["name"].(string); ok && name == appsetName {
// 				if uid, ok := appset["uid"].(string); ok {
// 					appsetUID = uid
// 					break
// 				}
// 			}
// 		}
// 	}
//
// 	if appsetUID == "" {
// 		return nil, fmt.Errorf("could not find UID for application set '%s'", appsetName)
// 	}
//
// 	// Enable ransomware using batch action
// 	requestBody := map[string]interface{}{
// 		"batch":   "MODIFY_COMPLEX_APPSET",
// 		"ordered": true,
// 		"uuid":    appsetUID,
// 		"operations": []map[string]interface{}{
// 			{
// 				"action": "SET_MEMBER_RWARE_POLICY",
// 				"parameters": map[string]interface{}{
// 					"ransomWare": true,
// 				},
// 			},
// 		},
// 	}
//
// 	result, err := s.makeRequest(array, "POST", "/api/v3/provisioning", requestBody)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to enable ransomware: %v", err)
// 	}
//
// 	response := fmt.Sprintf("Successfully initiated ransomware protection for application set '%s' (UID: %s)\n\nResponse:\n%s",
// 		appsetName, appsetUID, formatResponse(result))
//
// 	return mcp.NewToolResultText(response), nil
// }
