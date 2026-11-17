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
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolregistry"
)

func loadedConfigFixture() toolconfig.Config {
	return toolconfig.Config{
		Tools: map[string]toolconfig.ToolOverride{
			"get-alert": {Enabled: false},
		},
	}
}

func sampleCatalog() []toolregistry.Info {
	return []toolregistry.Info{
		{Name: "get-alert", Tag: "alerts", Description: "get an alert", Enabled: true},
		{Name: "list-alerts", Tag: "alerts", Description: "list alerts", Enabled: true},
		{Name: "check-ransomware-status", Tag: "ransomware", Description: "check status", Enabled: true},
		{Name: "list-volumes", Tag: "storage", Description: "list volumes", Enabled: true},
	}
}

func TestToolsModel_MoveUpDown(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	if m.Cursor != 0 {
		t.Fatalf("expected initial cursor at 0, got %d", m.Cursor)
	}

	m.MoveUp() // already at top, should stay
	if m.Cursor != 0 {
		t.Errorf("MoveUp at top: cursor = %d, want 0", m.Cursor)
	}

	m.MoveDown()
	m.MoveDown()
	if m.Cursor != 2 {
		t.Errorf("cursor after two MoveDown = %d, want 2", m.Cursor)
	}

	// Move to the last item and confirm MoveDown stops there.
	for i := 0; i < 10; i++ {
		m.MoveDown()
	}
	if m.Cursor != len(m.Items)-1 {
		t.Errorf("cursor after overshooting MoveDown = %d, want %d", m.Cursor, len(m.Items)-1)
	}
}

func TestToolsModel_ToggleCurrent(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	m.ToggleCurrent()
	if m.Items[0].Enabled {
		t.Errorf("expected item 0 to be disabled after toggle")
	}
	// Other items untouched.
	if !m.Items[1].Enabled {
		t.Errorf("expected item 1 to remain enabled")
	}
	m.ToggleCurrent()
	if !m.Items[0].Enabled {
		t.Errorf("expected item 0 to be re-enabled after second toggle")
	}
}

func TestToolsModel_ToggleTag_DisablesThenEnablesWholeTag(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	// Cursor starts on "get-alert" (tag "alerts"); both alerts tools enabled.
	m.ToggleTag()
	for _, it := range m.Items {
		if it.Tag == "alerts" && it.Enabled {
			t.Errorf("expected all alerts tools to be disabled, %s still enabled", it.Name)
		}
		if it.Tag != "alerts" && !it.Enabled {
			t.Errorf("expected tools outside alerts tag to remain enabled, %s was disabled", it.Name)
		}
	}

	// Toggling again (any tools in the tag disabled) should re-enable all.
	m.ToggleTag()
	for _, it := range m.Items {
		if it.Tag == "alerts" && !it.Enabled {
			t.Errorf("expected all alerts tools to be re-enabled, %s still disabled", it.Name)
		}
	}
}

func TestToolsModel_ToggleTag_MixedStateEnablesAll(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	// Disable just one tool in the "alerts" tag, leaving a mixed state.
	m.Items[0].Enabled = false // get-alert
	// Cursor is on item 0 ("alerts" tag); mixed state -> ToggleTag should enable all.
	m.ToggleTag()
	for _, it := range m.Items {
		if it.Tag == "alerts" && !it.Enabled {
			t.Errorf("expected mixed alerts tag to become fully enabled, %s still disabled", it.Name)
		}
	}
}

func TestToolsModel_ToConfig(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	m.Items[0].Enabled = false // get-alert disabled
	m.Items[2].Enabled = false // check-ransomware-status disabled

	cfg := m.ToConfig()
	if cfg.Tools["get-alert"].Enabled {
		t.Errorf("expected get-alert override to be Enabled=false")
	}
	if cfg.Tools["check-ransomware-status"].Enabled {
		t.Errorf("expected check-ransomware-status override to be Enabled=false")
	}
	if _, ok := cfg.Tools["list-alerts"]; ok {
		t.Errorf("expected no override recorded for still-enabled list-alerts")
	}
	if _, ok := cfg.Tools["list-volumes"]; ok {
		t.Errorf("expected no override recorded for still-enabled list-volumes")
	}
	if len(cfg.Tags) != 0 {
		t.Errorf("expected no tag-level overrides from the TUI, got %v", cfg.Tags)
	}
}

func TestApplySavedOverrides(t *testing.T) {
	catalog := sampleCatalog()
	saved := loadedConfigFixture()
	applySavedOverrides(catalog, saved)

	for _, info := range catalog {
		if info.Name == "get-alert" && info.Enabled {
			t.Errorf("expected get-alert to be disabled per saved overrides")
		}
		if info.Name == "list-alerts" && !info.Enabled {
			t.Errorf("expected list-alerts to remain enabled")
		}
	}
}

// gridCatalog returns a larger fixture with one tag ("hardware") holding 5
// tools, so a multi-column grid actually wraps within that tag, and a
// second tag ("alerts") with 2 tools to verify tag boundaries reset the
// column back to 0 rather than continuing a partial row.
func gridCatalog() []toolregistry.Info {
	return []toolregistry.Info{
		{Name: "get-alert", Tag: "alerts", Enabled: true},
		{Name: "list-alerts", Tag: "alerts", Enabled: true},
		{Name: "hw-a", Tag: "hardware", Enabled: true},
		{Name: "hw-b", Tag: "hardware", Enabled: true},
		{Name: "hw-c", Tag: "hardware", Enabled: true},
		{Name: "hw-d", Tag: "hardware", Enabled: true},
		{Name: "hw-e", Tag: "hardware", Enabled: true},
	}
}

