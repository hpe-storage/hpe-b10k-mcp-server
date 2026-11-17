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

package alerts

import (
	"context"
	"fmt"
	"math"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterAlertTools registers all alert related tools
func RegisterAlertTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// List alerts tool
	srv.AddTool(mcp.Tool{
		Name:        "list-alerts",
		Description: "Query all alert and activity resources. Returns system alerts, status changes, and activity notifications with severity, timestamps, affected resources, and resolution state.",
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
		return handleListAlerts(request, makeCollectionRequest)
	})

	// Get alert tool
	srv.AddTool(mcp.Tool{
		Name:        "get-alert",
		Description: "Query specific alert resource by ID. Returns detailed alert information including severity, state, affected components, message details, and acknowledgment status.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"id": map[string]interface{}{
					"type":        "integer",
					"description": "Unique identifier of the alert",
				},
			},
			Required: []string{"array", "id"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetAlert(request, makeCollectionRequest)
	})
}

func handleListAlerts(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/alerts", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d alerts on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetAlert(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	idFloat := request.GetFloat("id", 0)

	if array == "" || idFloat == 0 {
		return nil, fmt.Errorf("missing required parameters")
	}
	if math.IsNaN(idFloat) || math.IsInf(idFloat, 0) || math.Trunc(idFloat) != idFloat {
		return nil, fmt.Errorf("invalid parameter: id must be an integer, got %v", idFloat)
	}
	id := int64(idFloat)

	// Get all alerts since /api/v3/alerts does not support filtering
	data, err := makeCollectionRequest(array, "GET", "/api/v3/alerts", nil, false)
	if err != nil {
		return nil, err
	}

	// Find the alert with matching id
	members, ok := data["members"].(map[string]interface{})
	if !ok || len(members) == 0 {
		return nil, fmt.Errorf("no alerts found")
	}

	var matchedAlert map[string]interface{}
	for _, v := range members {
		if alert, ok := v.(map[string]interface{}); ok {
			if alertID, ok := alert["id"].(float64); ok && int64(alertID) == id {
				matchedAlert = alert
				break
			}
		}
	}

	if matchedAlert == nil {
		return nil, fmt.Errorf("alert with id '%d' not found", id)
	}

	// Return only the matched alert
	filteredData := map[string]interface{}{
		"alert": matchedAlert,
	}

	result := fmt.Sprintf("Alert %d on %s:\n\n%s", id, array, utils.FormatResponse(filteredData))
	return mcp.NewToolResultText(result), nil
}
