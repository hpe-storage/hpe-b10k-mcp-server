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

package csusw

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestHandleGetSoftwareRecommendations(t *testing.T) {
	tests := []struct {
		name           string
		arguments      map[string]interface{}
		mockResponse   map[string]interface{}
		mockError      error
		expectedError  string
		expectedOutput string
	}{
		{
			name: "successful recommendations with members",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"members": map[string]interface{}{
					"rec1": map[string]interface{}{
						"version": "10.6.0",
						"status":  "ready",
					},
				},
			},
			expectedOutput: "Found 1 software update recommendation(s) on 10.0.0.1:",
		},
		{
			name: "no recommendations available",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"members": map[string]interface{}{},
			},
			expectedOutput: "No software update recommendations available on 10.0.0.1",
		},
		{
			name: "missing array parameter",
			arguments: map[string]interface{}{
				"array": "",
			},
			expectedError: "missing required parameter: array",
		},
		{
			name: "API request error",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockError:     fmt.Errorf("connection timeout"),
			expectedError: "connection timeout",
		},
		{
			name: "response without members",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"total": 0,
			},
			expectedOutput: "total",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockResponse, nil
			}

			result, err := handleGetSoftwareRecommendations(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.expectedError != "" {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.expectedError)
				} else if !strings.Contains(err.Error(), tt.expectedError) {
					t.Errorf("expected error containing %q, got %q", tt.expectedError, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result == nil {
				t.Fatal("expected result, got nil")
			}

			if len(result.Content) == 0 {
				t.Fatal("expected content in result")
			}

			textContent, ok := result.Content[0].(mcp.TextContent)
			if !ok {
				t.Fatal("expected TextContent")
			}

			if !strings.Contains(textContent.Text, tt.expectedOutput) {
				t.Errorf("expected output to contain %q, got %q", tt.expectedOutput, textContent.Text)
			}
		})
	}
}

func TestHandleGetSoftwareStatus(t *testing.T) {
	tests := []struct {
		name           string
		arguments      map[string]interface{}
		mockResponse   map[string]interface{}
		mockError      error
		expectedError  string
		expectedOutput string
	}{
		{
			name: "successful status with members",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"members": map[string]interface{}{
					"status1": map[string]interface{}{
						"state":    "in_progress",
						"progress": 50,
					},
				},
			},
			expectedOutput: "Found 1 software update status record(s) on 10.0.0.1:",
		},
		{
			name: "no status records",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"members": map[string]interface{}{},
			},
			expectedOutput: "No software update status records on 10.0.0.1",
		},
		{
			name: "missing array parameter",
			arguments: map[string]interface{}{
				"array": "",
			},
			expectedError: "missing required parameter: array",
		},
		{
			name: "API request error",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockError:     fmt.Errorf("unauthorized"),
			expectedError: "unauthorized",
		},
		{
			name: "response without members",
			arguments: map[string]interface{}{
				"array": "10.0.0.1",
			},
			mockResponse: map[string]interface{}{
				"total": 0,
			},
			expectedOutput: "total",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockResponse, nil
			}

			result, err := handleGetSoftwareStatus(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.expectedError != "" {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.expectedError)
				} else if !strings.Contains(err.Error(), tt.expectedError) {
					t.Errorf("expected error containing %q, got %q", tt.expectedError, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result == nil {
				t.Fatal("expected result, got nil")
			}

			if len(result.Content) == 0 {
				t.Fatal("expected content in result")
			}

			textContent, ok := result.Content[0].(mcp.TextContent)
			if !ok {
				t.Fatal("expected TextContent")
			}

			if !strings.Contains(textContent.Text, tt.expectedOutput) {
				t.Errorf("expected output to contain %q, got %q", tt.expectedOutput, textContent.Text)
			}
		})
	}
}

func TestRegisterCSUSWTools(t *testing.T) {
	mockServer := testutils.NewMockServer()
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	RegisterCSUSWTools(mockServer, mockCollectionRequest)

	expectedTools := []string{
		"get-software-recommendations",
		"get-software-status",
	}

	if len(mockServer.Tools) != len(expectedTools) {
		t.Errorf("expected %d tools, got %d", len(expectedTools), len(mockServer.Tools))
	}

	for _, expectedTool := range expectedTools {
		if _, found := mockServer.Tools[expectedTool]; !found {
			t.Errorf("expected tool %q not registered", expectedTool)
		}
	}
}
