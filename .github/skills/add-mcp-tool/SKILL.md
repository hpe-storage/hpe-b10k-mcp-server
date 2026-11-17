---
name: add-mcp-tool
description: >
  Step-by-step guide for adding a new tool to the hpe-b10k-mcp-server MCP server.
  Use this skill whenever asked to add, implement, or create a new tool in this
  repository.
---

# How to Add a New Tool to the hpe-b10k-mcp-server

Follow every step below in order. Do not skip the README or test steps.

---

## Step 1 – Choose or create the right domain package

Tools are grouped by domain. Each domain lives in its own top-level package
directory. Existing packages:

| Package | Domain |
|---|---|
| `alerts/` | Alerts and activity notifications |
| `appsets/` | Application sets (vvsets) |
| `auditlog/` | Audit log records |
| `csu-sw/` | Controller software updates |
| `encryption/` | Encryption configuration |
| `hardware/` | Physical hardware (disks, ports, switches) |
| `openapi/` | API schema discovery |
| `ransomware/` | Ransomware protection |
| `replication/` | Remote copy / replication |
| `security/` | Users, roles, certificates |
| `storage/` | Volumes, VLUNs, CPGs, hosts, QoS |
| `support/` | Contacts, telemetry, RDA |
| `system/` | System info, capacity, health |
| `systemreporter/` | Performance statistics |
| `tasks/` | Background tasks |
| `vcenter/` | VMware vCenter integration |

> **Do not add tools to `rbac/` or `session-mgmt/`.** These are infrastructure
> packages with different registration patterns. `rbac/` contains only the RBAC
> policy engine. `session-mgmt/` registers `connect`/`disconnect` on the raw
> server (not the RBAC-guarded server) and uses a specialized signature; changes
> there require coordination with session lifecycle code.

**If the new tool fits an existing package**, add it to that package's `.go`
and `_test.go` files.

**If a new domain is needed**, create a new directory (e.g., `newdomain/`) and
add `newdomain.go` and `newdomain_test.go`.

---

## Step 2 – Define the tool in a `Register*Tools` function

Every package exposes one function that registers all of its tools:

```go
func RegisterXxxTools(
    srv interface {
        AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
    },
    makeRequest RequestFunc,                // only if needed for single-object requests
    makeCollectionRequest CollectionRequestFunc, // only if needed for list/collection requests
) {
    srv.AddTool(mcp.Tool{
        Name:        "my-new-tool",
        Description: "One sentence describing what the tool returns and when to use it.",
        InputSchema: mcp.ToolInputSchema{
            Type: "object",
            Properties: map[string]interface{}{
                "array": map[string]interface{}{
                    "type":        "string",
                    "description": "Hostname or IP of the HPE Alletra Storage array",
                },
                // Add additional parameters here as needed.
            },
            Required: []string{"array"},
        },
    }, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        return handleMyNewTool(request, makeCollectionRequest)
    })
}
```

Use the function signature types already defined in the package (e.g.,
`CollectionRequestFunc`, `RequestFunc`). If you are adding to an existing
package these types are already declared. If you are creating a new package,
declare them at the top of the file, matching the signatures in `mcp-server/mcpserver.go`:

```go
// For GET collection endpoints (returns members map):
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// For GET single-object endpoints:
type RequestFunc func(array, method, path string, body interface{}) (map[string]interface{}, error)
```

---

## Step 3 – Implement the handler function

Handler functions follow this pattern:

```go
func handleMyNewTool(
    request mcp.CallToolRequest,
    makeCollectionRequest CollectionRequestFunc,
) (*mcp.CallToolResult, error) {

    // 1. Extract and validate required parameters.
    array := request.GetString("array", "")
    if array == "" {
        return nil, fmt.Errorf("missing required parameter: array")
    }
    // Optional string parameter:
    //   name := request.GetString("name", "")
    // Optional integer parameter (validate before converting — see alerts.go for the pattern):
    //   rawID := request.GetFloat("id", -1)
    //   if math.IsNaN(rawID) || math.IsInf(rawID, 0) || rawID != math.Trunc(rawID) {
    //       return nil, fmt.Errorf("invalid id parameter")
    //   }
    //   id := int(rawID)
    // Optional boolean parameter:
    //   flag := request.GetBool("flag", false)

    // 2. Call the array API.
    data, err := makeCollectionRequest(array, "GET", "/api/v3/myresource", nil, false)
    if err != nil {
        return nil, err
    }

    // 3. Format and return the result.
    members, ok := data["members"].(map[string]interface{})
    if ok {
        result := fmt.Sprintf("Found %d items on %s:\n\n%s",
            len(members), array, utils.FormatResponse(data))
        return mcp.NewToolResultText(result), nil
    }
    return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}
```

**`MakeCollectionRequest` vs `MakeRequest`:**

Choose based on the actual shape of the API response and look at analogous existing tools:

- Use `makeCollectionRequest` when the API returns a JSON object with a `members`
  key (most list endpoints). Examples from this repo:
  - `GET /api/v3/volumes` → `storage/storage.go` `handleListVolumes`
  - `GET /api/v3/alerts` → `alerts/alerts.go` `handleListAlerts`
  - `GET /api/v3/systems` → `system/system.go` `handleGetSystems`

- Use `makeRequest` (single-object `RequestFunc`) when the API returns a flat
  JSON object without a `members` key. Examples:
  - `GET /server/info` → `mcp-server/mcpserver.go` `handleGetServerInfo`
  - `GET /api/v3/syscapacity` → `system/system.go`

**`isCollectAll` argument:**

