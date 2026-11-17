# Security Policy

## Supported Versions

Security fixes are provided for the latest release only. Please upgrade to the
most recent version before reporting an issue.

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues,
discussions, or pull requests.**

Report vulnerabilities privately using GitHub's
[private vulnerability reporting](https://github.com/hpe-storage/hpe-b10k-mcp-server/security/advisories/new)
for this repository.

Please include as much of the following as you can:

- A description of the issue and its potential impact
- Steps to reproduce, or a proof of concept
- The affected version (`hpe-b10k-mcp-server version`) and platform
- Any suggested mitigation or fix

Do not include real array hostnames, IP addresses, passwords, or session tokens
in your report.

We will acknowledge your report, investigate, and keep you informed of progress.
Please allow us a reasonable time to release a fix before any public disclosure.

## Security Model

This server is read-only and is designed to be run locally by the user who owns
the array credentials. See the "Security Considerations" section of the
[README](README.md) for details, including:

- Credentials are stored in `mcpserver-configuration.json` (mode `0600`), are
  never passed through the AI assistant, and are base64-obfuscated, not
  encrypted.
- TLS certificate verification is configurable per array, and a specific
  certificate can be pinned.
- Only array accounts with the `browse` or `super` role are accepted.
