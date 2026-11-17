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

package toolconfig

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsEnabledPrecedence(t *testing.T) {
	cfg := Config{
		Tools: map[string]ToolOverride{
			"list-alerts": {Enabled: false},
		},
		Tags: map[string]ToolOverride{
			"alerts":     {Enabled: false},
			"ransomware": {Enabled: true},
		},
	}

	cases := []struct {
		name, tag string
		want      bool
	}{
		{"list-alerts", "alerts", false}, // per-tool override wins even though tag says false too
		{"get-alert", "alerts", false},   // falls back to tag override
		{"list-ransomware", "ransomware", true},
		{"connect", "", true}, // no overrides at all -> default enabled
		{"unrelated-tool", "storage", true},
	}
	for _, c := range cases {
		if got := cfg.IsEnabled(c.name, c.tag); got != c.want {
			t.Errorf("IsEnabled(%q, %q) = %v, want %v", c.name, c.tag, got, c.want)
		}
	}
}

func TestLoadFromDirMissingFile(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir on missing file: unexpected error: %v", err)
	}
	if !cfg.IsEnabled("anything", "anytag") {
		t.Errorf("expected default-enabled Config when file is missing")
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := Config{
		Tools: map[string]ToolOverride{"list-alerts": {Enabled: false}},
		Tags:  map[string]ToolOverride{"ransomware": {Enabled: false}},
	}
	if err := SaveToDir(dir, want); err != nil {
		t.Fatalf("SaveToDir: %v", err)
	}

	got, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if got.Tools["list-alerts"].Enabled != false {
		t.Errorf("Tools[list-alerts].Enabled = %v, want false", got.Tools["list-alerts"].Enabled)
	}
	if got.Tags["ransomware"].Enabled != false {
		t.Errorf("Tags[ransomware].Enabled = %v, want false", got.Tags["ransomware"].Enabled)
	}
}

func TestLoadFromDirRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	realPath := filepath.Join(dir, "real.json")
	if err := os.WriteFile(realPath, []byte(`{}`), 0644); err != nil {
		t.Fatalf("failed to write real file: %v", err)
	}
	linkPath := filepath.Join(dir, ConfigFileName)
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}

	if _, err := LoadFromDir(dir); err == nil {
		t.Errorf("expected error loading a symlinked configuration file")
	}
}

func TestLoadFromDirRejectsInsecurePermissions(t *testing.T) {
	for _, perm := range []os.FileMode{0640, 0644, 0604, 0660, 0666} {
		perm := perm
		t.Run(perm.String(), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ConfigFileName)
			if err := os.WriteFile(path, []byte(`{}`), perm); err != nil {
				t.Fatalf("failed to write config file: %v", err)
			}
			if _, err := LoadFromDir(dir); err == nil {
				t.Errorf("expected error loading a config file with insecure permissions %04o", perm)
			}
		})
	}
}

func TestLoadFromDirAcceptsOwnerOnlyPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFileName)
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}
	if _, err := LoadFromDir(dir); err != nil {
		t.Errorf("0600 (owner read/write only) should be accepted, got: %v", err)
	}
}

