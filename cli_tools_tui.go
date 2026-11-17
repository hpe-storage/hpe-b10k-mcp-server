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

package main

import (
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolregistry"
)

// toolItem is one selectable cell in the tools TUI: a single tool, its tag,
// and whether it is currently enabled. Descriptions are intentionally not
// carried here — the grid layout only ever shows the tool name, so a long
// description would either overflow the screen or force very narrow
// columns; full descriptions remain available via `tools list`.
type toolItem struct {
	Name    string
	Tag     string
	Enabled bool
}

// toolsModel is the pure, terminal-independent state of the interactive
// tools UI. Keeping movement/toggle logic here (separate from raw terminal
// I/O) makes it directly unit-testable.
//
// Items are laid out as a multi-column grid, grouped by tag: each tag starts
// a fresh row (so a tag's tools never share a row with a different tag),
// wrapping to Cols columns per row within the tag. Cols is recomputed
// whenever the terminal size is known (see layoutForWidth) so the grid
// fits the available width instead of spilling into one long single-column
// list that can scroll off screen.
type toolsModel struct {
	Items  []toolItem
	Cursor int
	Cols   int

	// tagOverrides records tags that were bulk-toggled as a whole via
	// ToggleTag, mapped to the enabled value that was applied. When set,
	// ToConfig persists a tag-level override (rather than one per-tool
	// override per item) so that the scriptable `tools enable/disable/reset
	// --tag` commands remain effective on tags toggled from the TUI.
	// Toggling an individual tool within the tag (ToggleCurrent) clears the
	// tag's entry here, since the tag no longer has a single uniform state.
	tagOverrides map[string]bool
}

// newToolsModel builds a toolsModel from a tool catalog snapshot, preserving
// the catalog's tag-then-name ordering. Cols defaults to 1 (single column)
// until layoutForWidth is called with a known terminal width.
func newToolsModel(catalog []toolregistry.Info) *toolsModel {
	items := make([]toolItem, len(catalog))
	for i, info := range catalog {
		items[i] = toolItem{
			Name:    info.Name,
			Tag:     info.Tag,
			Enabled: info.Enabled,
		}
	}
	return &toolsModel{Items: items, Cols: 1, tagOverrides: map[string]bool{}}
}

// layoutForWidth picks how many columns to use per row based on the widest
// tool name and the available terminal width, clamped to a sane range
// (1-4 columns as requested) so the grid stays readable.
func (m *toolsModel) layoutForWidth(width int) {
	if width <= 0 {
		width = 80
	}
	maxNameLen := 0
	for _, it := range m.Items {
		if len(it.Name) > maxNameLen {
			maxNameLen = len(it.Name)
		}
	}
	cellWidth := maxNameLen + len("[x] ") + 2 // checkbox+name plus spacing
	if cellWidth <= 0 {
		cellWidth = 1
	}
	cols := width / cellWidth
	switch {
	case cols < 1:
		cols = 1
	case cols > 4:
		cols = 4
	}
	m.Cols = cols
}

// rowTagStarts returns, for each item index, the index of the first item in
// that item's tag group — used so each tag always starts a new row instead
// of a tag's tools continuing mid-row from the previous tag.
func (m *toolsModel) tagGroupStart(idx int) int {
	tag := m.Items[idx].Tag
	start := idx
	for start > 0 && m.Items[start-1].Tag == tag {
		start--
	}
	return start
}

// columnOf returns the column (0-based, within its tag's own grid) that
// item idx occupies.
func (m *toolsModel) columnOf(idx int) int {
	return (idx - m.tagGroupStart(idx)) % m.Cols
}

func (m *toolsModel) MoveDown() {
	if len(m.Items) == 0 {
		return
	}
	col := m.columnOf(m.Cursor)
	// Search forward for the next item in the same column, staying within
	// (or crossing into the next) tag group's grid.
	for i := m.Cursor + 1; i < len(m.Items); i++ {
		if m.columnOf(i) == col {
			m.Cursor = i
			return
		}
	}
}

func (m *toolsModel) MoveUp() {
	if len(m.Items) == 0 {
		return
	}
	col := m.columnOf(m.Cursor)
	for i := m.Cursor - 1; i >= 0; i-- {
		if m.columnOf(i) == col {
			m.Cursor = i
			return
		}
	}
}

// MoveRight moves the cursor one cell to the right within its tag's grid,
// stopping at the last column/item rather than wrapping.
func (m *toolsModel) MoveRight() {
	if len(m.Items) == 0 {
		return
	}
	if m.Cursor+1 < len(m.Items) && m.Items[m.Cursor+1].Tag == m.Items[m.Cursor].Tag {
		m.Cursor++
	}
}

