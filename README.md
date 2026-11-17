# HPE Alletra Storage MP B10000 MCP Server

An [MCP (Model Context Protocol)](https://modelcontextprotocol.io/) server that provides AI assistants with read-only access to HPE Alletra Storage arrays via the WS-APIv3 REST interface.

## Overview

This MCP server enables AI assistants (like Claude Desktop, GitHub Copilot, or other MCP-compatible clients) to query and monitor HPE Alletra Storage arrays. It provides 90+ tools for retrieving information about volumes, hosts, performance metrics, alerts, system configuration, API schema discovery, and more.

**Security Note:** This server is currently **read-only**.

## Features

- **Authentication Management**: Secure session handling with connect/disconnect, multi-user credentials, and automatic cleanup of idle connections
- **Role-Based Access Control**: Per-tool RBAC — browse users get read-only tools, super users get audit and event log tools
- **Comprehensive Monitoring**: Access to volumes, hosts, VLUNs, CPGs, disks, ports, and more
- **Performance Metrics**: Query System Reporter statistics for IOPS, throughput, latency
- **Health & Alerts**: Monitor system alerts, tasks, and telemetry status
- **Configuration Visibility**: View users, roles, domains, QoS policies, schedules
- **Replication & Protection**: Check remote copy configuration and ransomware protection status
- **API Schema Discovery**: Query live field definitions from the array's own API schema
- **API Response Limits**: Responses capped at 100MB to prevent memory exhaustion
- **Tool Enable/Disable UI**: Individually or by tag, via an interactive terminal UI or scriptable CLI commands (`tools`) — see [Enabling / Disabling Tools](#enabling--disabling-tools)

## Installation

### Prerequisites

- Go 1.27.3 or later
- Network access to HPE Alletra Storage arrays
- Valid credentials for WS-APIv3 REST API

### Build from Source

```bash
git clone <repository-url>
cd hpe-b10k-mcp-server
go build .
```

This produces the `hpe-b10k-mcp-server` binary.

### Build for debugging
```bash
cd hpe-b10k-mcp-server
go build -gcflags="all=-N -l" .
```

This produces the `hpe-b10k-mcp-server` binary more suitable for debugging. After starting Copilot with this MCP server enabled,
you can attach your favorite debugger to the process Copilot launches.

## Configuration

### Configuration File

The server reads its configuration from **`mcpserver-configuration.json`** in the **same directory as the binary**. The file must be a regular file with permissions `0600` (no group or other access), and it must not be a symlink. For best security, make sure it is also owned by the user running the server. If the file is missing or has insecure permissions, the server still starts but all tools that require an array connection will return an actionable error explaining what to do.

The file contains a `settings` block and an `arrays` map:

```json
{
  "settings": {
    "usePasswordStringMethod": true
  },
  "arrays": {
    "lab": {
      "array": "lab-array.example.com",
      "username": "myuser",
      "password": "b64:cGFzc3dvcmQ=",
      "SSLConfiguration": {
        "verifyHostCertificate": false
      }
    },
    "prod": {
      "array": "prod-array.example.com",
      "username": "admin",
      "password": "b64:c2VjcmV0",
      "SSLConfiguration": {
        "verifyHostCertificate": true
      }
    },
    "lab/alice": {
      "array": "lab-array.example.com",
      "username": "alice",
      "password": "b64:YWxpY2VwYXNz",
      "SSLConfiguration": {
        "verifyHostCertificate": false
      }
    }
  }
}
```

#### Multi-User Credentials

You can register multiple usernames for the same array using a composite key format `alias/username`:

```json
"lab/bob":   { "array": "lab-array.example.com", "username": "bob",   ... },
"lab/alice": { "array": "lab-array.example.com", "username": "alice", ... }
```

When connecting, specify which user with the `username` parameter:

```
Connect to lab as alice
Connect to lab as bob
```

If only one credential exists for an alias, the username is optional. If multiple exist and no username is given, the server returns an error listing the available usernames. Only one session per array is active at a time — connecting as a different user automatically replaces the previous session.

**Arrays fields:**

| Field | Description |
|---|---|
| `array` | Hostname or IP of the array |
| `username` | WS-APIv3 username |
| `password` | WS-APIv3 password |
| `SSLConfiguration.verifyHostCertificate` | Set to `true` to enable TLS certificate verification (default `false` for self-signed certs) |
| `SSLConfiguration.caCertPEM` | Optional. One or more PEM-encoded certificates (a certificate or chain) to pin the connection to. When set, the array's presented certificate must chain to this value and is verified strictly against it, overriding `verifyHostCertificate`. |

**Settings fields:**

| Field | Default | Description |
|---|---|---|
| `usePasswordStringMethod` | `false` | When `true`, sends the password as a plain string rather than a character array. Some arrays require this. |

> **Role enforcement:** On login the server checks the `arrayPrivileges` returned by the array and only allows sessions whose roles are all within the permitted set (`browse`, `super`).  Sessions with any other role (e.g. `edit`, `all`, `audit`) are rejected and immediately logged out.  Users with only the `super` role can connect but are restricted to tools that explicitly require `super` (e.g. `list-auditlog`, `list-eventlog`); they cannot run browse-level tools such as `list-volumes`.

> **Note:** Passwords in `mcpserver-configuration.json` are stored as base64-encoded strings (prefixed `b64:`) when written by the `add` command.  This provides basic shoulder-surf protection — it is obfuscation, not encryption.  Existing files with plain-text passwords continue to work and will be re-encoded the next time the file is written.

> **Note:** `mcpserver-configuration.json` is excluded from the repository via `.gitignore`.

### Checking the Version

```bash
hpe-b10k-mcp-server version
```

```
1.0.0
```

The version is embedded from `version/version.txt` at build time and is also reported as the MCP server's implementation version.

### Managing the Configuration File

The binary includes subcommands for managing `mcpserver-configuration.json`. The file is always read from and written to the same directory as the binary.

#### List configured arrays

```bash
hpe-b10k-mcp-server list
```

```
NAME    ARRAY                                  USERNAME   VERIFY CERT   CA CERT PIN
lab     lab-array.example.com                  admin      no            no
prod    prod-array.example.com                 admin      no            yes
```

Passwords are never displayed.

#### Add or update an array

```bash
hpe-b10k-mcp-server add <name> <array> <username> [--verify-cert] [--ca-cert <path>] [--stdin]
```

Examples:

```bash
hpe-b10k-mcp-server add lab lab-array.example.com admin
hpe-b10k-mcp-server add lab lab-array.example.com alice    # adds as lab/alice
hpe-b10k-mcp-server add prod prod-array.example.com admin --ca-cert /path/to/array-cert-chain.pem
```

The password is prompted interactively with echo disabled so it does not appear in shell history. Pass `--verify-cert` to enable TLS certificate verification for arrays with CA-signed certificates. Pass `--ca-cert <path>` to a PEM file (certificate or chain) to pin the connection to that specific certificate — the file's contents are read once, validated, and stored in `mcpserver-configuration.json`; the original file is not needed afterward. A pinned certificate is verified on every connection regardless of `--verify-cert`. Flags may be given before or after the positional `<name> <array> <username>` arguments.

If stdin is not a terminal (e.g. `add` is invoked from a script or test harness), the password prompt fails with an error unless `--stdin` is given. With `--stdin`, the full first line of stdin is read as the password (no echo, since there's no terminal to echo to) and a confirmation is printed to stderr (`Password accepted via non-interactive stdin, length N`) without ever printing the password itself:

```bash
printf '%s\n' "$PASSWORD" | hpe-b10k-mcp-server add --stdin lab lab-array.example.com admin
```

When you add a second username for the same array, it is stored with the composite key `name/username` (e.g. `lab/alice`). The first entry keeps its original key.

#### Remove an array

```bash
hpe-b10k-mcp-server remove <name> [<username>]
```

Examples:

```bash
hpe-b10k-mcp-server remove lab            # removes if only one entry
hpe-b10k-mcp-server remove lab alice       # removes the lab/alice entry
```

When multiple usernames exist for the same alias and no username is specified, the command lists the available usernames and asks you to be more specific.

### Enabling / Disabling Tools

Every tool belongs to a tag (the package that registers it — see the section headings under [Available Tools](#available-tools), e.g. `alerts`, `storage`, `ransomware`). Tools can be enabled or disabled individually or by whole tag, either through an interactive UI or via non-interactive commands for scripting. Changes take effect immediately on any running server — no restart required.

**Interactive UI:**

```bash
hpe-b10k-mcp-server tools
```

Tools are displayed in a compact grid (up to 4 columns, sized to your terminal width), grouped by tag, with only the checkbox and tool name shown (run `tools list` for full descriptions). Navigate with the arrow keys (or `h`/`j`/`k`/`l`) — left/right move within a tag's row, up/down move to the same column in the row above/below — press `space`/`enter` to toggle the tool under the cursor, `a` to toggle every tool sharing its tag on/off together, and `q` to quit. Requires an interactive terminal.

**Non-interactive commands:**

```bash
hpe-b10k-mcp-server tools list                        # show every tool, its tag, and enabled state
hpe-b10k-mcp-server tools disable list-alerts         # disable a single tool by name
hpe-b10k-mcp-server tools enable list-alerts          # re-enable it
hpe-b10k-mcp-server tools disable --tag ransomware    # disable every tool in a tag
hpe-b10k-mcp-server tools enable --tag ransomware     # re-enable every tool in a tag
hpe-b10k-mcp-server tools reset list-alerts           # remove an override, reverting to enabled
hpe-b10k-mcp-server tools reset --tag ransomware      # remove a tag override
```

Overrides are stored in `tools-config.json`, next to `mcpserver-configuration.json` in the server binary's directory. Session-management tools (`connect`, `disconnect`, `list-configured-arrays`) are always enabled and cannot be disabled.

Add the server using /mcp add command:

```
/mcp add hpe-alletra /path/to/hpe-b10k-mcp-server
```

or, fill in the form Copilot CLI displays

### MCP Client Setup

Add the server to your MCP client configuration (e.g., Claude Desktop):

**macOS/Linux** (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "hpe-alletra": {
      "command": "/path/to/hpe-b10k-mcp-server"
    }
  }
}
```

**Windows** (`%APPDATA%\Claude\claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "hpe-alletra": {
      "command": "C:\\path\\to\\hpe-b10k-mcp-server.exe"
    }
  }
}
```

Restart your MCP client after updating the configuration.

## Usage

### Connecting to an Array

First, ensure the array is listed in `mcpserver-configuration.json` (see [Configuration File](#configuration-file)), then ask the AI assistant to connect using either the alias or the full hostname:

```
Connect to array lab
```

```
Connect to array lab-array.example.com
```

The server looks up the credentials from the file — no username or password is passed through the AI assistant. Sessions automatically expire after 30 minutes of inactivity.

### Disconnecting from an Array

To explicitly end a session:

```
Disconnect from array lab
```

This sends a logout request to the array and removes the session from memory. Sessions are also cleaned up automatically after 30 minutes of inactivity.

### Example Queries

```
Show me all volumes on array lab
```

```
What hosts are configured on prod
```

```
Get performance statistics for volumes vol1,vol2,vol3 on array lab
```

```
List all critical alerts on lab
```

```
Check ransomware protection status for application set AppSet1 on prod
```

## Available Tools

Tags used for enabling/disabling tools (see [Enabling / Disabling Tools](#enabling--disabling-tools)) are derived from the Go package that registers each tool, which does not always match the descriptive groupings below — run `hpe-b10k-mcp-server tools list` to see each tool's actual tag.

### Authentication & Sessions
- `connect` - Create a WS-APIv3 session using credentials from the server-side configuration file. Supports optional `username` parameter for multi-user arrays.
- `disconnect` - End an active session for an array (sends logout to the array and removes session from memory)
- `list-configured-arrays` - List all arrays configured in the configuration file (alias, username, verify-cert, CA cert pin; hostnames/IPs and passwords never shown)

### System Information
- `get-systems` - System model, serial, licenses, nodes, software versions
- `get-server-info` - Localization, time, OS build details
- `get-syscapacity` - Capacity summary, efficiency ratios, deduplication savings
- `get-health` - Health check results by category (alerts, file system, ports, nodes) with issue descriptions and corrective actions
- `list-osinfo` - OS configuration constants including host OS personas, max LUN ID, file service flags, and remote copy limits

### Storage Resources
- `list-volumes` - User volumes including names, sizes, provisioning, states (excludes internal/system-reserved volumes by default; pass `includeSystem=true` to include them)
- `list-snapshots` - Snapshot metadata with expiration times
- `list-cpgs` - Storage pools with RAID configs, disk types, capacity
- `list-disks` - Physical disk inventory with positions, types, states
- `get-applicationset` - Volume set details with member lists
- `list-applicationsets` - All application sets (volume sets) with member lists, snapshot schedules, replication group associations, and protection policies
- `list-domainsets` - Domain sets with member domain lists and set-level policies

### File Services
- `list-fileservice` - Per-node File Service enablement, ransomware detection status, and capacity summary
- `get-fileservice` - Specific File Service resource by uid
- `list-fileshares` - File shares with protocol, mount path, host IP, and state
- `get-fileshare` - Specific File Share resource by uid
- `list-filesharesettings` - File Share Settings with client access rules and host/share counts
- `get-filesharesetting` - Specific File Share Setting resource by uid
- `list-filesystems` - FileSystems with size, provisioning, dedupe/compression settings, and snapshot schedules
- `get-filesystem` - Specific FileSystem resource by uid

### Hosts & Connectivity
- `list-hosts` - Host definitions with initiators and personas
- `list-hostsets` - Host collections for management
- `list-vluns` - Volume exports with host mappings and LUN IDs
- `list-hostpaths` - Host-to-port connectivity paths

### Network & Fabric
- `list-ports` - Host-facing storage ports (FC/iSCSI/NVMe)
- `list-ports-internal` - Internal interconnect ports
- `list-ports-mgmt` - Management network interfaces
- `list-switches` - External switch configurations
- `list-switch-port` - Switch port details
- `list-targets` - Unrecognized non-HPE storage targets discovered on the SAN fabric

### Performance & Monitoring
- `get-performance-stats-vluns` - VLUN IOPS, throughput, latency, queue length, and busy percentage
- `get-performance-stats-cpu` - CPU utilization metrics (user, system, idle)
- `get-performance-stats-cache` - Cache hit/miss rates and utilization
- `get-performance-stats-cpgspace` - CPG capacity usage, growth rates, and space allocation
- `get-performance-stats-disks` - Physical disk IOPS, throughput, service time, and queue depth
- `get-performance-stats-diskspace` - Physical disk capacity usage and free space
- `get-performance-stats-lds` - Logical disk (LD) IOPS, throughput, service time, and utilization
- `get-performance-stats-ldspace` - Logical disk (LD) capacity usage and allocation
- `get-performance-stats-ports` - Port IOPS, throughput, packet rates, and utilization
- `get-performance-stats-qos` - QoS rule performance, latency targets, IOPS limits, and bandwidth
- `get-performance-stats-rgiodensity` - IO distribution and density metrics across RAID groups
- `get-performance-stats-statfs` - Filesystem usage, capacity, and metadata metrics
- `get-performance-stats-fsspace` - Filesystem capacity, usage, and space allocation
- `get-performance-stats-sysspace` - System capacity usage, reserved space, and allocation
- `get-performance-stats-vv` - Volume (VV) IOPS, throughput, latency, and busy percentage
- `get-performance-stats-vvspace` - Volume (VV) capacity usage, provisioned space, and dedup metrics
- `list-alerts` - System alerts and activity notifications
- `list-tasks` - Active and completed operations
- `list-sralertcrit` - Performance alert criteria

### Security & Access
- `list-users` - User accounts with roles and status
- `list-roles` - User roles with permissions
- `list-rights` - Available permission definitions
- `list-domains` - Multi-tenancy domain definitions
- `get-mfa-policy` - Multi-factor authentication policy
- `list-auditlog` - Audit log records with filtering by time range, username, role, IP, operation name, object name, and result (requires `super`)
- `list-eventlog` - System event log records with time range (`min-minutes` or start/end time), severity/class/component/type filters, and a record cap (default 1000, max 10000) (requires `super`)
- `list-ldap-config` - Active LDAP authentication configuration parameters
- `list-ldap-metadata` - Schema metadata for supported LDAP configuration parameters

### Protection & Replication
- `check-ransomware-status` - Ransomware protection for volume sets
- `get-ransomware-confidence` - System-wide detection confidence level
- `list-remotecopy` - Remote copy system configurations
- `list-remotecopygroups` - Replication group configurations
- `list-remotecopygrouptargets` - Target array associations
- `list-remotecopygroupvolumes` - Volume memberships in replication
- `list-remotecopylinks` - Physical/logical links between arrays
- `list-remotecopytargets` - Configured target arrays

### Data Protection
- `list-application-servers` - Registered application hosts with platform/OS details, cluster membership, protection agent state, and installed applications
- `list-backup-systems` - Registered StoreOnce backup systems with catalyst stores, initiators, firmware, and storage capacities
- `list-vm-protection-groups` - VM protection groups with hypervisor manager association, static and dynamic membership, protected assets, and schedule IDs
- `list-protected-virtual-machines` - Protected virtual machines with local/backup/remote protection flags, schedule counts and IDs, and owning protection group
- `list-vm-backups` - Virtual machine backups with backup type, point-in-time/retention/expiration times, target store and backup system
- `list-vm-snapshots` - Virtual machine snapshots with captured VMs, datastores, virtual disks, volume snapshot sets, and schedules
- `list-cloned-virtual-machines` - Cloned virtual machines with parent VM, source copy and copy type, and source volume set
- `list-protected-datastores` - Protected datastores with protection flags, snapshot/backup/remote schedule IDs, backing volume set, and protection source type
- `list-cloned-datastores` - Cloned datastores with parent datastore, source copy, and source volume set
- `list-mssql-protection-groups` - SQL Server protection groups with members, protected databases, and snapshot schedule IDs
- `list-mssql-instances` - SQL Server instances with owning application server, product/release version, credential username and auth mode, and protectability
- `list-mssql-databases` - SQL Server databases with instance and availability group, size, backing volumes, protection group, and clone details
- `list-mssql-snapshots` - SQL Server snapshots with source instance, associated databases, volume snapshot set, and schedules
- `list-applicationsets-backup` - Application set backups with consistency level, individual backup details, and source snapshot/volume sets

### Schedules & QoS
- `list-schedules` - Snapshot schedules and automated tasks
- `get-schedule` - Specific schedule configuration
- `find-vvset-schedules` - Schedules operating on a volume set
- `list-qosconfigs` - QoS rules with IOPS/bandwidth limits

### Support & Telemetry
- `list-contacts` - Call Home contact information
- `list-installationsites` - Physical location details
- `get-telemetry-status` - Call Home telemetry connectivity status
- `get-rdaconfig` - Remote Device Access configuration
- `get-alert` - Detailed alert information by ID

### Certificates & Integration
- `list-certificates` - SSL/TLS certificates for array services
- `list-trustcerts` - Trusted CA certificates
- `list-vcentersettings` - VMware vCenter integration configs

### Software Updates
- `get-software-recommendations` - Available OS updates
- `get-software-status` - Current update operation status

### API Schema & Discovery
- `get-openapi-doc-status` - Show cached OpenAPI document version and size for an array (document itself is never exposed to the AI)
- `describe-resource` - Return field names, types, and descriptions for a resource type extracted from the array's live API schema; supports: alerts, applicationsets, certificates, contacts, cpgs, disks, domains, domainsets, hostpaths, hosts, hostsets, installationsites, ports, ports-internal, ports-mgmt, qosconfigs, remotecopy, remotecopygroups, remotecopygrouptargets, remotecopygroupvolumes, remotecopylinks, remotecopytargets, rights, roles, schedules, sralertcrit, switch-port, switches, syscapacity, systems, tasks, trustcerts, users, vcentersettings, vluns, volumes (snapshots use volumes)

## Architecture

- **Protocol**: MCP over stdio (JSON-RPC)
- **API**: HPE Alletra WS-APIv3 REST API
- **Session Management**: In-memory storage with automatic 30-minute timeout, explicit disconnect support
- **RBAC**: Per-tool role-based access control. Tools default to requiring `browse` role; `list-auditlog` and `list-eventlog` require `super`. The `super` role does not bypass access checks — it only grants access to tools explicitly requiring it.
- **Security**: HTTPS; certificate verification is configurable per array (default off for self-signed certs), with optional certificate pinning
- **Concurrency**: Mutex-protected session map for thread safety
- **Resource Limits**: 100MB maximum response size per request

## Security Considerations

1. **Credentials**: Credentials are stored in `mcpserver-configuration.json` on the server host, not passed through the AI assistant. The file must have `0600` permissions.
2. **TLS Verification**: Certificate verification is configurable per array in `mcpserver-configuration.json`. Disable it (`verifyHostCertificate: false`) only for arrays with self-signed certificates on trusted networks. For self-signed certificates on untrusted networks, set `SSLConfiguration.caCertPEM` (or use `add --ca-cert <path>`) to pin the connection to the array's specific certificate/chain instead of disabling verification entirely.
3. **Session Storage**: Sessions are stored in memory only and cleared on server restart or after 30 minutes of inactivity.
4. **Read-Only**: Write operations are disabled by default to prevent accidental modifications.

## Development

### Running Tests

```bash
go test ./...
```

### Project Structure

- `main.go` - Entry point; dispatches CLI subcommands or starts the MCP server
- `cli.go` - CLI subcommand implementations (`list`, `add`, `remove`, `version`)
- `cli_tools.go` / `cli_tools_tui.go` - `tools` CLI subcommand (non-interactive commands and the interactive terminal UI) for enabling/disabling tools
- `credentials/` - Credentials file loading, validation, writing, and multi-user lookup
- `toolconfig/` - Loads/saves `tools-config.json` (per-tool/tag enable overrides) with fsnotify hot reload
- `toolregistry/` - Intercepts tool registration to apply per-tool/tag enable state live against the running MCP server
- `mcp-server/` - MCP server construction and HTTP request handling
- `session-mgmt/` - `connect`/`disconnect` tools and session lifecycle
- `rbac/` - Per-tool role-based access control policy and enforcement
- `openapi/` - Fetching/caching of the array's OpenAPI document and the `describe-resource` / `get-openapi-doc-status` tools
- `utils/` - Shared helpers (output formatting, redaction of array host names and secrets)
- `version/` - Embedded release version (`version.txt`)
- Tool packages, each registering one tag: `alerts`, `appsets`, `auditlog`, `csu-sw`, `dataprotection`, `encryption`, `eventlog`, `fileservices`, `hardware`, `ransomware`, `replication`, `security`, `storage`, `support`, `system`, `systemreporter`, `tasks`, `vcenter`
- `testutils/` - Shared test mocks
- `go.mod` - Go module dependencies

### Adding New Tools

1. Add a tool definition in `registerTools()`
2. Implement the handler function (e.g., `handleListXXX`)
3. Use `doHTTPRequest()` for authenticated API calls
4. Return structured JSON responses
5. Update the "Available Tools" section of this README
6. The tool automatically becomes individually enable/disable-able, tagged with the Go package it's registered from (`registerTools()`'s `guardedFor("<tag>")` call) — no extra wiring needed
7. **Run `hpe-b10k-mcp-server tools list` and confirm the new tool appears with the expected tag** — this is also what powers the interactive `tools` UI's grid menu, so a missing/mistagged entry there means the tool is missing/mistagged in the UI too. See [`.github/skills/add-mcp-tool/SKILL.md`](.github/skills/add-mcp-tool/SKILL.md) for the full step-by-step checklist, which includes this verification step.

## Troubleshooting

**"No active session for array" error**
- Run the `connect` tool first to authenticate
- Verify the array is listed in `mcpserver-configuration.json` (use `hpe-b10k-mcp-server list` to check)

**Connection timeouts**
- Verify network connectivity to the array
- Check that WS-APIv3 is enabled on the array

**Session expires frequently**
- Sessions timeout after 30 minutes of inactivity
- Reconnect using the `connect` tool

**Large responses fail**
- Responses are limited to 100MB
- Consider filtering results or querying specific resources

## License

Released under the [MIT License](LICENSE).

## Support

For bugs and feature requests, please open an [issue](https://github.com/hpe-storage/hpe-b10k-mcp-server/issues) on GitHub.

## Version

- MCP Server: 1.0.0
- Go: 1.27.3+
- MCP Go SDK: github.com/mark3labs/mcp-go v1.5.0
