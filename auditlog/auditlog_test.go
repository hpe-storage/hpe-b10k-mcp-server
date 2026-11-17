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

package auditlog

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterAuditLogTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}

	RegisterAuditLogTools(srv, mockRequest)

	if _, exists := srv.Tools["list-auditlog"]; !exists {
		t.Error("Expected tool list-auditlog to be registered")
	}
	if _, exists := srv.Handlers["list-auditlog"]; !exists {
		t.Error("Expected handler for list-auditlog to be registered")
	}
}

func TestHandleListAuditLog_MissingArray(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{}), mockRequest)
	if err == nil {
		t.Fatal("Expected error for missing array")
	}
	if !strings.Contains(err.Error(), "missing required parameter: array") {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestHandleListAuditLog_Success_NoFilters(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{
			"members": map[string]interface{}{
				"1": map[string]interface{}{"username": "admin", "opName": "createVolume", "result": "Success"},
			},
			"total": float64(1),
		}, nil
	}

	result, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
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
	if !strings.Contains(textContent.Text, "Found 1 audit log record(s) on 10.0.0.1") {
		t.Errorf("Unexpected result text: %s", textContent.Text)
	}
}

func TestHandleListAuditLog_MinMinutes(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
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

func TestHandleListAuditLog_TimeRange(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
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

func TestHandleListAuditLog_StringFilters(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"username":    "admin",
		"role":        "edit",
		"ip-addr":     "192.168",
		"op-name":     "createVolume",
		"object-name": "vol1",
		"result":      "Success",
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	parsed, _ := url.ParseRequestURI(capturedPath)
	q := parsed.Query()
	checks := map[string]string{
		"username":   "admin",
		"role":       "edit",
		"ipAddr":     "192.168",
		"opName":     "createVolume",
		"objectName": "vol1",
		"result":     "Success",
	}
	for apiKey, want := range checks {
		if got := q.Get(apiKey); got != want {
			t.Errorf("Expected %s=%s in query, got %q; path: %s", apiKey, want, got, capturedPath)
		}
	}
}

func TestHandleListAuditLog_CustomMaxRecords(t *testing.T) {
	var capturedPath string
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		capturedPath = path
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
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

func TestHandleListAuditLog_EmptyMembers(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return map[string]interface{}{"members": []interface{}{}, "total": float64(0)}, nil
	}

	result, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array": "10.0.0.1",
	}), mockRequest)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}
	if !strings.Contains(textContent.Text, "Found 0 audit log record(s)") {
		t.Errorf("Expected 0 records message, got: %s", textContent.Text)
	}
}

func TestHandleListAuditLog_RequestError(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, fmt.Errorf("connection failed")
	}

	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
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

func TestHandleListAuditLog_MinMinutes_Zero(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(0),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListAuditLog_MinMinutes_Negative(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(-5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListAuditLog_MinMinutes_Float(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(1.5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes must be an integer") {
		t.Errorf("Expected integer error, got: %v", err)
	}
}

func TestHandleListAuditLog_OnlyStartTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "10.0.0.1",
		"start-time": float64(1700000000),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "start-time and end-time must be provided together") {
		t.Errorf("Expected together-error, got: %v", err)
	}
}

func TestHandleListAuditLog_OnlyEndTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":    "10.0.0.1",
		"end-time": float64(1700003600),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "start-time and end-time must be provided together") {
		t.Errorf("Expected together-error, got: %v", err)
	}
}

func TestHandleListAuditLog_EndTimeBeforeStartTime(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":      "10.0.0.1",
		"start-time": float64(1700003600),
		"end-time":   float64(1700000000),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "end-time must be >= start-time") {
		t.Errorf("Expected order-error, got: %v", err)
	}
}

func TestHandleListAuditLog_MinMinutesWithTimeRange(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"min-minutes": float64(60),
		"start-time":  float64(1700000000),
		"end-time":    float64(1700003600),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "min-minutes cannot be combined") {
		t.Errorf("Expected conflict-error, got: %v", err)
	}
}

func TestHandleListAuditLog_MaxRecords_Zero(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(0),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records must be a positive integer") {
		t.Errorf("Expected positive-integer error, got: %v", err)
	}
}

func TestHandleListAuditLog_MaxRecords_Exceeded(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(10001),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records exceeds maximum") {
		t.Errorf("Expected exceed-error, got: %v", err)
	}
}

func TestHandleListAuditLog_MaxRecords_Float(t *testing.T) {
	mockRequest := func(array, method, path string, body interface{}) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListAuditLog(testutils.NewMockCallToolRequest(map[string]interface{}{
		"array":       "10.0.0.1",
		"max-records": float64(100.5),
	}), mockRequest)
	if err == nil || !strings.Contains(err.Error(), "max-records must be an integer") {
		t.Errorf("Expected integer error, got: %v", err)
	}
}
