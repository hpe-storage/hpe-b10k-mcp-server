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

package ransomware

import (
	"fmt"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestRegisterRansomwareTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	RegisterRansomwareTools(srv, mockCollectionRequest)

	expectedTools := []string{"check-ransomware-status", "get-ransomware-confidence"}
	for _, toolName := range expectedTools {
		if _, exists := srv.Tools[toolName]; !exists {
			t.Errorf("Expected tool %s to be registered", toolName)
		}
	}
}

func TestHandleGetRansomwareConfidence_Success(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"members": map[string]interface{}{
				"system1": map[string]interface{}{
					"parameters": map[string]interface{}{
						"rwareConfidence": "high",
					},
				},
			},
		}, nil
	}

	result, err := handleGetRansomwareConfidence(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.10.10.1"}), mockCollectionRequest)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}
}

func TestHandleGetRansomwareConfidence_MissingArray(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	_, err := handleGetRansomwareConfidence(testutils.NewMockCallToolRequest(map[string]interface{}{}), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for missing array parameter")
	}
}

func TestHandleCheckRansomwareStatus_Success(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		// Return application set with members
		return map[string]interface{}{
			"total": 1.0,
			"members": map[string]interface{}{
				"test-appset": map[string]interface{}{
					"name":    "test-appset",
					"members": []interface{}{"vol1", "vol2"},
				},
			},
		}, nil
	}

	result, err := handleCheckRansomwareStatus(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.10.10.1", "appset-name": "test-appset"}), mockCollectionRequest)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}
}

func TestHandleCheckRansomwareStatus_MissingAppSetName(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	_, err := handleCheckRansomwareStatus(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.10.10.1"}), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for missing appset-name parameter")
	}
}

func TestHandleCheckRansomwareStatus_AppSetNotFound(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, fmt.Errorf("not found")
	}

	_, err := handleCheckRansomwareStatus(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.10.10.1", "appset-name": "nonexistent"}), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for nonexistent appset")
	}
}
