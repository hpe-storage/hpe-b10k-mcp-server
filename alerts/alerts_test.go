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

package alerts

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterAlertTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	RegisterAlertTools(srv, mockCollectionRequest)

	expectedTools := []string{"list-alerts", "get-alert"}
	for _, toolName := range expectedTools {
		if _, exists := srv.Tools[toolName]; !exists {
			t.Errorf("Expected tool %s to be registered", toolName)
		}
		if _, exists := srv.Handlers[toolName]; !exists {
			t.Errorf("Expected handler for %s to be registered", toolName)
		}
	}
}

func TestHandleListAlerts_Success(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		if method != "GET" || path != "/api/v3/alerts" {
			t.Errorf("Expected GET /api/v3/alerts, got %s %s", method, path)
		}
		return map[string]interface{}{
			"total": 2,
			"members": map[string]interface{}{
				"alert1": map[string]interface{}{
					"id":       float64(1),
					"severity": "warning",
					"message":  "Test alert 1",
				},
				"alert2": map[string]interface{}{
					"id":       float64(2),
					"severity": "critical",
					"message":  "Test alert 2",
				},
			},
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
	}

	result, err := handleListAlerts(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}

	if len(result.Content) == 0 {
		t.Fatal("Expected content in result")
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "Found 2 alerts") {
		t.Errorf("Expected result to contain alert count, got: %s", textContent.Text)
	}
}

func TestHandleListAlerts_MissingArray(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{}

	_, err := handleListAlerts(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for missing array parameter")
	}

	if !strings.Contains(err.Error(), "missing required parameter: array") {
		t.Errorf("Expected 'missing required parameter' error, got: %v", err)
	}
}

func TestHandleListAlerts_EmptyArray(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"array": "",
	}

	_, err := handleListAlerts(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for empty array parameter")
	}

	if !strings.Contains(err.Error(), "missing required parameter: array") {
		t.Errorf("Expected 'missing required parameter' error, got: %v", err)
	}
}

func TestHandleListAlerts_RequestError(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, fmt.Errorf("connection failed")
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
	}

	_, err := handleListAlerts(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error from request")
	}

	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("Expected connection error, got: %v", err)
	}
}

func TestHandleListAlerts_NoMembers(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total": 0,
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
	}

	result, err := handleListAlerts(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}
}

func TestHandleGetAlert_Success(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total": 2,
			"members": map[string]interface{}{
				"alert1": map[string]interface{}{
					"id":       float64(1),
					"severity": "warning",
					"message":  "Test alert 1",
				},
				"alert2": map[string]interface{}{
					"id":       float64(2),
					"severity": "critical",
					"message":  "Test alert 2",
				},
			},
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(2),
	}

	result, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}

	if len(result.Content) == 0 {
		t.Fatal("Expected content in result")
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "Alert 2 on 10.0.0.1") {
		t.Errorf("Expected result to contain alert info, got: %s", textContent.Text)
	}

	if !strings.Contains(textContent.Text, "critical") {
		t.Errorf("Expected result to contain severity, got: %s", textContent.Text)
	}
}

func TestHandleGetAlert_MissingArray(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"id": float64(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for missing array parameter")
	}

	if !strings.Contains(err.Error(), "missing required parameters") {
		t.Errorf("Expected 'missing required parameters' error, got: %v", err)
	}
}

func TestHandleGetAlert_MissingID(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for missing id parameter")
	}

	if !strings.Contains(err.Error(), "missing required parameters") {
		t.Errorf("Expected 'missing required parameters' error, got: %v", err)
	}
}

func TestHandleGetAlert_InvalidID_NaN(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    math.NaN(),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for NaN id")
	}

	if !strings.Contains(err.Error(), "invalid parameter: id must be an integer") {
		t.Errorf("Expected 'invalid parameter' error, got: %v", err)
	}
}

func TestHandleGetAlert_InvalidID_Inf(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    math.Inf(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for Inf id")
	}

	if !strings.Contains(err.Error(), "invalid parameter: id must be an integer") {
		t.Errorf("Expected 'invalid parameter' error, got: %v", err)
	}
}

func TestHandleGetAlert_InvalidID_Float(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(1.5),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for non-integer id")
	}

	if !strings.Contains(err.Error(), "invalid parameter: id must be an integer") {
		t.Errorf("Expected 'invalid parameter' error, got: %v", err)
	}
}

func TestHandleGetAlert_AlertNotFound(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total": 2,
			"members": map[string]interface{}{
				"alert1": map[string]interface{}{
					"id":       float64(1),
					"severity": "warning",
					"message":  "Test alert 1",
				},
				"alert2": map[string]interface{}{
					"id":       float64(2),
					"severity": "critical",
					"message":  "Test alert 2",
				},
			},
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(999),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for alert not found")
	}

	if !strings.Contains(err.Error(), "alert with id '999' not found") {
		t.Errorf("Expected 'alert not found' error, got: %v", err)
	}
}

func TestHandleGetAlert_NoAlerts(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total": 0,
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for no alerts")
	}

	if !strings.Contains(err.Error(), "no alerts found") {
		t.Errorf("Expected 'no alerts found' error, got: %v", err)
	}
}

func TestHandleGetAlert_EmptyMembers(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total":   0,
			"members": map[string]interface{}{},
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for empty members")
	}

	if !strings.Contains(err.Error(), "no alerts found") {
		t.Errorf("Expected 'no alerts found' error, got: %v", err)
	}
}

func TestHandleGetAlert_RequestError(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return nil, fmt.Errorf("connection timeout")
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error from request")
	}

	if !strings.Contains(err.Error(), "connection timeout") {
		t.Errorf("Expected timeout error, got: %v", err)
	}
}

func TestHandleGetAlert_MalformedMembers(t *testing.T) {
	mockCollectionRequest := func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error) {
		return map[string]interface{}{
			"total": 1,
			"members": map[string]interface{}{
				"alert1": "not a map",
			},
		}, nil
	}

	arguments := map[string]interface{}{
		"array": "10.0.0.1",
		"id":    float64(1),
	}

	_, err := handleGetAlert(testutils.NewMockCallToolRequest(arguments), mockCollectionRequest)
	if err == nil {
		t.Fatal("Expected error for malformed members")
	}

	if !strings.Contains(err.Error(), "alert with id '1' not found") {
		t.Errorf("Expected 'alert not found' error, got: %v", err)
	}
}
