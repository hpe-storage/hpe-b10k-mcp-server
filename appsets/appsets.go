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

package appsets

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterAppSetTools registers all application set and schedule related tools
func RegisterAppSetTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// Get application set tool
	srv.AddTool(mcp.Tool{
		Name:        "get-applicationset",
		Description: "Query a specific application set (volume set/vvset) resource by name. Returns set metadata, member volume list, and set policies including replication and snapshot schedules.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Name of the application set",
				},
			},
			Required: []string{"array", "name"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetApplicationSet(request, makeCollectionRequest)
	})

	// List application sets tool
	srv.AddTool(mcp.Tool{
		Name:        "list-applicationsets",
		Description: "Query all application set (volume set/vvset) resources. Returns sets with member volume lists, snapshot schedules, replication group associations, and protection policies.",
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
		return handleListApplicationSets(request, makeCollectionRequest)
	})

	// List schedules tool
	srv.AddTool(mcp.Tool{
		Name:        "list-schedules",
		Description: "Query all schedule resources. Returns snapshot schedules, remote copy schedules, and other automated task definitions with timing, retention policies, and target resources.",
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
		return handleListSchedules(request, makeCollectionRequest)
	})

	// Get schedule tool
	srv.AddTool(mcp.Tool{
		Name:        "get-schedule",
		Description: "Query specific schedule resource by name. Returns schedule configuration including timing pattern, command/action, target volume set or resources, and retention settings.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Unique name of the schedule",
				},
			},
			Required: []string{"array", "name"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetSchedule(request, makeCollectionRequest)
	})

	// Find schedules for vvset tool
	srv.AddTool(mcp.Tool{
		Name:        "find-vvset-schedules",
		Description: "Find all schedules that operate on a specific volume set (vvset)",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"vvset-name": map[string]interface{}{
					"type":        "string",
					"description": "Name of the volume set to find schedules for",
				},
			},
			Required: []string{"array", "vvset-name"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleFindVVSetSchedules(request, makeCollectionRequest)
	})
}

func handleGetApplicationSet(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	name := request.GetString("name", "")

	if array == "" || name == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/applicationsets?name=%s", url.QueryEscape(name))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, true)
	if err != nil {
		return nil, err
	}

	// Filter to only the exact name match
	members, ok := data["members"].(map[string]interface{})
	if !ok || len(members) == 0 {
		return nil, fmt.Errorf("application set '%s' not found", name)
	}

	var matchedAppset map[string]interface{}
	for _, v := range members {
		if appset, ok := v.(map[string]interface{}); ok {
			if appsetName, ok := appset["name"].(string); ok && appsetName == name {
				matchedAppset = appset
				break
			}
		}
	}

	if matchedAppset == nil {
		return nil, fmt.Errorf("application set '%s' not found", name)
	}

	// Return only the matched applicationset
	filteredData := map[string]interface{}{
		"name":    name,
		"appset":  matchedAppset,
		"version": data["version"],
	}

	result := fmt.Sprintf("Application set '%s' on %s:\n\n%s", name, array, utils.FormatResponse(filteredData))
	return mcp.NewToolResultText(result), nil
}

func handleListApplicationSets(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/applicationsets", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No application sets on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d application sets on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListSchedules(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/schedules", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d schedules on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetSchedule(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	name := request.GetString("name", "")

	if array == "" || name == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	endpoint := fmt.Sprintf("/api/v3/schedules?name=%s", url.QueryEscape(name))
	data, err := makeCollectionRequest(array, "GET", endpoint, nil, true)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Schedule %s on %s:\n\n%s", name, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleFindVVSetSchedules(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	vvsetName := request.GetString("vvset-name", "")

	if array == "" || vvsetName == "" {
		return nil, fmt.Errorf("missing required parameters")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/schedules", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if !ok {
		return mcp.NewToolResultText(fmt.Sprintf("No schedules found on %s", array)), nil
	}

	// Filter schedules that reference the vvset
	matchedSchedules := make(map[string]interface{})
	setPattern := fmt.Sprintf("set:%s", vvsetName)

	for uid, v := range members {
		if sched, ok := v.(map[string]interface{}); ok {
			if cmd, ok := sched["command"].(string); ok {
				// Check if command contains "set:vvsetName"
				if strings.Contains(cmd, setPattern) {
					matchedSchedules[uid] = sched
				}
			}
		}
	}

	if len(matchedSchedules) == 0 {
		return mcp.NewToolResultText(fmt.Sprintf("No schedules found for vvset '%s' on %s", vvsetName, array)), nil
	}

	filteredData := map[string]interface{}{
		"members": matchedSchedules,
		"version": data["version"],
	}

	result := fmt.Sprintf("Found %d schedule(s) for vvset '%s' on %s:\n\n%s",
		len(matchedSchedules), vvsetName, array, utils.FormatResponse(filteredData))

	return mcp.NewToolResultText(result), nil
}