Pass `true` as the last argument to `makeCollectionRequest` **only** when you
need the `experimentalfilter` API feature AND you have already appended the
required filter query parameter to the endpoint path (e.g.,
`/api/v3/applicationsets?name=MySet`). Passing `true` without a query parameter
produces an invalid request. See `appsets/appsets.go` and `ransomware/ransomware.go`
for working examples. For all ordinary list queries, pass `false`.

Always import `github.com/hpe-storage/hpe-b10k-mcp-server/utils` and call `utils.FormatResponse(data)`
for consistent JSON output formatting.

---

## Step 4 – Register the package in `mcp-server/mcpserver.go`

Open `mcp-server/mcpserver.go` and make two edits:

### 4a. Add the import

```go
import (
    // … existing imports …
    "github.com/hpe-storage/hpe-b10k-mcp-server/newdomain"   // only for a brand-new package
)
```

(Skip this if adding to an existing package — it is already imported.)

### 4b. Call `Register*Tools` inside `registerTools()`

Add your call alongside the other `Register*Tools` calls. All non-session tools
must go through `guarded` (the RBAC-checked server), not `s.server` directly:

```go
func (s *MCPServer) registerTools() {
    guarded := rbac.NewGuardedServer(s.server, s.rbacPolicy, s.RoleLookup)

    sessionmgmt.RegisterSessionTools(s.server, s, s, s.credFunc, s.listFunc, s.settingsFunc)

    // … existing calls …
    newdomain.RegisterNewDomainTools(guarded, s.MakeCollectionRequest)
}
```

The comment above `registerTools()` reminds you: **also update README.md**.

---

## Step 5 – Update RBAC policy (only if needed)

By default, every tool requires the `browse` role. If the new tool should
require a different role (e.g., `super` for sensitive data like audit logs),
add it to `rbac/rbac.go` → `NewDefaultPolicy()`:

```go
func NewDefaultPolicy() *Policy {
    return &Policy{
        toolRoles: map[string][]string{
            "list-auditlog": {"super"},
            "my-new-tool":   {"super"}, // add here only if non-browse
        },
    }
}
```

If the tool should use the default `browse` role, make **no changes** to
`rbac/rbac.go`.

---

## Step 6 – Update README.md

Open `README.md` and add the new tool to the **Available Tools** section under
the appropriate category heading. Follow the existing format exactly:

```markdown
- `my-new-tool` - Brief description of what the tool returns
```

The `registerTools()` function has an explicit comment requiring this update —
do not skip it.

No separate update is needed for the "Enabling / Disabling Tools" section or
the interactive `tools` menu itself — both are driven live off the same tool
registry (`toolregistry.Registry.Catalog()`), tagged automatically by the Go
package the tool is registered in. You do **not** need to add the tool to any
static list for it to show up there. You only need to verify it appears
correctly (see Step 8).

---

## Step 7 – Write tests

Every tool needs tests in `<package>/<package>_test.go`. Follow this pattern:

**If you are adding a tool to an existing package**, update the existing
`TestRegister*Tools` test's expected tool list to include the new tool name.
Failing to do this will cause `go test ./...` to fail even if the implementation
is correct.

```go
package newdomain

import (
    "strings"
    "testing"

    "github.com/mark3labs/mcp-go/mcp"
    "github.com/hpe-storage/hpe-b10k-mcp-server/testutils"
)

// Test that Register*Tools registers the expected tools.
func TestRegisterNewDomainTools(t *testing.T) {
    srv := testutils.NewMockServer()
    mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
        return nil, nil
    }
    RegisterNewDomainTools(srv, mock)

    for _, name := range []string{"my-new-tool"} {
        if _, ok := srv.Tools[name]; !ok {
            t.Errorf("tool %s not registered", name)
        }
        if _, ok := srv.Handlers[name]; !ok {
            t.Errorf("handler for %s not registered", name)
        }
    }
}

// Test the happy path.
func TestHandleMyNewTool_Success(t *testing.T) {
    mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
        return map[string]interface{}{
            "members": map[string]interface{}{
                "item1": map[string]interface{}{"name": "foo"},
            },
        }, nil
    }

    result, err := handleMyNewTool(
        testutils.NewMockCallToolRequest(map[string]interface{}{"array": "10.0.0.1"}),
        mock,
    )
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if len(result.Content) == 0 {
        t.Fatal("expected at least one content item")
    }
    tc, ok := result.Content[0].(mcp.TextContent)
    if !ok {
        t.Fatalf("expected first content item to be mcp.TextContent, got %T", result.Content[0])
    }
    text := tc.Text
    if !strings.Contains(text, "Found 1") {
        t.Errorf("unexpected output: %s", text)
    }
}

// Test the missing-array error path.
func TestHandleMyNewTool_MissingArray(t *testing.T) {
    mock := func(array, method, path string, body interface{}, ef bool) (map[string]interface{}, error) {
        return nil, nil
    }
    _, err := handleMyNewTool(
        testutils.NewMockCallToolRequest(map[string]interface{}{}),
        mock,
    )
    if err == nil {
        t.Fatal("expected error for missing array parameter")
    }
}
```

Use `testutils.MockServer` (for registration tests) and
`testutils.NewMockCallToolRequest` (for handler unit tests). Tests live in the
**same package** as the implementation (not `_test` suffix on the package name).

---

## Step 8 – Build, test, and verify the tools menu

```bash
go build ./...
go test ./...
```

Both commands must succeed with no errors before the work is done.

Then verify the new tool is correctly registered, tagged, and enabled by
default:

```bash
go build -o /tmp/hpe-verify .
/tmp/hpe-verify tools list
```

Confirm the new tool's name and tag appear (tag should match the domain
package chosen in Step 1) and that it shows `yes` under `ENABLED`. This same
catalog also drives the interactive `tools` TUI's grid menu (grouped by tag),
so this check confirms the tool will show up correctly there too — no
separate menu file to update.
