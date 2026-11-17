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

package fileservices

import (
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterFileServiceTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	RegisterFileServiceTools(srv, mock)

	expected := []string{
		"list-fileservice",
		"get-fileservice",
		"list-fileshares",
		"get-fileshare",
		"list-filesharesettings",
		"get-filesharesetting",
		"list-filesystems",
		"get-filesystem",
	}
	for _, name := range expected {
		if _, ok := srv.Tools[name]; !ok {
			t.Errorf("tool %s not registered", name)
		}
		if _, ok := srv.Handlers[name]; !ok {
			t.Errorf("handler for %s not registered", name)
		}
	}
}

func firstText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected at least one content item")
	}
	tc, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected first content item to be mcp.TextContent, got %T", result.Content[0])
	}
	return tc.Text
}

func TestHandleListFileService_Success(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"members": map[string]interface{}{
				"uid1": map[string]interface{}{"isFileServiceEnabled": true},
			},
		}, nil
	}

	result, err := handleListFileService(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(firstText(t, result), "Found 1") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListFileService_MissingArray(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListFileService(testutils.NewMockCallToolRequest(map[string]interface{}{}), mock)
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleGetFileService_Success(t *testing.T) {
	var gotPath string
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		gotPath = path
		return map[string]interface{}{"uid": "abc", "isFileServiceEnabled": true}, nil
	}

	result, err := handleGetFileService(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1", "uid": "abc"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/v3/fileservice/abc" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if !strings.Contains(firstText(t, result), "File Service abc") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleGetFileService_MissingUID(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleGetFileService(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err == nil {
		t.Fatal("expected error for missing uid parameter")
	}
}

func TestHandleListFileShares_Success(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"members": map[string]interface{}{
				"share1": map[string]interface{}{"name": "share1"},
			},
		}, nil
	}

	result, err := handleListFileShares(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(firstText(t, result), "Found 1") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleGetFileShare_Success(t *testing.T) {
	var gotPath string
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		gotPath = path
		return map[string]interface{}{"uid": "abc", "name": "share1"}, nil
	}

	result, err := handleGetFileShare(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1", "uid": "abc"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/v3/fileshares/abc" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if !strings.Contains(firstText(t, result), "File Share abc") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListFileShareSettings_Success(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"members": map[string]interface{}{
				"setting1": map[string]interface{}{"name": "setting1"},
			},
		}, nil
	}

	result, err := handleListFileShareSettings(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(firstText(t, result), "Found 1") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleGetFileShareSetting_Success(t *testing.T) {
	var gotPath string
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		gotPath = path
		return map[string]interface{}{"uid": "abc", "name": "setting1"}, nil
	}

	result, err := handleGetFileShareSetting(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1", "uid": "abc"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/v3/filesharesettings/abc" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if !strings.Contains(firstText(t, result), "File Share Setting abc") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListFileSystems_Success(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"members": map[string]interface{}{
				"fs1": map[string]interface{}{"name": "fs1"},
			},
		}, nil
	}

	result, err := handleListFileSystems(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(firstText(t, result), "Found 1") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleGetFileSystem_Success(t *testing.T) {
	var gotPath string
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		gotPath = path
		return map[string]interface{}{"uid": "abc", "name": "fs1"}, nil
	}

	result, err := handleGetFileSystem(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1", "uid": "abc"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/v3/filesystems/abc" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if !strings.Contains(firstText(t, result), "FileSystem abc") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleGetFileSystem_MissingArray(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleGetFileSystem(testutils.NewMockCallToolRequest(map[string]interface{}{"uid": "abc"}), mock)
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}
