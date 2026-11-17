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

package storage

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

// stubReq returns a CollectionRequestFunc that dispatches responses by path.
func stubReq(responses map[string]map[string]interface{}, errors map[string]error) CollectionRequestFunc {
	return func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		if errors != nil {
			if err, ok := errors[path]; ok {
				return nil, err
			}
		}
		if resp, ok := responses[path]; ok {
			// Return a shallow copy to prevent cross-test mutation.
			out := make(map[string]interface{}, len(resp))
			for k, v := range resp {
				out[k] = v
			}
			return out, nil
		}
		return nil, fmt.Errorf("unexpected path: %s", path)
	}
}

func textContent(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected content in result")
	}
	tc, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", result.Content[0])
	}
	return tc.Text
}

func TestHandleListVolumes_Basic(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{"name": "vol1", "sizeMiB": 1024.0},
			},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, mock.MakeCollectionRequest)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result but got nil")
	}
}

func TestHandleListVolumes_CapacityFieldsMerged(t *testing.T) {
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{
					"name":    "vol1",
					"sizeMiB": 1024.0,
					"uid":     "uid-1",
				},
			},
		},
		"/api/v3/volumecapacity": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{
					"name":          "vol1", // shared — should not overwrite volumes value
					"usedSizeMiB":   512.0,
					"compressRatio": 2.0,
					"uid":           "uid-1", // shared — should not overwrite
				},
			},
		},
	}, nil)

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := textContent(t, result)
	if !strings.Contains(text, "usedSizeMiB") {
		t.Error("expected capacity field usedSizeMiB in merged response")
	}
	if !strings.Contains(text, "compressRatio") {
		t.Error("expected capacity field compressRatio in merged response")
	}
	// sizeMiB from volumes (1024) must not be overwritten by capacity value
	if !strings.Contains(text, "1024") {
		t.Error("expected sizeMiB=1024 from volumes to be preserved")
	}
	// no warning note when capacity succeeds
	if strings.Contains(text, "capacity data unavailable") {
		t.Error("unexpected capacity unavailable note when capacity fetch succeeded")
	}
}

func TestHandleListVolumes_VolumeFieldsTakePrecedence(t *testing.T) {
	// sizeMiB appears in both schemas; the volumes value must win.
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{
					"name":    "vol1",
					"sizeMiB": 1024.0,
					"uid":     "uid-1",
				},
			},
		},
		"/api/v3/volumecapacity": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{
					"sizeMiB":     9999.0, // must be ignored — already in volumes
					"usedSizeMiB": 512.0,
					"uid":         "uid-1",
				},
			},
		},
	}, nil)

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := textContent(t, result)
	if strings.Contains(text, "9999") {
		t.Error("capacity sizeMiB=9999 should not overwrite volumes sizeMiB=1024")
	}
}

func TestHandleListVolumes_CapacityFetchFails_Degrades(t *testing.T) {
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{"name": "vol1", "sizeMiB": 1024.0},
			},
		},
	}, map[string]error{
		"/api/v3/volumecapacity": fmt.Errorf("connection refused"),
	})

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("volumes-only result should not return an error, got: %v", err)
	}

	text := textContent(t, result)
	if !strings.Contains(text, "vol1") {
		t.Error("expected volume data in degraded response")
	}
	if !strings.Contains(text, "capacity data unavailable") {
		t.Error("expected capacity unavailable note in degraded response")
	}
}

func TestHandleListVolumes_UnmatchedCapacityUID_Ignored(t *testing.T) {
	// Capacity entry for uid-99 has no matching volume; should be silently ignored.
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{"name": "vol1", "uid": "uid-1"},
			},
		},
		"/api/v3/volumecapacity": {
			"members": map[string]interface{}{
				"uid-99": map[string]interface{}{"usedSizeMiB": 100.0},
			},
		},
	}, nil)

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
}

func TestHandleListVolumes_MissingArray(t *testing.T) {
	mock := &testutils.MockMCPServer{}
	request := testutils.NewMockCallToolRequest(map[string]interface{}{})
	_, err := handleListVolumes(request, mock.MakeCollectionRequest)
	if err == nil {
		t.Error("expected error for missing array parameter")
	}
}

func TestHandleListVolumes_ExcludesSystemVolumesByDefault(t *testing.T) {
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{"name": "vol1", "sizeMiB": 1024.0},
				"uid-2": map[string]interface{}{"name": ".shared.SSD_r6_1", "sizeMiB": 2048.0},
				"uid-3": map[string]interface{}{"name": ".mgmtdata", "sizeMiB": 4096.0},
			},
		},
	}, map[string]error{
		"/api/v3/volumecapacity": fmt.Errorf("connection refused"),
	})

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := textContent(t, result)
	if !strings.Contains(text, "vol1") {
		t.Error("expected user volume vol1 to remain in response")
	}
	if strings.Contains(text, ".shared.SSD_r6_1") || strings.Contains(text, ".mgmtdata") {
		t.Error("expected internal/system-reserved volumes to be excluded by default")
	}
	if !strings.Contains(text, "Found 1 volumes") {
		t.Errorf("expected count to reflect only the non-system volume, got: %s", text)
	}
	if !strings.Contains(text, "excluded by default") {
		t.Error("expected a note explaining the excluded system volumes")
	}
}

func TestHandleListVolumes_IncludeSystemTrue_ReturnsAll(t *testing.T) {
	req := stubReq(map[string]map[string]interface{}{
		"/api/v3/volumes": {
			"members": map[string]interface{}{
				"uid-1": map[string]interface{}{"name": "vol1", "sizeMiB": 1024.0},
				"uid-2": map[string]interface{}{"name": ".srdata", "sizeMiB": 2048.0},
			},
		},
	}, map[string]error{
		"/api/v3/volumecapacity": fmt.Errorf("connection refused"),
	})

	request := testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array", "includeSystem": true})
	result, err := handleListVolumes(request, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := textContent(t, result)
	if !strings.Contains(text, "vol1") || !strings.Contains(text, ".srdata") {
		t.Error("expected both user and system volumes when includeSystem=true")
	}
	if strings.Contains(text, "excluded by default") {
		t.Error("did not expect an exclusion note when includeSystem=true")
	}
}

func TestHandleListHosts(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})

	result, err := handleListHosts(request, mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListCPGs(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})

	result, err := handleListCPGs(request, mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}
