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

package testutils

import (
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// MockServer implements the interface expected by Register*Tools functions
type MockServer struct {
	Tools    map[string]mcp.Tool
	Handlers map[string]server.ToolHandlerFunc
}

func NewMockServer() *MockServer {
	return &MockServer{
		Tools:    make(map[string]mcp.Tool),
		Handlers: make(map[string]server.ToolHandlerFunc),
	}
}

func (m *MockServer) AddTool(tool mcp.Tool, handler server.ToolHandlerFunc) {
	m.Tools[tool.Name] = tool
	m.Handlers[tool.Name] = handler
}

// MockMCPServer provides mock implementations for testing
type MockMCPServer struct {
	Response        map[string]interface{}
	Err             error
	LastRequestBody interface{}
}

func (m *MockMCPServer) MakeRequest(array, method, path string, body interface{}) (map[string]interface{}, error) {
	m.LastRequestBody = body
	if m.Err != nil {
		return nil, m.Err
	}
	return m.Response, nil
}

func (m *MockMCPServer) MakeCollectionRequest(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return m.Response, nil
}

// NewMockCallToolRequest creates a mock CallToolRequest with the given arguments
func NewMockCallToolRequest(args map[string]interface{}) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "test-tool",
			Arguments: args,
		},
	}
}
