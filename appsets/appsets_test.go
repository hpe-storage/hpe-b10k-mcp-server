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
	"fmt"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestHandleGetApplicationSet(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]interface{}
		mockData  map[string]interface{}
		mockError error
		wantError bool
		errMsg    string
	}{
		{
			name: "successful get",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "test-appset",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{
						"name": "test-appset",
						"id":   "123",
					},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name: "missing array parameter",
			arguments: map[string]interface{}{
				"name": "test-appset",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "missing name parameter",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "api error",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "test-appset",
			},
			mockError: fmt.Errorf("connection failed"),
			wantError: true,
		},
		{
			name: "not found",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "missing-appset",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{},
				"version": "1.0",
			},
			wantError: true,
			errMsg:    "not found",
		},
		{
			name: "name mismatch",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "wanted-appset",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{
						"name": "different-appset",
						"id":   "123",
					},
				},
				"version": "1.0",
			},
			wantError: true,
			errMsg:    "not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockData, nil
			}

			result, err := handleGetApplicationSet(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Errorf("expected result but got nil")
			}
		})
	}
}

func TestHandleListApplicationSets(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]interface{}
		mockData  map[string]interface{}
		mockError error
		wantError bool
		errMsg    string
	}{
		{
			name: "successful list with members",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{"name": "appset1"},
					"uid2": map[string]interface{}{"name": "appset2"},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name: "empty list",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name:      "missing array parameter",
			arguments: map[string]interface{}{},
			wantError: true,
			errMsg:    "missing required parameter",
		},
		{
			name: "api error",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockError: fmt.Errorf("connection failed"),
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockData, nil
			}

			result, err := handleListApplicationSets(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Errorf("expected result but got nil")
			}
		})
	}
}

func TestHandleListSchedules(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]interface{}
		mockData  map[string]interface{}
		mockError error
		wantError bool
		errMsg    string
	}{
		{
			name: "successful list",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{"name": "schedule1"},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name:      "missing array parameter",
			arguments: map[string]interface{}{},
			wantError: true,
			errMsg:    "missing required parameter",
		},
		{
			name: "api error",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockError: fmt.Errorf("connection failed"),
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockData, nil
			}

			result, err := handleListSchedules(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Errorf("expected result but got nil")
			}
		})
	}
}

func TestHandleGetSchedule(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]interface{}
		mockData  map[string]interface{}
		mockError error
		wantError bool
		errMsg    string
	}{
		{
			name: "successful get",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "test-schedule",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{
						"name": "test-schedule",
					},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name: "missing array parameter",
			arguments: map[string]interface{}{
				"name": "test-schedule",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "missing name parameter",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "api error",
			arguments: map[string]interface{}{
				"array": "test-array",
				"name":  "test-schedule",
			},
			mockError: fmt.Errorf("connection failed"),
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockData, nil
			}

			result, err := handleGetSchedule(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Errorf("expected result but got nil")
			}
		})
	}
}

func TestHandleFindVVSetSchedules(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]interface{}
		mockData  map[string]interface{}
		mockError error
		wantError bool
		errMsg    string
	}{
		{
			name: "found schedules",
			arguments: map[string]interface{}{
				"array":      "test-array",
				"vvset-name": "my-vvset",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{
						"name":    "schedule1",
						"command": "createsv -ro set:my-vvset",
					},
					"uid2": map[string]interface{}{
						"name":    "schedule2",
						"command": "createsv set:other-vvset",
					},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name: "no matching schedules",
			arguments: map[string]interface{}{
				"array":      "test-array",
				"vvset-name": "missing-vvset",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"uid1": map[string]interface{}{
						"name":    "schedule1",
						"command": "createsv set:other-vvset",
					},
				},
				"version": "1.0",
			},
			wantError: false,
		},
		{
			name: "missing array parameter",
			arguments: map[string]interface{}{
				"vvset-name": "my-vvset",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "missing vvset-name parameter",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			wantError: true,
			errMsg:    "missing required parameters",
		},
		{
			name: "api error",
			arguments: map[string]interface{}{
				"array":      "test-array",
				"vvset-name": "my-vvset",
			},
			mockError: fmt.Errorf("connection failed"),
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
				if tt.mockError != nil {
					return nil, tt.mockError
				}
				return tt.mockData, nil
			}

			result, err := handleFindVVSetSchedules(testutils.NewMockCallToolRequest(tt.arguments), mockRequest)

			if tt.wantError {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Errorf("expected result but got nil")
			}
		})
	}
}

func TestRegisterAppSetTools(t *testing.T) {
	mockServer := testutils.NewMockServer()

	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{}, nil
	}

	RegisterAppSetTools(mockServer, mockCollectionRequest)

	expectedTools := []string{
		"get-applicationset",
		"list-applicationsets",
		"list-schedules",
		"get-schedule",
		"find-vvset-schedules",
	}

	for _, toolName := range expectedTools {
		if _, exists := mockServer.Tools[toolName]; !exists {
			t.Errorf("expected tool '%s' to be registered", toolName)
		}
	}

	if len(mockServer.Tools) != len(expectedTools) {
		t.Errorf("expected %d tools, got %d", len(expectedTools), len(mockServer.Tools))
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
