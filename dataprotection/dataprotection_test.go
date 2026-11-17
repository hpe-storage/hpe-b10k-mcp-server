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

package dataprotection

import (
	"errors"
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/testutils"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestRegisterDataProtectionTools(t *testing.T) {
	srv := testutils.NewMockServer()
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	RegisterDataProtectionTools(srv, mock)

	expected := []string{
		"list-application-servers",
		"list-backup-systems",
		"list-vm-protection-groups",
		"list-protected-virtual-machines",
		"list-vm-backups",
		"list-vm-snapshots",
		"list-cloned-virtual-machines",
		"list-protected-datastores",
		"list-cloned-datastores",
		"list-mssql-protection-groups",
		"list-mssql-instances",
		"list-mssql-databases",
		"list-mssql-snapshots",
		"list-applicationsets-backup",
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

// collectionMock returns a single-member response and records the request it received.
func collectionMock(gotPath *string) CollectionRequestFunc {
	return func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		*gotPath = path
		return map[string]interface{}{
			"members": map[string]interface{}{
				"uid1": map[string]interface{}{"uid": "uid1", "name": "item-1"},
			},
		}, nil
	}
}

// noopMock fails the test if called; used by the missing-array cases, which must
// return before any request is issued.
func noopMock(t *testing.T) CollectionRequestFunc {
	return func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		t.Error("request should not be made without an array parameter")
		return nil, nil
	}
}

func TestHandleListApplicationServers_Success(t *testing.T) {
	var path string
	result, err := handleListApplicationServers(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/application-servers" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 application server(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListApplicationServers_MissingArray(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListApplicationServers(testutils.NewMockCallToolRequest(map[string]interface{}{}), mock)
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListBackupSystems_Success(t *testing.T) {
	var path string
	result, err := handleListBackupSystems(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/backup-systems" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 backup system(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListBackupSystems_MissingArray(t *testing.T) {
	_, err := handleListBackupSystems(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListVMProtectionGroups_Success(t *testing.T) {
	var path string
	result, err := handleListVMProtectionGroups(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/vm-protection-groups" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 VM protection group(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListVMProtectionGroups_MissingArray(t *testing.T) {
	_, err := handleListVMProtectionGroups(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListProtectedVirtualMachines_Success(t *testing.T) {
	var path string
	result, err := handleListProtectedVirtualMachines(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/protected-virtual-machines" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 protected virtual machine(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListProtectedVirtualMachines_MissingArray(t *testing.T) {
	_, err := handleListProtectedVirtualMachines(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListVMBackups_Success(t *testing.T) {
	var path string
	result, err := handleListVMBackups(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/vm-backups" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 VM backup(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListVMBackups_MissingArray(t *testing.T) {
	_, err := handleListVMBackups(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListVMSnapshots_Success(t *testing.T) {
	var path string
	result, err := handleListVMSnapshots(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/vm-snapshots" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 VM snapshot(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListVMSnapshots_MissingArray(t *testing.T) {
	_, err := handleListVMSnapshots(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListClonedVirtualMachines_Success(t *testing.T) {
	var path string
	result, err := handleListClonedVirtualMachines(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/cloned-virtual-machines" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 cloned virtual machine(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListClonedVirtualMachines_MissingArray(t *testing.T) {
	_, err := handleListClonedVirtualMachines(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListProtectedDatastores_Success(t *testing.T) {
	var path string
	result, err := handleListProtectedDatastores(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/protected-datastores" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 protected datastore(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListProtectedDatastores_MissingArray(t *testing.T) {
	_, err := handleListProtectedDatastores(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListClonedDatastores_Success(t *testing.T) {
	var path string
	result, err := handleListClonedDatastores(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/cloned-datastores" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 cloned datastore(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListClonedDatastores_MissingArray(t *testing.T) {
	_, err := handleListClonedDatastores(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListMssqlProtectionGroups_Success(t *testing.T) {
	var path string
	result, err := handleListMssqlProtectionGroups(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/mssql-protection-groups" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 MSSQL protection group(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListMssqlProtectionGroups_MissingArray(t *testing.T) {
	_, err := handleListMssqlProtectionGroups(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListMssqlInstances_Success(t *testing.T) {
	var path string
	result, err := handleListMssqlInstances(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/mssql-instances" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 MSSQL instance(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListMssqlInstances_MissingArray(t *testing.T) {
	_, err := handleListMssqlInstances(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListMssqlDatabases_Success(t *testing.T) {
	var path string
	result, err := handleListMssqlDatabases(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/mssql-databases" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 MSSQL database(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListMssqlDatabases_MissingArray(t *testing.T) {
	_, err := handleListMssqlDatabases(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListMssqlSnapshots_Success(t *testing.T) {
	var path string
	result, err := handleListMssqlSnapshots(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/mssql-snapshots" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 MSSQL snapshot(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListMssqlSnapshots_MissingArray(t *testing.T) {
	_, err := handleListMssqlSnapshots(testutils.NewMockCallToolRequest(map[string]interface{}{}), noopMock(t))
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListApplicationSetsBackup_Success(t *testing.T) {
	var path string
	result, err := handleListApplicationSetsBackup(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), collectionMock(&path))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v3/dataprotection/applicationsets-backup" {
		t.Errorf("unexpected path: %s", path)
	}
	if !strings.Contains(firstText(t, result), "Found 1 application set backup(s)") {
		t.Errorf("unexpected output: %s", firstText(t, result))
	}
}

func TestHandleListApplicationSetsBackup_MissingArray(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, nil
	}
	_, err := handleListApplicationSetsBackup(testutils.NewMockCallToolRequest(map[string]interface{}{}), mock)
	if err == nil {
		t.Fatal("expected error for missing array parameter")
	}
}

func TestHandleListVMBackups_ResponseWithoutMembers(t *testing.T) {
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return map[string]interface{}{"version": "1"}, nil
	}
	result, err := handleListVMBackups(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Content) == 0 {
		t.Fatal("expected at least one content item")
	}
}

func TestHandleListMssqlDatabases_RequestErrorIsPropagated(t *testing.T) {
	wantErr := errors.New("no active session for array 10.0.0.1")
	mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
		return nil, wantErr
	}
	_, err := handleListMssqlDatabases(testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}), mock)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