// MoveLeft moves the cursor one cell to the left within its tag's grid,
// stopping at the first column rather than wrapping.
func (m *toolsModel) MoveLeft() {
	if m.Cursor > 0 && m.Items[m.Cursor-1].Tag == m.Items[m.Cursor].Tag {
		m.Cursor--
	}
}

// ToggleCurrent flips the enabled state of the tool under the cursor. This
// gives the tag a mixed state, so any previously recorded whole-tag override
// for its tag (from ToggleTag) is cleared — the tag no longer has one
// uniform enabled value to persist as a single tag-level override.
func (m *toolsModel) ToggleCurrent() {
	if len(m.Items) == 0 {
		return
	}
	m.Items[m.Cursor].Enabled = !m.Items[m.Cursor].Enabled
	delete(m.tagOverrides, m.Items[m.Cursor].Tag)
}

// ToggleTag flips every tool sharing the cursor's tag: if any tool in the
// tag is currently disabled, all become enabled; otherwise all become
// disabled. This gives a "select all / none" feel for bulk toggling by tag.
// The resulting uniform state is recorded in tagOverrides so ToConfig
// persists it as a tag-level override, keeping the TUI interoperable with
// the scriptable `tools enable/disable/reset --tag` commands.
func (m *toolsModel) ToggleTag() {
	if len(m.Items) == 0 {
		return
	}
	tag := m.Items[m.Cursor].Tag

	allEnabled := true
	for _, it := range m.Items {
		if it.Tag == tag && !it.Enabled {
			allEnabled = false
			break
		}
	}
	target := !allEnabled // if all were enabled, disable; otherwise enable all
	for i := range m.Items {
		if m.Items[i].Tag == tag {
			m.Items[i].Enabled = target
		}
	}
	m.tagOverrides[tag] = target
}

// ToConfig serializes the model's current enabled state into a
// toolconfig.Config. Tags that were most recently bulk-toggled as a whole
// (via ToggleTag, and not since touched per-tool) are persisted as a single
// tag-level override; every other tool gets an explicit per-tool override.
// This keeps the TUI's view (what you see checked/unchecked) consistent
// with what gets saved, while remaining interoperable with the scriptable
// `tools enable/disable/reset --tag` commands.
func (m *toolsModel) ToConfig() toolconfig.Config {
	cfg := toolconfig.Config{
		Tools: map[string]toolconfig.ToolOverride{},
		Tags:  map[string]toolconfig.ToolOverride{},
	}
	for tag, enabled := range m.tagOverrides {
		cfg.Tags[tag] = toolconfig.ToolOverride{Enabled: enabled}
	}
	for _, it := range m.Items {
		if _, tagOverridden := m.tagOverrides[it.Tag]; tagOverridden {
			continue
		}
		if !it.Enabled {
			cfg.Tools[it.Name] = toolconfig.ToolOverride{Enabled: false}
		}
	}
	return cfg
}

