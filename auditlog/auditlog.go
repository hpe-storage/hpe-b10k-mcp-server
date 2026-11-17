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

package auditlog

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const defaultMaxRecords = 1000
const maxMaxRecords = 10000

// RequestFunc is a function that makes HTTP requests to the storage array.
type RequestFunc func(array, method, path string, body interface{}) (map[string]interface{}, error)

// RegisterAuditLogTools registers all audit log related tools.
func RegisterAuditLogTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeRequest RequestFunc) {

	srv.AddTool(mcp.Tool{
		Name: "list-auditlog",
		Description: "Query audit log records from GET /api/v3/auditlog. Returns user operations with " +
			"timestamps, result (Success/Failed/Requested), username, role, IP address, operation name, " +
			"object name, and message. Supports time range filtering (min-minutes or start-time+end-time), " +
			"substring filters on most fields, and a cap on returned records (default 1000, max 10000).",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"min-minutes": map[string]interface{}{
					"type":        "integer",
					"description": "Return records from the last N minutes. Mutually exclusive with start-time/end-time.",
				},
				"start-time": map[string]interface{}{
					"type":        "integer",
					"description": "Start of time range as Unix epoch seconds. Must be used together with end-time. Mutually exclusive with min-minutes.",
				},
				"end-time": map[string]interface{}{
					"type":        "integer",
					"description": "End of time range as Unix epoch seconds. Must be used together with start-time. Mutually exclusive with min-minutes.",
				},
				"username": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the username field.",
				},
				"role": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the role field.",
				},
				"ip-addr": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the client IP address field.",
				},
				"op-name": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the operation name field.",
				},
				"object-name": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the object name field.",
				},
				"result": map[string]interface{}{
					"type":        "string",
					"description": "Case-insensitive substring filter on the result field (e.g. Success, Failed, Requested).",
				},
				"max-records": map[string]interface{}{
					"type":        "integer",
					"description": fmt.Sprintf("Maximum number of records to return (default %d, max %d).", defaultMaxRecords, maxMaxRecords),
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleListAuditLog(request, makeRequest)
	})
}

func handleListAuditLog(request mcp.CallToolRequest, makeRequest RequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	q := url.Values{}

	// --- min-minutes ---
	minMinutesSet := false
	minMinutesFloat := request.GetFloat("min-minutes", math.NaN())
	if !math.IsNaN(minMinutesFloat) {
		if math.IsInf(minMinutesFloat, 0) || math.Trunc(minMinutesFloat) != minMinutesFloat {
			return nil, fmt.Errorf("invalid parameter: min-minutes must be an integer")
		}
		minMinutes := int64(minMinutesFloat)
		if minMinutes <= 0 {
			return nil, fmt.Errorf("invalid parameter: min-minutes must be a positive integer")
		}
		q.Set("minMinutes", strconv.FormatInt(minMinutes, 10))
		minMinutesSet = true
	}

	// --- start-time / end-time ---
	startTimeSet := false
	endTimeSet := false
	var startTime, endTime int64

	startFloat := request.GetFloat("start-time", math.NaN())
	if !math.IsNaN(startFloat) {
		if math.IsInf(startFloat, 0) || math.Trunc(startFloat) != startFloat {
			return nil, fmt.Errorf("invalid parameter: start-time must be an integer")
		}
		startTime = int64(startFloat)
		if startTime < 0 {
			return nil, fmt.Errorf("invalid parameter: start-time must be non-negative")
		}
		startTimeSet = true
	}

	endFloat := request.GetFloat("end-time", math.NaN())
	if !math.IsNaN(endFloat) {
		if math.IsInf(endFloat, 0) || math.Trunc(endFloat) != endFloat {
			return nil, fmt.Errorf("invalid parameter: end-time must be an integer")
		}
		endTime = int64(endFloat)
		if endTime < 0 {
			return nil, fmt.Errorf("invalid parameter: end-time must be non-negative")
		}
		endTimeSet = true
	}

	if minMinutesSet && (startTimeSet || endTimeSet) {
		return nil, fmt.Errorf("invalid parameters: min-minutes cannot be combined with start-time or end-time")
	}
	if startTimeSet != endTimeSet {
		return nil, fmt.Errorf("invalid parameters: start-time and end-time must be provided together")
	}
	if startTimeSet && endTimeSet && endTime < startTime {
		return nil, fmt.Errorf("invalid parameters: end-time must be >= start-time")
	}

	if startTimeSet {
		q.Set("startTime", strconv.FormatInt(startTime, 10))
		q.Set("endTime", strconv.FormatInt(endTime, 10))
	}

	// --- string filters ---
	for _, pair := range []struct{ mcpKey, apiKey string }{
		{"username", "username"},
		{"role", "role"},
		{"ip-addr", "ipAddr"},
		{"op-name", "opName"},
		{"object-name", "objectName"},
		{"result", "result"},
	} {
		if v := request.GetString(pair.mcpKey, ""); v != "" {
			q.Set(pair.apiKey, v)
		}
	}

	// --- max-records ---
	maxRecordsFloat := request.GetFloat("max-records", math.NaN())
	if !math.IsNaN(maxRecordsFloat) {
		if math.IsInf(maxRecordsFloat, 0) || math.Trunc(maxRecordsFloat) != maxRecordsFloat {
			return nil, fmt.Errorf("invalid parameter: max-records must be an integer")
		}
		maxRecords := int64(maxRecordsFloat)
		if maxRecords <= 0 {
			return nil, fmt.Errorf("invalid parameter: max-records must be a positive integer")
		}
		if maxRecords > maxMaxRecords {
			return nil, fmt.Errorf("invalid parameter: max-records exceeds maximum of %d", maxMaxRecords)
		}
		q.Set("maxRecords", strconv.FormatInt(maxRecords, 10))
	} else {
		q.Set("maxRecords", strconv.Itoa(defaultMaxRecords))
	}

	path := "/api/v3/auditlog"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}

	data, err := makeRequest(array, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	count := 0
	if total, ok := data["total"].(float64); ok && total >= 0 {
		count = int(total)
	} else {
		switch members := data["members"].(type) {
		case []interface{}:
			count = len(members)
		case map[string]interface{}:
			count = len(members)
		}
	}

	result := fmt.Sprintf("Found %d audit log record(s) on %s:\n\n%s", count, array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}
