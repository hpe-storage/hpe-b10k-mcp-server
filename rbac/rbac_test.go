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

package rbac

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// ---------------------------------------------------------------------------
// CheckAccess tests
// ---------------------------------------------------------------------------

func TestCheckAccess_BrowseUserOnNormalTool(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-volumes", []string{"browse"})
	if err != nil {
		t.Fatalf("expected browse user to access list-volumes, got: %v", err)
	}
}

func TestCheckAccess_BrowseUserOnAuditLog(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-auditlog", []string{"browse"})
	if err == nil {
		t.Fatal("expected browse user to be denied list-auditlog")
	}
}

func TestCheckAccess_BrowseUserOnEventLog(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-eventlog", []string{"browse"})
	if err == nil {
		t.Fatal("expected browse user to be denied list-eventlog")
	}
}

func TestCheckAccess_SuperUserOnEventLog(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-eventlog", []string{"super"})
	if err != nil {
		t.Fatalf("expected super user to access list-eventlog, got: %v", err)
	}
}

func TestCheckAccess_AuditUserOnAuditLog(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-auditlog", []string{"audit"})
	if err == nil {
		t.Fatal("expected audit user to be denied list-auditlog (now requires super)")
	}
}

func TestCheckAccess_AuditUserOnNormalTool(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-volumes", []string{"audit"})
	if err == nil {
		t.Fatal("expected audit-only user to be denied list-volumes")
	}
}

func TestCheckAccess_SuperUserOnAuditLog(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-auditlog", []string{"super"})
	if err != nil {
		t.Fatalf("expected super user to access list-auditlog, got: %v", err)
	}
}

func TestCheckAccess_SuperUserDeniedBrowseTool(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-volumes", []string{"super"})
	if err == nil {
		t.Fatal("expected super-only user to be denied list-volumes (requires browse)")
	}
}

func TestCheckAccess_BrowseAndSuperUserAccessAll(t *testing.T) {
	p := NewDefaultPolicy()
	roles := []string{"browse", "super"}
	if err := p.CheckAccess("list-volumes", roles); err != nil {
		t.Errorf("expected browse+super to access list-volumes: %v", err)
	}
	if err := p.CheckAccess("list-auditlog", roles); err != nil {
		t.Errorf("expected browse+super to access list-auditlog: %v", err)
	}
}

func TestCheckAccess_MultipleRoles(t *testing.T) {
	p := NewDefaultPolicy()
	// User with both browse and audit roles — audit no longer grants
	// list-auditlog (it requires super now), but browse grants normal tools.
	roles := []string{"browse", "audit"}
	if err := p.CheckAccess("list-volumes", roles); err != nil {
		t.Errorf("expected browse+audit user to access list-volumes: %v", err)
	}
	if err := p.CheckAccess("list-auditlog", roles); err == nil {
		t.Error("expected browse+audit user to be denied list-auditlog (requires super)")
	}
}

func TestCheckAccess_UnknownRoleDenied(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-auditlog", []string{"editor"})
	if err == nil {
		t.Fatal("expected unknown role to be denied list-auditlog")
	}
}

func TestCheckAccess_EmptyRoles(t *testing.T) {
	p := NewDefaultPolicy()
	err := p.CheckAccess("list-volumes", nil)
	if err == nil {
		t.Fatal("expected empty roles to be denied")
	}
}

// ---------------------------------------------------------------------------
// SetToolRoles / AllowedRoles tests
// ---------------------------------------------------------------------------

func TestSetToolRoles_Override(t *testing.T) {
	p := NewDefaultPolicy()
	p.SetToolRoles("list-volumes", []string{"edit"})
	if err := p.CheckAccess("list-volumes", []string{"edit"}); err != nil {
		t.Fatalf("expected edit user to access list-volumes after override: %v", err)
	}
	if err := p.CheckAccess("list-volumes", []string{"browse"}); err == nil {
		t.Fatal("expected browse user to be denied list-volumes after override")
	}
}

