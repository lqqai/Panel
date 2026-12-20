# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :---: |
| `v1.x` (latest release) | ✓ |
| `< v1.0.0` | ✗ |

## Reporting a Vulnerability

Please **do not** open public GitHub issues for security vulnerabilities.

Instead, report suspected vulnerabilities privately via GitHub Security Advisories (`Security` -> `Report a vulnerability`) on this repository. Include:

- Affected component (`panel-server`, `panel-agent`, API route, or script) and version
- Minimal reproduction steps or proof-of-concept
- Potential impact assessment

We aim to acknowledge reports within **48 hours** and provide a fix or mitigation guidance as quickly as possible.

## Core Defense-in-Depth Mechanisms

- **Transport**: Production Linux forces TLS on `:18888` (Web UI / API) and `:19999` (Agent Hub), with optional ACME issuance, hot reload, and SHA-256 certificate pinning (`--tls-sha256` / SPKI pinning on install).
- **Authentication & Access Control**: Argon2id password hashing, TOTP 2FA with replay protection and one-time recovery codes, secret entrance path, 24h IP brute-force blacklist, per-IP rate limiting, read-only `viewer` RBAC, scoped API tokens, and `X-Confirm-Action: true` confirmation header for destructive actions.
- **Credential Vault**: Sensitive secrets (TOTP secrets, DNS API tokens, SSH private keys, database passwords, remote storage configs, notify tokens) are encrypted at rest with AES-256-GCM using `DATA_DIR/master.key` (`0600`).
- **Outbound SSRF Protection**: `proxyhttp.SafeClient` validates resolved IPs at dial time to block cloud metadata (`169.254.169.254`, `100.100.100.200`, `fd00:ec2::254`), link-local, unspecified, and multicast targets (and optionally RFC1918/loopback via `settings.block_private_outbound=true`).
- **Auditability**: Mutating requests and security events are logged with sensitive fields redacted.
