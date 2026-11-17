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

package systemreporter

import (
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestHandleListSRAlertCrit(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "test-array",
	})

	result, err := handleListSRAlertCrit(request, mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleGetPerformanceStatsVluns(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"records": []interface{}{
				map[string]interface{}{
					"iopsTotal":      10.5,
					"ioKBpsTotal":    1024.0,
					"svcTimeMsTotal": 2.5,
					"avgBusyPercent": 15.0,
					"totalQLen":      2,
				},
			},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "test-array",
		"volumes":    []interface{}{"vol1", "vol2"},
		"resolution": "HI",
	})

	result, err := handleGetPerformanceStatsVluns(request, mock.MakeRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleGetPerformanceStatsVluns_MissingArray(t *testing.T) {
	mock := &testutils.MockMCPServer{}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"volumes":    []interface{}{"vol1"},
		"resolution": "HI",
	})

	_, err := handleGetPerformanceStatsVluns(request, mock.MakeRequest)
	if err == nil {
		t.Error("expected error for missing array parameter")
	}
}

func TestHandleGetPerformanceStatsVluns_MissingVolumes(t *testing.T) {
	mock := &testutils.MockMCPServer{}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "test-array",
		"resolution": "HI",
	})

	_, err := handleGetPerformanceStatsVluns(request, mock.MakeRequest)
	if err == nil {
		t.Error("expected error for missing volumes parameter")
	}
}

func TestHandleStatRequest(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
	}{
		{"fsspace", "fsspace"},
		{"cpu", "cpu"},
		{"cache", "cache"},
		{"disks", "disks"},
		{"vv", "vv"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &testutils.MockMCPServer{
				Response: map[string]interface{}{
					"records": []interface{}{
						map[string]interface{}{
							"metric": 123.45,
						},
					},
				},
			}

			request := testutils.NewMockCallToolRequest(map[string]interface{}{
				"array":      "test-array",
				"resolution": "HI",
			})

			// Find the matching statConfig for this endpoint
			var cfg statConfig
			found := false
			for _, c := range statConfigs {
				if c.endpoint == tt.endpoint {
					cfg = c
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("no statConfig found for endpoint %q", tt.endpoint)
			}

			result, err := handleStatRequest(request, mock.MakeRequest, cfg)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if result == nil {
				t.Error("expected result but got nil")
			}
		})
	}
}

func TestHandleStatRequest_MissingArray(t *testing.T) {
	mock := &testutils.MockMCPServer{}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"resolution": "HI",
	})

	cfg := statConfig{name: "cpu", endpoint: "cpu"}
	_, err := handleStatRequest(request, mock.MakeRequest, cfg)
	if err == nil {
		t.Error("expected error for missing array parameter")
	}
}

func TestHandleStatRequest_WithFilters(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"records": []interface{}{},
		},
	}

	request := testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "test-array",
		"resolution": "HI",
		"userCpg":    []interface{}{"SSD_r6"},
		"vvNameSet":  []interface{}{"vol1", "vol2"},
	})

	cfg := statConfig{
		name: "vv", endpoint: "vv",
		description: "test",
		filters: []filterField{
			{jsonKey: "userCpg", paramType: "array", description: "User CPG"},
			{jsonKey: "vvNameSet", paramType: "array", description: "Volume names"},
		},
	}

	result, err := handleStatRequest(request, mock.MakeRequest, cfg)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}

	// Verify the request body contained the filter fields
	body := mock.LastRequestBody.(map[string]interface{})
	if _, ok := body["userCpg"]; !ok {
		t.Error("expected userCpg in request body")
	}
	if _, ok := body["vvNameSet"]; !ok {
		t.Error("expected vvNameSet in request body")
	}
}
