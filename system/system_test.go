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
	"fmt"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestHandleGetSystems(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{
				"system1": map[string]interface{}{"id": 1},
			},
		},
	}

	result, err := handleGetSystems(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleGetHealth(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{
				"system1": map[string]interface{}{
					"checkSystem": map[string]interface{}{
						"components": []interface{}{},
					},
				},
			},
		},
	}

	result, err := handleGetHealth(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleGetSysCapacity(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"totalCapacity": 1000,
		},
	}

	result, err := handleGetSysCapacity(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListOsInfo(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list osinfo",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"osinfo1": map[string]interface{}{
						"maxLunID":        16383,
						"hostOsPersonas": 4095,
					},
				},
			},
			expectError: false,
		},
		{
			name:        "missing array parameter",
			arguments:   map[string]interface{}{},
			expectError: true,
		},
		{
			name: "API error",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockError:   fmt.Errorf("API error"),
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: tt.mockData,
				Err:      tt.mockError,
			}

			result, err := handleListOsInfo(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

			if tt.expectError {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Error("expected result but got nil")
			}
		})
	}
}
