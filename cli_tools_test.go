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
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
)

// resetToolConfigFile removes any tools-config.json left over in dir at the
// start and end of the test, so these tests never leak state into each
// other (credDir() resolves to the same directory — the test binary's own
// build directory — for every test in this package).
func resetToolConfigFile(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, toolconfig.ConfigFileName)
	_ = os.Remove(path)
	t.Cleanup(func() { _ = os.Remove(path) })
}

func TestCmdToolsSetEnabled_ByName(t *testing.T) {
	dir := credDir()
	resetToolConfigFile(t, dir)

	cmdToolsSetEnabled([]string{"list-alerts"}, false)

	cfg, err := toolconfig.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if cfg.Tools["list-alerts"].Enabled {
		t.Errorf("expected list-alerts override to be Enabled=false")
	}

	cmdToolsSetEnabled([]string{"list-alerts"}, true)
	cfg, err = toolconfig.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if !cfg.Tools["list-alerts"].Enabled {
		t.Errorf("expected list-alerts override to be Enabled=true after re-enabling")
	}
}

func TestCmdToolsSetEnabled_ByTag(t *testing.T) {
	dir := credDir()
	resetToolConfigFile(t, dir)

	cmdToolsSetEnabled([]string{"--tag", "ransomware"}, false)

	cfg, err := toolconfig.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if cfg.Tags["ransomware"].Enabled {
		t.Errorf("expected ransomware tag override to be Enabled=false")
	}
}

func TestCmdToolsReset_ByNameAndTag(t *testing.T) {
	dir := credDir()
	resetToolConfigFile(t, dir)

	cmdToolsSetEnabled([]string{"list-alerts"}, false)
	cmdToolsSetEnabled([]string{"--tag", "ransomware"}, false)

	cmdToolsReset([]string{"list-alerts"})
	cfg, err := toolconfig.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if _, ok := cfg.Tools["list-alerts"]; ok {
		t.Errorf("expected list-alerts override to be removed after reset")
	}
	if _, ok := cfg.Tags["ransomware"]; !ok {
		t.Errorf("expected ransomware tag override to remain until explicitly reset")
	}

	cmdToolsReset([]string{"--tag", "ransomware"})
	cfg, err = toolconfig.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if _, ok := cfg.Tags["ransomware"]; ok {
		t.Errorf("expected ransomware tag override to be removed after reset")
	}
}

func TestCatalogNamesAndTags(t *testing.T) {
	catalog := buildCatalog()
	names := catalogNames(catalog)
	if !names["list-alerts"] {
		t.Errorf("expected list-alerts to be present in catalog names")
	}
	tags := catalogTags(catalog)
	if !tags["ransomware"] {
		t.Errorf("expected ransomware tag to be present in catalog tags")
	}
}

func TestReorderFlagsFirst_PreservesHyphenPrefixedPositional(t *testing.T) {
	flagArgs, positional := reorderFlagsFirst([]string{"lab", "lab-array.example.com", "-alice", "--stdin"}, map[string]bool{
		"stdin":       true,
		"verify-cert": true,
	}, nil)
	if got, want := strings.Join(flagArgs, " "), "--stdin"; got != want {
		t.Fatalf("flagArgs = %q, want %q", got, want)
	}
	if got, want := strings.Join(positional, "|"), "lab|lab-array.example.com|-alice"; got != want {
		t.Fatalf("positional = %q, want %q", got, want)
	}
}

func TestPromptPassword_NonInteractiveEmptyInputDoesNotConfirmAccepted(t *testing.T) {
	oldStdin, oldStderr := os.Stdin, os.Stderr
	in, err := os.CreateTemp(t.TempDir(), "stdin")
	if err != nil {
		t.Fatalf("CreateTemp stdin: %v", err)
	}
	if _, err := in.WriteString("\n"); err != nil {
		t.Fatalf("WriteString stdin: %v", err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatalf("Seek stdin: %v", err)
	}
	errOut, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("CreateTemp stderr: %v", err)
	}
	t.Cleanup(func() {
		os.Stdin = oldStdin
		os.Stderr = oldStderr
		_ = in.Close()
		_ = errOut.Close()
	})
	os.Stdin = in
	os.Stderr = errOut

	pw, err := promptPassword("Password: ", true)
	if err != nil {
		t.Fatalf("promptPassword: %v", err)
	}
	if pw != "" {
		t.Fatalf("promptPassword returned %q, want empty string", pw)
	}

	if _, err := errOut.Seek(0, 0); err != nil {
		t.Fatalf("Seek stderr: %v", err)
	}
	stderrBytes, err := io.ReadAll(errOut)
	if err != nil {
		t.Fatalf("ReadAll stderr: %v", err)
	}
	stderr := string(stderrBytes)
	if !strings.Contains(stderr, "Password: ") {
		t.Fatalf("stderr = %q, want prompt", stderr)
	}
	if strings.Contains(stderr, "Password accepted via non-interactive stdin") {
		t.Fatalf("stderr = %q, did not expect acceptance message", stderr)
	}
}

func TestPromptPassword_NonInteractiveInputConfirmsAccepted(t *testing.T) {
	oldStdin, oldStderr := os.Stdin, os.Stderr
	in, err := os.CreateTemp(t.TempDir(), "stdin")
	if err != nil {
		t.Fatalf("CreateTemp stdin: %v", err)
	}
	if _, err := in.WriteString("secret\n"); err != nil {
		t.Fatalf("WriteString stdin: %v", err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatalf("Seek stdin: %v", err)
	}
	errOut, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("CreateTemp stderr: %v", err)
	}
	t.Cleanup(func() {
		os.Stdin = oldStdin
		os.Stderr = oldStderr
		_ = in.Close()
		_ = errOut.Close()
	})
	os.Stdin = in
	os.Stderr = errOut

	pw, err := promptPassword("Password: ", true)
	if err != nil {
		t.Fatalf("promptPassword: %v", err)
	}
	if pw != "secret" {
		t.Fatalf("promptPassword returned %q, want %q", pw, "secret")
	}

	if _, err := errOut.Seek(0, 0); err != nil {
		t.Fatalf("Seek stderr: %v", err)
	}
	stderrBytes, err := io.ReadAll(errOut)
	if err != nil {
		t.Fatalf("ReadAll stderr: %v", err)
	}
	stderr := string(stderrBytes)
	if !strings.Contains(stderr, "Password accepted via non-interactive stdin, length 6") {
		t.Fatalf("stderr = %q, want acceptance message", stderr)
	}
}
