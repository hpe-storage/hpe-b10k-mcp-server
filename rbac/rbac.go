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

// Package rbac provides per-tool role-based access control for the MCP server.
//
// A Policy maps tool names to the set of roles that are allowed to invoke them.
// Tools not explicitly listed in the policy default to requiring the "browse"
// role.
package rbac

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// defaultRequiredRole is the role required by tools that are not explicitly
// listed in the policy.
const defaultRequiredRole = "browse"

// RoleLookupFunc returns the roles for a connected array session identified
// by its hostname or alias.  It returns an error if no active session exists.
type RoleLookupFunc func(array string) ([]string, error)

// Policy maps tool names to allowed roles.
type Policy struct {
	toolRoles map[string][]string
}

// NewDefaultPolicy returns the default RBAC policy.
//
// By default every tool requires "browse".  Only tools that need a different
// set of roles are listed explicitly.
func NewDefaultPolicy() *Policy {
	return &Policy{
		toolRoles: map[string][]string{
			"list-auditlog": {"super"},
			"list-eventlog": {"super"},
		},
	}
}

// SetToolRoles configures the allowed roles for a tool name, replacing any
// previous entry.  Pass nil or an empty slice to remove an override (the tool
// will fall back to requiring "browse").
func (p *Policy) SetToolRoles(toolName string, roles []string) {
	if len(roles) == 0 {
		delete(p.toolRoles, toolName)
		return
	}
	p.toolRoles[toolName] = roles
}

// AllowedRoles returns the roles permitted to invoke toolName.  If no
// explicit entry exists the default ("browse") is returned.
func (p *Policy) AllowedRoles(toolName string) []string {
	if roles, ok := p.toolRoles[toolName]; ok {
		return roles
	}
	return []string{defaultRequiredRole}
}

// CheckAccess returns nil when a user with userRoles is allowed to invoke
// toolName, or an error describing the denied access.
func (p *Policy) CheckAccess(toolName string, userRoles []string) error {
	allowed := p.AllowedRoles(toolName)
	for _, a := range allowed {
		for _, u := range userRoles {
			if a == u {
				return nil
			}
		}
	}

	return fmt.Errorf(
		"access denied: tool %q requires one of roles [%s], but session has roles [%s]",
		toolName,
		strings.Join(allowed, ", "),
		strings.Join(userRoles, ", "),
	)
}

// GuardedServer wraps an MCP server's AddTool method with automatic RBAC
// enforcement.  Every tool registered through a GuardedServer has its handler
// wrapped so that the user's session roles are checked before the handler
// executes.
//
// Tools that do not include an "array" parameter in their request are passed
// through without an RBAC check (they operate outside the scope of a
// per-array session).
type GuardedServer struct {
	inner interface {
		AddTool(mcp.Tool, server.ToolHandlerFunc)
	}
	policy     *Policy
	roleLookup RoleLookupFunc
}

// NewGuardedServer creates a GuardedServer.  roleLookup must return the
// roles for a given array identifier (hostname or alias).
func NewGuardedServer(
	srv interface {
		AddTool(mcp.Tool, server.ToolHandlerFunc)
	},
	policy *Policy,
	roleLookup RoleLookupFunc,
) *GuardedServer {
	return &GuardedServer{
		inner:      srv,
		policy:     policy,
		roleLookup: roleLookup,
	}
}

// AddTool registers a tool with the inner server after wrapping its handler
// with an RBAC check.
func (g *GuardedServer) AddTool(tool mcp.Tool, handler server.ToolHandlerFunc) {
	toolName := tool.Name
	g.inner.AddTool(tool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		array := request.GetString("array", "")
		if array == "" {
			// No array parameter — tool operates outside per-array scope.
			return handler(ctx, request)
		}

		roles, err := g.roleLookup(array)
		if err != nil {
			return nil, err
		}

		if err := g.policy.CheckAccess(toolName, roles); err != nil {
			return nil, err
		}

		return handler(ctx, request)
	})
}
