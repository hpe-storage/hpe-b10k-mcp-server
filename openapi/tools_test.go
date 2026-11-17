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
	"encoding/json"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterOpenAPITools(t *testing.T) {
	srv := testutils.NewMockServer()
	RegisterOpenAPITools(
		srv,
		func(array string) (string, int, bool) { return "", 0, false },
		func(array string) ([]byte, bool) { return nil, false },
	)

	for _, name := range []string{"get-openapi-doc-status", "describe-resource"} {
		if _, ok := srv.Tools[name]; !ok {
			t.Fatalf("expected tool %q to be registered", name)
		}
		if _, ok := srv.Handlers[name]; !ok {
			t.Fatalf("expected handler %q to be registered", name)
		}
	}
}

func TestGetOpenAPIDocStatusHandler(t *testing.T) {
	srv := testutils.NewMockServer()
	RegisterOpenAPITools(
		srv,
		func(array string) (string, int, bool) {
			if array == "array-a" {
				return "3.7.0.25", 2048, true
			}
			return "", 0, false
		},
		func(array string) ([]byte, bool) { return nil, false },
	)

	handler := srv.Handlers["get-openapi-doc-status"]

	t.Run("missing required array", func(t *testing.T) {
		_, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{}))
		if err == nil || !strings.Contains(err.Error(), "missing required parameter: array") {
			t.Fatalf("expected missing array error, got: %v", err)
		}
	})

	t.Run("not cached", func(t *testing.T) {
		res, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"array": "array-b",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		textContent, ok := res.Content[0].(mcp.TextContent)
		if !ok {
			t.Fatal("expected text content")
		}
		if !strings.Contains(textContent.Text, "not yet cached") {
			t.Fatalf("expected not cached message, got: %s", textContent.Text)
		}
	})

	t.Run("cached", func(t *testing.T) {
		res, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"array": "array-a",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		textContent, ok := res.Content[0].(mcp.TextContent)
		if !ok {
			t.Fatal("expected text content")
		}
		if !strings.Contains(textContent.Text, "wsApiVersion: 3.7.0.25") {
			t.Fatalf("missing wsApiVersion in output: %s", textContent.Text)
		}
		if !strings.Contains(textContent.Text, "status: cached") {
			t.Fatalf("missing cached status in output: %s", textContent.Text)
		}
	})
}

func TestDescribeResourceHandler(t *testing.T) {
	docMap := map[string]interface{}{
		"paths": map[string]interface{}{
			"/api/v3/volumes": map[string]interface{}{
				"get": map[string]interface{}{
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/VolumeCollection",
									},
								},
							},
						},
					},
				},
			},
		},
		"components": map[string]interface{}{
			"schemas": map[string]interface{}{
				"VolumeCollection": map[string]interface{}{
					"properties": map[string]interface{}{
						"members": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"$ref": "#/components/schemas/VolumeDetails",
							},
						},
					},
				},
				"VolumeDetails": map[string]interface{}{
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Volume name",
						},
					},
				},
			},
		},
	}
	docBytes, err := json.Marshal(docMap)
	if err != nil {
		t.Fatalf("failed to marshal test OpenAPI doc: %v", err)
	}

	srv := testutils.NewMockServer()
	RegisterOpenAPITools(
		srv,
		func(array string) (string, int, bool) { return "", 0, false },
		func(array string) ([]byte, bool) {
			if array == "array-a" {
				return docBytes, true
			}
			return nil, false
		},
	)
	handler := srv.Handlers["describe-resource"]

	t.Run("missing required parameters", func(t *testing.T) {
		_, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"resource": "volumes",
		}))
		if err == nil || !strings.Contains(err.Error(), "missing required parameter: array") {
			t.Fatalf("expected missing array error, got: %v", err)
		}

		_, err = handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"array": "array-a",
		}))
		if err == nil || !strings.Contains(err.Error(), "missing required parameter: resource") {
			t.Fatalf("expected missing resource error, got: %v", err)
		}
	})

	t.Run("not cached yet", func(t *testing.T) {
		res, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"array":    "array-b",
			"resource": "volumes",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		textContent, ok := res.Content[0].(mcp.TextContent)
		if !ok {
			t.Fatal("expected text content")
		}
		if !strings.Contains(textContent.Text, "not been cached") {
			t.Fatalf("expected cache-miss message, got: %s", textContent.Text)
		}
	})

	t.Run("success response does not include raw OpenAPI bytes", func(t *testing.T) {
		res, err := handler(context.Background(), testutils.NewMockCallToolRequest(map[string]interface{}{
			"array":    "array-a",
			"resource": "volumes",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		textContent, ok := res.Content[0].(mcp.TextContent)
		if !ok {
			t.Fatal("expected text content")
		}
		if !strings.Contains(textContent.Text, "Schema for volumes:") {
			t.Fatalf("expected schema heading, got: %s", textContent.Text)
		}
		if !strings.Contains(textContent.Text, "name") {
			t.Fatalf("expected field details in response, got: %s", textContent.Text)
		}
		if strings.Contains(textContent.Text, string(docBytes)) {
			t.Fatalf("response should never contain raw OpenAPI bytes")
		}
	})
}
