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

package security

import (
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestHandleListUsers(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{
				"user1": map[string]interface{}{"id": 1},
			},
		},
	}

	result, err := handleListUsers(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListRoles(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListRoles(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListRights(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListRights(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleGetMFAPolicy(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"policy": "MFA_POLICY_NONE",
		},
	}

	result, err := handleGetMFAPolicy(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListLDAPConfig(t *testing.T) {
	testCases := []map[string]interface{}{
		{
			"members": map[string]interface{}{
				"ldapServer": map[string]interface{}{"value": "ldap://example.com"},
			},
		},
		{
			"members": []interface{}{
				map[string]interface{}{"value": "ldap://example.com"},
			},
		},
	}

	for i, resp := range testCases {
		mock := &testutils.MockMCPServer{Response: resp}

		result, err := handleListLDAPConfig(
			testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}),
			mock.MakeCollectionRequest,
		)
		if err != nil {
			t.Fatalf("case %d: unexpected error: %v", i, err)
		}
		if result == nil {
			t.Fatalf("case %d: expected result but got nil", i)
		}
	}
}

func TestHandleListLDAPConfig_MissingArray(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{},
	}

	_, err := handleListLDAPConfig(testutils.NewMockCallToolRequest(map[string]interface{}{}), mock.MakeCollectionRequest)
	if err == nil {
		t.Error("expected error for missing array parameter")
	}
}

func TestHandleListLDAPConfig_SliceMembers(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"name": "ldapServer", "value": "ldap://example.com"},
			},
		},
	}

	result, err := handleListLDAPConfig(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected first content item to be mcp.TextContent, got %T", result.Content[0])
	}
	if !strings.Contains(textContent.Text, "Found 1 LDAP configuration parameter(s)") {
		t.Errorf("expected count summary for slice members, got: %s", textContent.Text)
	}
}

func TestHandleListLDAPMetadata(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{
				"ldapServer": map[string]interface{}{"type": "string"},
			},
		},
	}

	result, err := handleListLDAPMetadata(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListLDAPMetadata_MissingArray(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{},
	}

	_, err := handleListLDAPMetadata(testutils.NewMockCallToolRequest(map[string]interface{}{}), mock.MakeCollectionRequest)
	if err == nil {
		t.Error("expected error for missing array parameter")
	}
}

func TestHandleListLDAPMetadata_SliceMembers(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"name": "ldapServer", "type": "string"},
			},
		},
	}

	result, err := handleListLDAPMetadata(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected first content item to be mcp.TextContent, got %T", result.Content[0])
	}
	if !strings.Contains(textContent.Text, "Found 1 LDAP metadata parameter(s)") {
		t.Errorf("expected count summary for slice members, got: %s", textContent.Text)
	}
}

func TestHandleListCertificates(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListCertificates(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListTrustCerts(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListTrustCerts(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}