func TestSaveToDirSetsOwnerOnlyPermissions(t *testing.T) {
	dir := t.TempDir()
	if err := SaveToDir(dir, Config{}); err != nil {
		t.Fatalf("SaveToDir: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, ConfigFileName))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("SaveToDir wrote permissions %04o, want 0600", perm)
	}
}

func TestWatchedConfigInitialLoadAndHotReload(t *testing.T) {
	dir := t.TempDir()

	changes := make(chan Config, 10)
	wc := NewWatchedConfig(dir, func(cfg Config) {
		changes <- cfg
	})

	select {
	case cfg := <-changes:
		if !cfg.IsEnabled("anything", "") {
			t.Errorf("expected default-enabled empty Config on initial load")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial onChange callback")
	}

	// The fsnotify watcher goroutine is started asynchronously right after
	// the initial load, so give it a moment to register before writing —
	// otherwise the write below could race ahead of watcher.Add.
	time.Sleep(200 * time.Millisecond)

	if err := SaveToDir(dir, Config{Tools: map[string]ToolOverride{"list-alerts": {Enabled: false}}}); err != nil {
		t.Fatalf("SaveToDir: %v", err)
	}

	deadline := time.After(5 * time.Second)
	for {
		select {
		case cfg := <-changes:
			if !cfg.IsEnabled("list-alerts", "") {
				// Reload observed the disabled tool - success.
				return
			}
			// Might be a stale/duplicate event before the write settles; keep waiting.
		case <-deadline:
			// Fall back to polling Current() in case fsnotify events were coalesced
			// or missed in this environment.
			if !wc.IsEnabled("list-alerts", "") {
				return
			}
			t.Fatal("timed out waiting for hot reload to observe disabled tool")
		}
	}
}

// TestConfigCloneIsIndependent verifies that Clone returns maps independent
// of the original, so mutating a clone never affects the source Config.
func TestConfigCloneIsIndependent(t *testing.T) {
	orig := Config{
		Tools: map[string]ToolOverride{"tool-a": {Enabled: false}},
		Tags:  map[string]ToolOverride{"tag-a": {Enabled: false}},
	}
	clone := orig.Clone()

	clone.Tools["tool-a"] = ToolOverride{Enabled: true}
	clone.Tools["tool-b"] = ToolOverride{Enabled: true}
	clone.Tags["tag-a"] = ToolOverride{Enabled: true}

	if orig.Tools["tool-a"].Enabled {
		t.Errorf("mutating clone.Tools mutated orig.Tools; want orig unaffected")
	}
	if _, ok := orig.Tools["tool-b"]; ok {
		t.Errorf("adding a key to clone.Tools leaked into orig.Tools")
	}
	if orig.Tags["tag-a"].Enabled {
		t.Errorf("mutating clone.Tags mutated orig.Tags; want orig unaffected")
	}
}

// TestConfigCloneHandlesNilMaps verifies Clone doesn't panic and produces
// nil maps when the source has nil maps (the zero-value / empty Config case).
func TestConfigCloneHandlesNilMaps(t *testing.T) {
	clone := Config{}.Clone()
	if clone.Tools != nil || clone.Tags != nil {
		t.Errorf("expected Clone of zero-value Config to have nil maps, got %+v", clone)
	}
}

// TestWatchedConfigCurrentReturnsIndependentCopy verifies that mutating the
// Config returned by Current() cannot corrupt WatchedConfig's internal
// state or race with the background watcher goroutine, addressing a review
// finding that Current previously returned the internal Config by value
// (which still aliased its map fields).
func TestWatchedConfigCurrentReturnsIndependentCopy(t *testing.T) {
	dir := t.TempDir()
	if err := SaveToDir(dir, Config{Tools: map[string]ToolOverride{"tool-a": {Enabled: false}}}); err != nil {
		t.Fatalf("SaveToDir: %v", err)
	}

	wc := NewWatchedConfig(dir, nil)
	got := wc.Current()
	got.Tools["tool-a"] = ToolOverride{Enabled: true}
	got.Tools["tool-b"] = ToolOverride{Enabled: false}

	if wc.IsEnabled("tool-a", "") {
		t.Errorf("mutating the Config returned by Current() leaked into WatchedConfig's internal state")
	}
	// Re-fetch a fresh copy and confirm the added "tool-b" key never made it
	// into WatchedConfig's internal map (rather than re-checking IsEnabled,
	// which defaults to true for any unknown name regardless of leakage).
	if _, ok := wc.Current().Tools["tool-b"]; ok {
		t.Errorf("Current()'s returned copy leaked an added key back into WatchedConfig")
	}
}

// TestWatchedConfigReloadsOnRemove verifies that deleting the config file
// while a WatchedConfig is running triggers a reload that reverts to the
// default empty Config (every tool enabled), rather than retaining stale
// overrides indefinitely.
func TestWatchedConfigReloadsOnRemove(t *testing.T) {
	dir := t.TempDir()
	if err := SaveToDir(dir, Config{Tools: map[string]ToolOverride{"list-alerts": {Enabled: false}}}); err != nil {
		t.Fatalf("SaveToDir: %v", err)
	}

	changes := make(chan Config, 10)
	wc := NewWatchedConfig(dir, func(cfg Config) { changes <- cfg })

	// Drain the initial load.
	select {
	case cfg := <-changes:
		if cfg.IsEnabled("list-alerts", "") {
			t.Fatal("expected initial load to observe list-alerts disabled")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial onChange callback")
	}

	time.Sleep(200 * time.Millisecond) // let the watcher goroutine register, as above

	if err := os.Remove(filepath.Join(dir, ConfigFileName)); err != nil {
		t.Fatalf("os.Remove: %v", err)
	}

	deadline := time.After(5 * time.Second)
	for {
		select {
		case cfg := <-changes:
			if cfg.IsEnabled("list-alerts", "") {
				// Reload observed the file gone -> reverted to default enabled.
				return
			}
			// Possibly a stale duplicate event; keep waiting.
		case <-deadline:
			if wc.IsEnabled("list-alerts", "") {
				return
			}
			t.Fatal("timed out waiting for hot reload to observe removed config file")
		}
	}
}
