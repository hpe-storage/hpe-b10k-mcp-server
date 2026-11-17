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

package eventlog

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterEventLogTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}

	RegisterEventLogTools(srv, mockRequest)

	if _, exists := srv.Tools["list-eventlog"]; !exists {
		t.Error("Expected tool list-eventlog to be registered")
	}
	if _, exists := srv.Handlers["list-eventlog"]; !exists {
		t.Error("Expected handler for list-eventlog to be registered")
	}
}

func TestHandleListEventLog_MissingArray(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{}), mockRequest)
	if err == nil {
		t.Fatal("Expected error for missing array")
	}
	if !strings.Contains(err.Error(), "missing required parameter: array") {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestHandleListEventLog_Success_NoFilters(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"severity": "Informational", "message": "Node 0 started", "class": "Status change"},
			},
			"total": float64(1),
		}, nil
	}

	result, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "10.0.0.1",
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Should have default maxRecords=1000
	parsed, _ := url.ParseRequestURI(capturedPath)
	if parsed.Query().Get("maxRecords") != "1000" {
		t.Errorf("Expected maxRecords=1000, got path: %s", capturedPath)
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}
	if !strings.Contains(textContent.Text, "Found 1 event log record(s) on 10.0.0.1") {
		t.Errorf("Unexpected result text: %s", textContent.Text)
	}
}

func TestHandleListEventLog_MinMinutes(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(60),
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	parsed, _ := url.ParseRequestURI(capturedPath)
	if parsed.Query().Get("minMinutes") != "60" {
		t.Errorf("Expected minMinutes=60 in query, got path: %s", capturedPath)
	}
}

func TestHandleListEventLog_TimeRange(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "10.0.0.1",
		"start-time": float64(1700000000),
		"end-time":   float64(1700003600),
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	parsed, _ := url.ParseRequestURI(capturedPath)
	if parsed.Query().Get("startTime") != "1700000000" {
		t.Errorf("Expected startTime=1700000000 in query, got path: %s", capturedPath)
	}
	if parsed.Query().Get("endTime") != "1700003600" {
		t.Errorf("Expected endTime=1700003600 in query, got path: %s", capturedPath)
	}
}

func TestHandleListEventLog_StringFilters(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":     "10.0.0.1",
		"severity":  "Major",
		"class":     "Alert",
		"component": "NODE:0",
		"type":      "diskFail",
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	parsed, _ := url.ParseRequestURI(capturedPath)
	q := parsed.Query()
	checks := map[string]string{
		"severity":  "Major",
		"class":     "Alert",
		"component": "NODE:0",
		"type":      "diskFail",
	}
	for apiKey, want := range checks {
		if got := q.Get(apiKey); got != want {
			t.Errorf("Expected %s=%s in query, got %q; path: %s", apiKey, want, got, capturedPath)
		}
	}
}

func TestHandleListEventLog_CustomMaxRecords(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(500),
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	parsed, _ := url.ParseRequestURI(capturedPath)
	if parsed.Query().Get("maxRecords") != "500" {
		t.Errorf("Expected maxRecords=500, got path: %s", capturedPath)
	}
}

func TestHandleListEventLog_EmptyMembers(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	result, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "10.0.0.1",
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}
	if !strings.Contains(textContent.Text, "Found 0 event log record(s)") {
		t.Errorf("Expected 0 records message, got: %s", textContent.Text)
	}
}

func TestHandleListEventLog_RequestError(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, fmt.Errorf("connection failed")
	}

	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "10.0.0.1",
	}), mockRequest)
	if err == nil {
		t.Fatal("Expected error from request")
	}
	if !strings.Contains(err.Error(), "connection failed") {
		t.Errorf("Unexpected error: %v", err)
	}
}

// --- Validation error tests ---

func TestHandleListEventLog_MinMinutes_Zero(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(0),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListEventLog_MinMinutes_Negative(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(-5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListEventLog_MinMinutes_Float(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(1.5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be an integer") {
		t.Errorf("Expected integer error, got: %v", err)
	}
}

func TestHandleListEventLog_OnlyStartTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "10.0.0.1",
		"start-time": float64(1700000000),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "start-time and end-time must be provided together") {
		t.Errorf("Expected together-error, got: %v", err)
	}
}

func TestHandleListEventLog_OnlyEndTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":    "10.0.0.1",
		"end-time": float64(1700003600),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "start-time and end-time must be provided together") {
		t.Errorf("Expected together-error, got: %v", err)
	}
}

func TestHandleListEventLog_EndTimeBeforeStartTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "10.0.0.1",
		"start-time": float64(1700003600),
		"end-time":   float64(1700000000),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "end-time must be >= start-time") {
		t.Errorf("Expected order-error, got: %v", err)
	}
}

func TestHandleListEventLog_MinMinutesWithTimeRange(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(60),
		"start-time":  float64(1700000000),
		"end-time":    float64(1700003600),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes cannot be combined") {
		t.Errorf("Expected conflict-error, got: %v", err)
	}
}

func TestHandleListEventLog_MaxRecords_Zero(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(0),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListEventLog_MaxRecords_Exceeded(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(10001),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records exceeds maximum") {
		t.Errorf("Expected exceed-error, got: %v", err)
	}
}

func TestHandleListEventLog_MaxRecords_Float(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListEventLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(100.5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records must be an integer") {
		t.Errorf("Expected integer error, got: %v", err)
	}
}