func TestToolsModel_LayoutForWidth(t *testing.T) {
	m := newToolsModel(gridCatalog())
	if m.Cols != 1 {
		t.Fatalf("expected default Cols=1 before layout, got %d", m.Cols)
	}
	m.layoutForWidth(200)
	if m.Cols != 4 {
		t.Errorf("expected Cols clamped to 4 for a wide terminal, got %d", m.Cols)
	}
	m.layoutForWidth(1)
	if m.Cols != 1 {
		t.Errorf("expected Cols clamped to 1 for a narrow terminal, got %d", m.Cols)
	}
	m.layoutForWidth(0) // treated as unknown -> falls back to 80
	if m.Cols < 1 {
		t.Errorf("expected Cols >= 1 fallback for width=0, got %d", m.Cols)
	}
}

func TestToolsModel_GridMoveDownUpWrapsPerTag(t *testing.T) {
	m := newToolsModel(gridCatalog())
	m.Cols = 3 // alerts row: [get-alert, list-alerts]; hardware rows: [hw-a,hw-b,hw-c],[hw-d,hw-e]

	// Cursor starts at index 0 (get-alert, column 0).
	m.MoveDown() // should land on hw-a (index 2), the next item in column 0
	if got := m.Items[m.Cursor].Name; got != "hw-a" {
		t.Errorf("MoveDown from get-alert: got %s, want hw-a", got)
	}
	m.MoveDown() // next in column 0 is hw-d (index 5)
	if got := m.Items[m.Cursor].Name; got != "hw-d" {
		t.Errorf("MoveDown from hw-a: got %s, want hw-d", got)
	}
	m.MoveDown() // no further item in column 0 -> stays put
	if got := m.Items[m.Cursor].Name; got != "hw-d" {
		t.Errorf("MoveDown past last row in column: got %s, want hw-d (unchanged)", got)
	}
	m.MoveUp() // back to hw-a
	if got := m.Items[m.Cursor].Name; got != "hw-a" {
		t.Errorf("MoveUp from hw-d: got %s, want hw-a", got)
	}
}

func TestToolsModel_GridMoveLeftRightStaysWithinTag(t *testing.T) {
	m := newToolsModel(gridCatalog())
	m.Cols = 3
	m.Cursor = 2 // hw-a, first column of the hardware tag's grid

	m.MoveLeft() // already first column of its tag -> no-op (get-alert is a different tag)
	if got := m.Items[m.Cursor].Name; got != "hw-a" {
		t.Errorf("MoveLeft at tag boundary: got %s, want hw-a (unchanged)", got)
	}

	m.MoveRight()
	if got := m.Items[m.Cursor].Name; got != "hw-b" {
		t.Errorf("MoveRight from hw-a: got %s, want hw-b", got)
	}
	m.MoveRight()
	if got := m.Items[m.Cursor].Name; got != "hw-c" {
		t.Errorf("MoveRight from hw-b: got %s, want hw-c", got)
	}
	m.MoveLeft()
	m.MoveLeft()
	if got := m.Items[m.Cursor].Name; got != "hw-a" {
		t.Errorf("MoveLeft back to first column: got %s, want hw-a", got)
	}
}

// TestToolsModel_ToggleTag_PersistsTagLevelOverride verifies that bulk
// toggling a whole tag via ToggleTag is persisted as a single tag-level
// override in ToConfig, rather than one per-tool override per item, so that
// the tag remains toggleable via the scriptable `tools enable/disable/reset
// --tag` commands after being toggled from the TUI.
func TestToolsModel_ToggleTag_PersistsTagLevelOverride(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	// Cursor starts on item 0 ("alerts" tag); all alerts tools start enabled,
	// so ToggleTag should disable the whole tag.
	m.ToggleTag()

	cfg := m.ToConfig()
	if o, ok := cfg.Tags["alerts"]; !ok || o.Enabled {
		t.Fatalf("expected tag-level override alerts=disabled, got %+v (present=%v)", o, ok)
	}
	for _, name := range []string{"get-alert", "list-alerts"} {
		if _, ok := cfg.Tools[name]; ok {
			t.Errorf("expected no per-tool override for %s once tag override recorded", name)
		}
	}
}

// TestToolsModel_ToggleCurrent_ClearsTagOverride verifies that toggling a
// single tool within a tag that was previously bulk-toggled clears the
// tag-level override, since the tag no longer has one uniform state to
// persist as a single override.
func TestToolsModel_ToggleCurrent_ClearsTagOverride(t *testing.T) {
	m := newToolsModel(sampleCatalog())
	m.ToggleTag() // disables the whole "alerts" tag, records tagOverrides["alerts"]
	if _, ok := m.tagOverrides["alerts"]; !ok {
		t.Fatalf("expected ToggleTag to record a tag override")
	}

	// Now flip a single tool back on within that tag.
	m.Cursor = 0 // get-alert
	m.ToggleCurrent()

	if _, ok := m.tagOverrides["alerts"]; ok {
		t.Errorf("expected tag override to be cleared after toggling an individual tool")
	}
	cfg := m.ToConfig()
	if _, ok := cfg.Tags["alerts"]; ok {
		t.Errorf("expected no tag-level override once tag state became mixed, got %+v", cfg.Tags["alerts"])
	}
	if o, ok := cfg.Tools["list-alerts"]; !ok || o.Enabled {
		t.Errorf("expected list-alerts to be persisted as a disabled per-tool override, got %+v (present=%v)", o, ok)
	}
	if _, ok := cfg.Tools["get-alert"]; ok {
		t.Errorf("expected no override for get-alert (re-enabled, matches default)")
	}
}
