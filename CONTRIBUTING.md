# Contributing

Thanks for your interest in improving the HPE Alletra Storage MP B10000 MCP
Server. Contributions of all kinds are welcome: bug reports, documentation,
tests, and new read-only tools.

By contributing, you agree that your contributions will be licensed under the
project's [MIT License](LICENSE).

## Reporting Bugs and Requesting Features

Open a [GitHub issue](https://github.com/hpe-storage/hpe-b10k-mcp-server/issues)
with the server version (`hpe-b10k-mcp-server version`), the steps to reproduce,
and what you expected to happen. **Remove array hostnames, IP addresses,
credentials, and any customer data from logs and output before posting.**

Security issues must be reported privately; see [SECURITY.md](SECURITY.md).

## Development Setup

Requirements: the Go version listed in [go.mod](go.mod).

```bash
git clone https://github.com/hpe-storage/hpe-b10k-mcp-server.git
cd hpe-b10k-mcp-server
go build .
go test ./...
```

Before opening a pull request, make sure these pass:

```bash
gofmt -l .        # should print nothing
go vet ./...
go test ./...
```

## Pull Requests

1. Fork the repository and create a topic branch from `main`.
2. Keep each pull request focused on a single change.
3. Add or update unit tests for any behavior you add or change. Tests use mocked
   array responses; no real array is required.
4. Update the [README](README.md) when you change user-visible behavior,
   including the "Available Tools" list.
5. Write a clear description of what changed and why.

## Adding a New Tool

The server is intentionally **read-only**: new tools must not create, modify, or
delete resources on the array. See
[`.github/skills/add-mcp-tool/SKILL.md`](.github/skills/add-mcp-tool/SKILL.md)
for the step-by-step checklist, including RBAC, tagging, and verifying the tool
with `hpe-b10k-mcp-server tools list`.

## Code Guidelines

- Follow standard Go conventions and keep code `gofmt`-formatted.
- Never log or return passwords, session tokens, or array hostnames/IP
  addresses to the AI client. Use the helpers in `utils/` for redaction.
- Use neutral placeholder data in tests, examples, and documentation: hostnames
  under `example.com`, addresses from the documentation ranges (for example
  `192.0.2.0/24`), and generic names such as `lab`, `prod`, `alice`, or `bob`.
  Do not commit real hostnames, IPs, serial numbers, or credentials.
