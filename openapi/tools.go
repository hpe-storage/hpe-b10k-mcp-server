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

package openapi

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// GetDocStatusFunc returns the wsApiVersion and cached document size (in bytes)
// for the named array.  It deliberately does NOT expose the document contents;
// the OpenAPI doc is an internal server-side resource and must never be
// surfaced to the AI agent.
type GetDocStatusFunc func(array string) (version string, sizeBytes int, ok bool)

// GetDocBytesFunc returns the raw OpenAPI document for an array.  This is for
// INTERNAL USE in tool handlers only — the bytes must never be forwarded to
// the AI agent.
type GetDocBytesFunc func(array string) (doc []byte, ok bool)

// RegisterOpenAPITools registers:
//   - get-openapi-doc-status: version/size metadata only, safe for AI
//   - describe-resource: field descriptions extracted from the schema, safe for AI
//
// IMPORTANT: when adding a new tool here, update the "Available Tools" section
// of README.md to match.
func RegisterOpenAPITools(
	srv interface {
		AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
	},
	getStatus GetDocStatusFunc,
	getDoc GetDocBytesFunc,
) {
	registerStatusTool(srv, getStatus)
	registerDescribeResourceTool(srv, getDoc)
}

func registerStatusTool(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, getStatus GetDocStatusFunc) {
	srv.AddTool(mcp.Tool{
		Name:        "get-openapi-doc-status",
		Description: "Show the cached OpenAPI document status for an array. Returns the wsApiVersion and document size. The document itself is never returned; it is an internal server resource used for schema validation and field lookups.",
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
		array := request.GetString("array", "")
		if array == "" {
			return nil, fmt.Errorf("missing required parameter: array")
		}
		version, sizeBytes, ok := getStatus(array)
		if !ok {
			return mcp.NewToolResultText(fmt.Sprintf(
				"OpenAPI document for %s: not yet cached (connect to the array first)", array,
			)), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf(
			"OpenAPI document for %s:\n  wsApiVersion: %s\n  size: %.1f KB\n  status: cached",
			array, version, float64(sizeBytes)/1024,
		)), nil
	})
}

func registerDescribeResourceTool(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, getDoc GetDocBytesFunc) {
	// Build the resource list once for the description.
	names := AllowedResourceNames()
	sort.Strings(names)
	resourceList := strings.Join(names, ", ")

	srv.AddTool(mcp.Tool{
		Name: "describe-resource",
		Description: fmt.Sprintf(
			"Returns field names, types, and descriptions for a resource type, "+
				"extracted from the array's own API schema at runtime. "+
				"Call this tool before interpreting or filtering results from list-* tools "+
				"to understand what each field means. "+
				"Supported resources: %s. "+
				"Note: snapshots are a filtered view of volumes; use resource=volumes. "+
				"Note: the volumes schema combines fields from /api/v3/volumes and /api/v3/volumecapacity.",
			resourceList,
		),
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"resource": map[string]interface{}{
					"type":        "string",
					"description": "Resource type to describe (e.g. volumes, hosts, vluns, cpgs)",
				},
			},
			Required: []string{"array", "resource"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		array := request.GetString("array", "")
		resource := request.GetString("resource", "")
		if array == "" {
			return nil, fmt.Errorf("missing required parameter: array")
		}
		if resource == "" {
			return nil, fmt.Errorf("missing required parameter: resource")
		}

		doc, ok := getDoc(array)
		if !ok {
			return mcp.NewToolResultText(fmt.Sprintf(
				"Schema for %q not available: the OpenAPI document has not been cached for %s. "+
					"If you just connected, the background fetch may still be in progress — retry in a moment. "+
					"If the problem persists, try reconnecting.",
				resource, array,
			)), nil
		}

		fields, err := DescribeResource(doc, resource)
		if err != nil {
			return nil, err
		}
		if len(fields) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf(
				"No field definitions found for resource %q in the cached API document.", resource,
			)), nil
		}

		return mcp.NewToolResultText(formatFields(resource, fields)), nil
	})
}

// formatFields renders FieldInfo entries as a human-readable table.
func formatFields(resource string, fields []FieldInfo) string {
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Name < fields[j].Name
	})

	var sb strings.Builder
	_, _ = fmt.Fprintf(&sb, "Schema for %s:\n\n", resource)

	for _, f := range fields {
		_, _ = fmt.Fprintf(&sb, "  %-30s  %s\n", f.Name, f.Type)
		if f.Description != "" {
			_, _ = fmt.Fprintf(&sb, "    %s\n", f.Description)
		}
		if len(f.EnumValues) > 0 {
			_, _ = fmt.Fprintf(&sb, "    Values: %s\n", strings.Join(f.EnumValues, " | "))
		}
	}
	return sb.String()
}
