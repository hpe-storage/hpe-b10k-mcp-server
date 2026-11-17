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

package toolregistry

import (
	"context"
	"reflect"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
)

// fakeServer is a minimal ToolServer that records AddTool/DeleteTools calls
// and tracks which tool names are currently "registered".
type fakeServer struct {
	registered  map[string]bool
	addCalls    []string
	deleteCalls [][]string
}

func newFakeServer() *fakeServer {
	return &fakeServer{registered: make(map[string]bool)}
}

func (f *fakeServer) AddTool(tool mcp.Tool, _ server.ToolHandlerFunc) {
	f.registered[tool.Name] = true
	f.addCalls = append(f.addCalls, tool.Name)
}

func (f *fakeServer) DeleteTools(names ...string) {
	for _, n := range names {
		delete(f.registered, n)
	}
	f.deleteCalls = append(f.deleteCalls, append([]string(nil), names...))
}

func noopHandler(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return nil, nil
}

func TestRegisterRespectsInitialConfig(t *testing.T) {
	fs := newFakeServer()
	reg := New(fs)
	reg.ApplyConfig(toolconfig.Config{
		Tags: map[string]toolconfig.ToolOverride{
			"ransomware": {Enabled: false},
		},
	})

	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "list-alerts"}, noopHandler)
	reg.Tagged("ransomware").AddTool(mcp.Tool{Name: "list-ransomware"}, noopHandler)

	if !fs.registered["list-alerts"] {
		t.Errorf("expected list-alerts to be registered (no override)")
	}
	if fs.registered["list-ransomware"] {
		t.Errorf("expected list-ransomware to NOT be registered (tag disabled)")
	}
}

func TestApplyConfigTogglesLive(t *testing.T) {
	fs := newFakeServer()
	reg := New(fs)

	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "list-alerts"}, noopHandler)
	reg.Tagged("ransomware").AddTool(mcp.Tool{Name: "list-ransomware"}, noopHandler)

	if !fs.registered["list-alerts"] || !fs.registered["list-ransomware"] {
		t.Fatalf("expected both tools registered by default")
	}

	// Disable the ransomware tag live.
	reg.ApplyConfig(toolconfig.Config{
		Tags: map[string]toolconfig.ToolOverride{
			"ransomware": {Enabled: false},
		},
	})
	if fs.registered["list-ransomware"] {
		t.Errorf("expected list-ransomware to be deleted after disabling its tag")
	}
	if !fs.registered["list-alerts"] {
		t.Errorf("list-alerts should remain registered")
	}
	if len(fs.deleteCalls) != 1 || len(fs.deleteCalls[0]) != 1 || fs.deleteCalls[0][0] != "list-ransomware" {
		t.Errorf("unexpected DeleteTools calls: %v", fs.deleteCalls)
	}

	// Re-enable it via a per-tool override.
	reg.ApplyConfig(toolconfig.Config{
		Tools: map[string]toolconfig.ToolOverride{
			"list-ransomware": {Enabled: true},
		},
	})
	if !fs.registered["list-ransomware"] {
		t.Errorf("expected list-ransomware to be re-registered")
	}
}

func TestApplyConfigNoOpWhenUnchanged(t *testing.T) {
	fs := newFakeServer()
	reg := New(fs)
	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "list-alerts"}, noopHandler)

	cfg := toolconfig.Config{}
	reg.ApplyConfig(cfg)
	reg.ApplyConfig(cfg)

	if len(fs.addCalls) != 1 {
		t.Errorf("expected exactly one AddTool call (initial registration), got %d: %v", len(fs.addCalls), fs.addCalls)
	}
	if len(fs.deleteCalls) != 0 {
		t.Errorf("expected no DeleteTools calls, got %v", fs.deleteCalls)
	}
}

func TestCatalogSortedByTagThenName(t *testing.T) {
	fs := newFakeServer()
	reg := New(fs)
	reg.Tagged("storage").AddTool(mcp.Tool{Name: "list-volumes", Description: "list volumes"}, noopHandler)
	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "get-alert", Description: "get an alert"}, noopHandler)
	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "list-alerts", Description: "list alerts"}, noopHandler)

	catalog := reg.Catalog()
	var got []string
	for _, i := range catalog {
		got = append(got, i.Tag+"/"+i.Name)
	}
	want := []string{"alerts/get-alert", "alerts/list-alerts", "storage/list-volumes"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Catalog order = %v, want %v", got, want)
	}

	for _, i := range catalog {
		if !i.Enabled {
			t.Errorf("expected %s to be Enabled in catalog snapshot", i.Name)
		}
	}
}

func TestCatalogReflectsDisabledState(t *testing.T) {
	fs := newFakeServer()
	reg := New(fs)
	reg.ApplyConfig(toolconfig.Config{
		Tools: map[string]toolconfig.ToolOverride{"list-alerts": {Enabled: false}},
	})
	reg.Tagged("alerts").AddTool(mcp.Tool{Name: "list-alerts"}, noopHandler)

	catalog := reg.Catalog()
	if len(catalog) != 1 || catalog[0].Enabled {
		t.Errorf("expected list-alerts to show as disabled in catalog: %+v", catalog)
	}
}