func TestSetToolRoles_RemoveOverride(t *testing.T) {
	p := NewDefaultPolicy()
	p.SetToolRoles("list-auditlog", nil)
	// Should fall back to default "browse"
	if err := p.CheckAccess("list-auditlog", []string{"browse"}); err != nil {
		t.Fatalf("expected browse user after removing override: %v", err)
	}
}

func TestAllowedRoles_Default(t *testing.T) {
	p := NewDefaultPolicy()
	roles := p.AllowedRoles("some-unknown-tool")
	if len(roles) != 1 || roles[0] != "browse" {
		t.Errorf("expected [browse] for unknown tool, got %v", roles)
	}
}

// ---------------------------------------------------------------------------
// GuardedServer tests
// ---------------------------------------------------------------------------

// mockAddTooler records AddTool calls for testing.
type mockAddTooler struct {
	tools    []mcp.Tool
	handlers []server.ToolHandlerFunc
}

func (m *mockAddTooler) AddTool(tool mcp.Tool, handler server.ToolHandlerFunc) {
	m.tools = append(m.tools, tool)
	m.handlers = append(m.handlers, handler)
}

func TestGuardedServer_AllowsBrowseOnNormalTool(t *testing.T) {
	mock := &mockAddTooler{}
	policy := NewDefaultPolicy()
	lookup := func(array string) ([]string, error) {
		return []string{"browse"}, nil
	}
	gs := NewGuardedServer(mock, policy, lookup)

	called := false
	gs.AddTool(mcp.Tool{Name: "list-volumes"}, func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		called = true
		return mcp.NewToolResultText("ok"), nil
	})

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"array": "test"}
	result, err := mock.handlers[0](context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("inner handler was not called")
	}
	if result == nil {
		t.Fatal("expected result")
	}
}

func TestGuardedServer_DeniesBrowseOnAuditLog(t *testing.T) {
	mock := &mockAddTooler{}
	policy := NewDefaultPolicy()
	lookup := func(array string) ([]string, error) {
		return []string{"browse"}, nil
	}
	gs := NewGuardedServer(mock, policy, lookup)

	gs.AddTool(mcp.Tool{Name: "list-auditlog"}, func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t.Fatal("inner handler should not be called")
		return nil, nil
	})

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"array": "test"}
	_, err := mock.handlers[0](context.Background(), req)
	if err == nil {
		t.Fatal("expected access denied error")
	}
}

func TestGuardedServer_NoArrayParam_SkipsRBAC(t *testing.T) {
	mock := &mockAddTooler{}
	policy := NewDefaultPolicy()
	lookup := func(array string) ([]string, error) {
		t.Fatal("role lookup should not be called for tools without array param")
		return nil, nil
	}
	gs := NewGuardedServer(mock, policy, lookup)

	called := false
	gs.AddTool(mcp.Tool{Name: "list-configured-arrays"}, func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		called = true
		return mcp.NewToolResultText("ok"), nil
	})

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{}
	_, err := mock.handlers[0](context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("inner handler was not called")
	}
}

func TestGuardedServer_SuperAllowsAuditLog(t *testing.T) {
	mock := &mockAddTooler{}
	policy := NewDefaultPolicy()
	lookup := func(array string) ([]string, error) {
		return []string{"super"}, nil
	}
	gs := NewGuardedServer(mock, policy, lookup)

	called := false
	gs.AddTool(mcp.Tool{Name: "list-auditlog"}, func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		called = true
		return mcp.NewToolResultText("ok"), nil
	})

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"array": "test"}
	_, err := mock.handlers[0](context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("inner handler was not called")
	}
}

func TestGuardedServer_SuperDeniedBrowseTool(t *testing.T) {
	mock := &mockAddTooler{}
	policy := NewDefaultPolicy()
	lookup := func(array string) ([]string, error) {
		return []string{"super"}, nil
	}
	gs := NewGuardedServer(mock, policy, lookup)

	gs.AddTool(mcp.Tool{Name: "list-volumes"}, func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t.Fatal("inner handler should not be called")
		return nil, nil
	})

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"array": "test"}
	_, err := mock.handlers[0](context.Background(), req)
	if err == nil {
		t.Fatal("expected super-only user to be denied browse-required tool")
	}
}
