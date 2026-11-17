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

// Package toolconfig loads and persists per-tool and per-tag enable/disable
// overrides from a JSON file stored next to the server binary, mirroring the
// conventions used by the credentials package (same directory, atomic writes,
// tolerant of a missing file).
package toolconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ConfigFileName is the name of the tool-enablement configuration file that
// resides in the same directory as the server binary.
const ConfigFileName = "tools-config.json"

// ToolOverride records an explicit enabled/disabled override for a tool or a
// tag.
type ToolOverride struct {
	Enabled bool `json:"enabled"`
}

// Config is the top-level structure of tools-config.json.
//
// Precedence when determining whether a tool is enabled:
//  1. An explicit per-tool override in Tools, if present.
//  2. An explicit per-tag override in Tags, if present.
//  3. Otherwise the tool is enabled by default.
type Config struct {
	Tools map[string]ToolOverride `json:"tools,omitempty"`
	Tags  map[string]ToolOverride `json:"tags,omitempty"`
}

// Clone returns a deep copy of c. Callers that need to retain or mutate a
// Config obtained from a shared source (e.g. WatchedConfig.Current) should
// use Clone to avoid aliasing the original's map fields.
func (c Config) Clone() Config {
	clone := Config{}
	if c.Tools != nil {
		clone.Tools = make(map[string]ToolOverride, len(c.Tools))
		for k, v := range c.Tools {
			clone.Tools[k] = v
		}
	}
	if c.Tags != nil {
		clone.Tags = make(map[string]ToolOverride, len(c.Tags))
		for k, v := range c.Tags {
			clone.Tags[k] = v
		}
	}
	return clone
}

// IsEnabled reports whether the tool named name (belonging to tag) should be
// registered, applying the precedence rules documented on Config.
func (c Config) IsEnabled(name, tag string) bool {
	if o, ok := c.Tools[name]; ok {
		return o.Enabled
	}
	if tag != "" {
		if o, ok := c.Tags[tag]; ok {
			return o.Enabled
		}
	}
	return true
}

// LoadFromDir reads and parses the tool configuration file from dir.  A
// missing file is not an error — it is treated as an empty Config (every
// tool enabled by default), matching the tolerant startup behaviour used
// elsewhere in this server.
func LoadFromDir(dir string) (Config, error) {
	path := filepath.Join(dir, ConfigFileName)

	linfo, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("failed to stat tool configuration file %s: %w", path, err)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return Config{}, fmt.Errorf("tool configuration file %s must not be a symlink", path)
	}
	if !linfo.Mode().IsRegular() {
		return Config{}, fmt.Errorf("tool configuration file %s must be a regular file", path)
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("failed to open tool configuration file %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	// Stat via the open file descriptor (rather than the path used above) to
	// avoid a TOCTOU window between the Lstat check and this permission
	// check, and to reject group/other-writable/readable permissions: this
	// file controls which tools are exposed, so it must not be tamperable
	// or readable by other local users, matching credentials.go's policy.
	finfo, err := f.Stat()
	if err != nil {
		return Config{}, fmt.Errorf("failed to stat tool configuration file %s: %w", path, err)
	}
	if finfo.Mode().Perm()&0077 != 0 {
		return Config{}, fmt.Errorf(
			"tool configuration file %s has insecure permissions %04o (must have no group or other access, e.g. 0600)",
			path, finfo.Mode().Perm(),
		)
	}

	var cfg Config
	if err := json.NewDecoder(f).Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("failed to parse tool configuration file %s: %w", path, err)
	}
	return cfg, nil
}

// SaveToDir writes cfg to the tool configuration file in dir atomically (via
// a temp file + rename) with restrictive 0600 permissions, since this file
// controls which tools are exposed and must not be group/other-writable or
// -readable.
func SaveToDir(dir string, cfg Config) error {
	path := filepath.Join(dir, ConfigFileName)

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal tool configuration: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tools-config-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to set permissions on temp file: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write tool configuration: %w", err)
	}

	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to replace tool configuration file: %w", err)
	}
	return nil
}
