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

// Package toolregistry intercepts MCP tool registration so that individual
// tools (and whole tags/categories of tools, derived from the Go package
// that registers them) can be enabled or disabled at runtime, driven by a
// toolconfig.Config.
//
// Registry sits on the same AddTool seam already used by rbac.GuardedServer:
// each Register*Tools(...) call in mcp-server/mcpserver.go is handed a
// Registry.Tagged(tag) adapter instead of the raw server, so registration
// requests can be recorded (for cataloging/listing) and selectively
// forwarded to the real MCP server only when enabled.
package toolregistry

import (
	"sort"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
)

// ToolServer is the subset of *server.MCPServer used by Registry to register
// and unregister tools.
type ToolServer interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
	DeleteTools(names ...string)
}

// AddTooler matches the AddTool-only interface expected by rbac.GuardedServer
// and by the Register*Tools functions in each tool package.
type AddTooler interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}

// Info is a read-only snapshot of a registered tool's metadata, used for
// listing/cataloging (e.g. by the `tools` CLI subcommand).
type Info struct {
	Name        string
	Tag         string
	Description string
	Enabled     bool
}

type entry struct {
	tag        string
	tool       mcp.Tool
	handler    server.ToolHandlerFunc
	registered bool
}

// Registry tracks every tool registered through it and reflects the desired
// enabled/disabled state (per toolconfig.Config) onto the underlying
// ToolServer.
type Registry struct {
	mu      sync.Mutex
	server  ToolServer
	cfg     toolconfig.Config
	entries map[string]entry
}

// New creates a Registry that registers/unregisters tools on srv.
func New(srv ToolServer) *Registry {
	return &Registry{
		server:  srv,
		entries: make(map[string]entry),
	}
}

// Tagged returns an AddTooler that records every tool registered through it
// as belonging to tag, and forwards the registration decision to the
// Registry.
func (r *Registry) Tagged(tag string) AddTooler {
	return taggedAdder{tag: tag, reg: r}
}

type taggedAdder struct {
	tag string
	reg *Registry
}

func (t taggedAdder) AddTool(tool mcp.Tool, handler server.ToolHandlerFunc) {
	t.reg.register(t.tag, tool, handler)
}

// register records tool under tag and registers it with the underlying
// server immediately if it is currently enabled.
//
// The registry's mutex is held for the entire duration of this call,
// including the underlying r.server.AddTool call, so that a concurrent
// ApplyConfig (e.g. triggered by an fsnotify config reload while tools are
// still being registered at startup) cannot observe the entry as disabled
// and issue a DeleteTools before this AddTool has actually run — that
// ordering could otherwise leave the tool registered on the live server
// even though the registry believes it is disabled.
func (r *Registry) register(tag string, tool mcp.Tool, handler server.ToolHandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()

	enabled := r.cfg.IsEnabled(tool.Name, tag)
	e := entry{tag: tag, tool: tool, handler: handler, registered: enabled}
	r.entries[tool.Name] = e

	if enabled {
		r.server.AddTool(tool, handler)
	}
}

// ApplyConfig recomputes the desired enabled state of every registered tool
// against cfg and applies only the changes (AddTool for newly-enabled tools,
// DeleteTools for newly-disabled ones) to the underlying server.
//
// The registry's mutex is held for the entire duration of this call so it
// cannot interleave with a concurrent register() call — see register's
// comment for why that interleaving would be unsafe.
func (r *Registry) ApplyConfig(cfg toolconfig.Config) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cfg = cfg

	var toDelete []string
	var toAdd []entry
	for name, e := range r.entries {
		want := cfg.IsEnabled(name, e.tag)
		switch {
		case want && !e.registered:
			e.registered = true
			r.entries[name] = e
			toAdd = append(toAdd, e)
		case !want && e.registered:
			e.registered = false
			r.entries[name] = e
			toDelete = append(toDelete, name)
		}
	}

	if len(toDelete) > 0 {
		r.server.DeleteTools(toDelete...)
	}
	for _, e := range toAdd {
		r.server.AddTool(e.tool, e.handler)
	}
}

// Catalog returns a snapshot of every tool ever registered through the
// Registry, sorted by tag then name.
func (r *Registry) Catalog() []Info {
	r.mu.Lock()
	defer r.mu.Unlock()

	infos := make([]Info, 0, len(r.entries))
	for name, e := range r.entries {
		infos = append(infos, Info{
			Name:        name,
			Tag:         e.tag,
			Description: e.tool.Description,
			Enabled:     e.registered,
		})
	}
	sort.Slice(infos, func(i, j int) bool {
		if infos[i].Tag != infos[j].Tag {
			return infos[i].Tag < infos[j].Tag
		}
		return infos[i].Name < infos[j].Name
	})
	return infos
}