// runToolsTUI launches the interactive terminal UI for enabling/disabling
// tools. It requires stdin/stdout to be a terminal.
func runToolsTUI() {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		_, _ = fmt.Fprintln(os.Stderr, "error: 'tools' requires an interactive terminal; use 'tools list', 'tools enable', or 'tools disable' for scripting")
		os.Exit(1)
	}

	catalog := buildCatalog()
	if len(catalog) == 0 {
		fmt.Println("No tools registered.")
		return
	}
	dir := credDir()
	saved := loadToolConfigOrEmpty(dir)
	applySavedOverrides(catalog, saved)
	model := newToolsModel(catalog)
	// Seed tagOverrides from any pre-existing tag-level overrides so that
	// re-saving without touching a given tag preserves it as a tag override
	// rather than flattening it into per-tool overrides.
	for tag, o := range saved.Tags {
		model.tagOverrides[tag] = o.Enabled
	}

	fd := int(os.Stdin.Fd())
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		model.layoutForWidth(w)
	}
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: failed to enter raw terminal mode: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = term.Restore(fd, oldState) }()

	renderToolsModel(model)

	// readByte reads exactly one byte from stdin, blocking until it is
	// available. In raw mode, terminal input can be delivered to us split
	// across multiple Read() calls — this is especially true for
	// multi-byte arrow-key escape sequences (ESC, '[', 'A'/'B'), which may
	// NOT all arrive in a single Read(). Reading one byte at a time and
	// explicitly pulling the follow-on bytes of an escape sequence (below)
	// avoids silently dropping arrow keys when the OS/terminal happens to
	// deliver them in separate chunks.
	one := make([]byte, 1)
	readByte := func() (byte, bool) {
		n, err := os.Stdin.Read(one)
		if err != nil || n == 0 {
			return 0, false
		}
		return one[0], true
	}

	for {
		b, ok := readByte()
		if !ok {
			return
		}
		switch b {
		case 'q', 'Q', 0x03: // q, Q, or Ctrl+C
			return
		case 'j':
			model.MoveDown()
		case 'k':
			model.MoveUp()
		case 'h':
			model.MoveLeft()
		case 'l':
			model.MoveRight()
		case ' ', '\r', '\n':
			model.ToggleCurrent()
			saveToolConfigQuiet(dir, model.ToConfig())
		case 'a', 'A':
			model.ToggleTag()
			saveToolConfigQuiet(dir, model.ToConfig())
		case 0x1b:
			// Possible arrow-key escape sequence. Most terminals send the
			// CSI form (ESC '[' 'A'/'B'), but some terminals/multiplexers
			// in "application cursor key" mode send the SS3 form
			// (ESC 'O' 'A'/'B') instead — recognize both.
			b2, ok := readByte()
			if !ok || (b2 != '[' && b2 != 'O') {
				break // lone Esc or an unrecognized sequence — ignore
			}
			b3, ok := readByte()
			if !ok {
				break
			}
			switch b3 {
			case 'A': // up
				model.MoveUp()
			case 'B': // down
				model.MoveDown()
			case 'C': // right
				model.MoveRight()
			case 'D': // left
				model.MoveLeft()
			}
		}
		renderToolsModel(model)
	}
}

// applySavedOverrides applies previously persisted per-tool/per-tag overrides
// on top of a freshly built catalog (which already reflects the *running*
// registry's initial state — this is only meaningful when invoked from a
// standalone `tools` process, where the throwaway catalog server loaded the
// same tools-config.json already, so this is normally a no-op; it exists as
// a defensive belt-and-braces re-application in case of any timing skew).
func applySavedOverrides(catalog []toolregistry.Info, cfg toolconfig.Config) {
	for i := range catalog {
		catalog[i].Enabled = cfg.IsEnabled(catalog[i].Name, catalog[i].Tag)
	}
}

// saveToolConfigQuiet persists cfg, printing (rather than exiting on) any
// error so the TUI can stay open and keep working.
func saveToolConfigQuiet(dir string, cfg toolconfig.Config) {
	if err := toolconfig.SaveToDir(dir, cfg); err != nil {
		// Surface the error above the redrawn screen on the next render by
		// writing directly — best effort, the TUI remains usable either way.
		_, _ = fmt.Fprintf(os.Stderr, "\r\nerror saving tools-config.json: %v\r\n", err)
	}
}

// renderToolsModel redraws the whole screen. Raw terminal mode does not
// translate "\n" to "\r\n", so every line ends with "\r\n".
func renderToolsModel(m *toolsModel) {
	fmt.Print("\x1b[2J\x1b[H") // clear screen, cursor to top-left
	fmt.Print("HPE Alletra Storage MCP server — enable/disable tools\r\n")
	fmt.Print("arrows/hjkl move  space/enter toggle  a toggle whole tag  q quit\r\n\r\n")

	// Column width is based on the longest tool name so the grid lines up
	// regardless of which tag's tools are being printed.
	maxNameLen := 0
	for _, it := range m.Items {
		if len(it.Name) > maxNameLen {
			maxNameLen = len(it.Name)
		}
	}

	lastTag := ""
	col := 0
	for i, it := range m.Items {
		if it.Tag != lastTag {
			if lastTag != "" {
				fmt.Print("\r\n")
			}
			fmt.Printf("-- %s --\r\n", it.Tag)
			lastTag = it.Tag
			col = 0
		}
		box := "[ ]"
		if it.Enabled {
			box = "[x]"
		}
		cell := fmt.Sprintf("%s %-*s", box, maxNameLen, it.Name)
		if i == m.Cursor {
			fmt.Printf("\x1b[7m%s\x1b[0m", cell) // inverse video highlight
		} else {
			fmt.Print(cell)
		}
		col++
		if col >= m.Cols {
			fmt.Print("\r\n")
			col = 0
		} else {
			fmt.Print("  ")
		}
	}
	if col != 0 {
		fmt.Print("\r\n")
	}
}
