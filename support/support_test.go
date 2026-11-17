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

package support

import (
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

func TestHandleListContacts(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListContacts(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}

func TestHandleListInstallationSites(t *testing.T) {
	mock := &testutils.MockMCPServer{
		Response: map[string]interface{}{
			"members": map[string]interface{}{},
		},
	}

	result, err := handleListInstallationSites(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "test-array"}), mock.MakeCollectionRequest)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("expected result but got nil")
	}
}
