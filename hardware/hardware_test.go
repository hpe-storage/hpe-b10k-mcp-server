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

package hardware

import (
	"fmt"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestHandleListDisks(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list disks",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"disk1": map[string]interface{}{"id": 1},
					"disk2": map[string]interface{}{"id": 2},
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

			result, err := handleListDisks(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListPorts(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"port1": map[string]interface{}{"id": 1},
					"port2": map[string]interface{}{"id": 2},
					"port3": map[string]interface{}{"id": 3},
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

			result, err := handleListPorts(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListPortsInternal(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list internal ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"port1": map[string]interface{}{"id": 1},
				},
			},
			expectError: false,
		},
		{
			name: "no internal ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{},
			},
			expectError: false,
		},
		{
			name:        "missing array parameter",
			arguments:   map[string]interface{}{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: tt.mockData,
				Err:      tt.mockError,
			}

			result, err := handleListPortsInternal(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListPortsMgmt(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list management ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"mgmt1": map[string]interface{}{"id": 1},
					"mgmt2": map[string]interface{}{"id": 2},
				},
			},
			expectError: false,
		},
		{
			name:        "missing array parameter",
			arguments:   map[string]interface{}{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: tt.mockData,
				Err:      tt.mockError,
			}

			result, err := handleListPortsMgmt(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListSwitchPort(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list switch ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"port1": map[string]interface{}{"id": 1},
				},
			},
			expectError: false,
		},
		{
			name: "no switch ports",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{},
			},
			expectError: false,
		},
		{
			name:        "missing array parameter",
			arguments:   map[string]interface{}{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: tt.mockData,
				Err:      tt.mockError,
			}

			result, err := handleListSwitchPort(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListSwitches(t *testing.T) {
	tests := []struct {
		name        string
		arguments   map[string]interface{}
		mockData    map[string]interface{}
		mockError   error
		expectError bool
	}{
		{
			name: "successful list switches",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{
					"switch1": map[string]interface{}{"id": 1},
					"switch2": map[string]interface{}{"id": 2},
				},
			},
			expectError: false,
		},
		{
			name: "no switches",
			arguments: map[string]interface{}{
				"array": "test-array",
			},
			mockData: map[string]interface{}{
				"members": map[string]interface{}{},
			},
			expectError: false,
		},
		{
			name:        "missing array parameter",
			arguments:   map[string]interface{}{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: tt.mockData,
				Err:      tt.mockError,
			}

			result, err := handleListSwitches(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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

func TestHandleListTargets(t *testing.T) {
tests := []struct {
name        string
arguments   map[string]interface{}
mockData    map[string]interface{}
mockError   error
expectError bool
}{
{
name: "successful list targets",
arguments: map[string]interface{}{
"array": "test-array",
},
mockData: map[string]interface{}{
"members": map[string]interface{}{
"target1": map[string]interface{}{"nodeWwn": "50:01:43:80:18:1C:DC:D0"},
"target2": map[string]interface{}{"targetIqn": "iqn.2001-04.com.example:storage"},
},
},
expectError: false,
},
{
name: "no targets",
arguments: map[string]interface{}{
"array": "test-array",
},
mockData: map[string]interface{}{
"members": map[string]interface{}{},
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

			result, err := handleListTargets(testutils.NewMockCallToolRequest(tt.arguments), mock.MakeCollectionRequest)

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
