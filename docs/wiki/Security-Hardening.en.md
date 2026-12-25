[中文](Security-Hardening) | **English**

# Security Hardening

This page lists the security mechanisms Panel implements today and a suggested hardening checklist. For vulnerability disclosure see [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md): report privately through GitHub Security Advisories and never disclose unfixed issues in public issues.

## Transport and entry

- **HTTPS enforced**: on production Linux both the Web port `:18888` and the Agent Hub `:19999` use TLS. A self-signed certificate is generated on first start and can be replaced by an ACME or uploaded certificate with hot reload. Agents support SHA-256 fingerprint / SPKI pinning.
- **Secret entrance**: once an entrance code is set, visiting `/entrance/<code>` plants the entrance cookie; requests without it (other than legitimate API / agent routes) get an **empty 404**, with no redirect page and no Server fingerprint. Use `panel info` to inspect it and `panel reset-entrance [code]` to change or clear it.
- **IP allow-list**: the panel settings (`ip_whitelist`) support an IP whitelist; sources not on the list get `403` at the entrance, login and 2FA verification steps. If a bad entry locks you out, `panel reset-whitelist` clears it.
- **Cross-site protection**: cross-origin write requests are rejected by CSRF validation, and the session cookie is `HttpOnly + SameSite=Strict`.

## Accounts, 2FA and sessions

- **Passwords**: stored with Argon2id. The initial password is a random 128-bit value (`init_admin.txt`, `0600`).
- **Brute-force protection**: failures are counted per IP — a wrong secret entrance, a wrong username / password and an invalid 2FA ticket all count — and **after 5 accumulated failures the IP is blacklisted for 24 hours**, with a security audit entry (`ip_banned_24h`). The blacklist can be viewed, manually banned / unbanned or cleared in the UI (security page), or handled with `panel reset-blacklist [ip]`. The login endpoint is additionally rate-limited per IP.
- **TOTP 2FA**: after the password check a one-time ticket valid for 3 minutes and bound to the source IP is issued; it is then redeemed with a 6-digit code (replay-protected) or a **one-time recovery code**. The QR code on the settings page is generated offline by the backend. If you lose your device, use `panel reset-2fa`.
- **Sessions**: server-side sessions last 7 days by default; you can list all signed-in devices and revoke any of them.
- **API tokens**: support scopes, IP restrictions and expiry — a good fit for CI/CD and Prometheus.

## Permissions (RBAC)

- Three built-in roles, `admin` / `operator` / `viewer`, plus **custom roles** with a `(module, action)` permission matrix.
- Access can be granted per **node** and even per **single container** on a node — handy for sharing one machine or one container with a friend or co-tenant.
- `viewer` cannot access cron jobs and sees `compose_yaml` and container environment variables redacted; tokens without the `*` scope cannot reach the user, key, session, 2FA, migration or uninstall endpoints.
- Developer note: every new route must get a permission mapping in `internal/auth/rbac.go`; unmapped routes are denied for non-admin users by default.

## Guard rails for dangerous actions

- Deleting databases / sites / containers / Compose stacks, force-killing processes, emptying the trash, rotating tokens, whole-host upgrades and similar endpoints require the `X-Confirm-Action: true` header, and the front end shows a confirmation dialog.
- **SSH anti-lockout**: before password login is disabled, Panel verifies that the current user's `~/.ssh/authorized_keys` contains at least one valid public key; changing the `sshd` port also opens the new port in the firewall. SSH brute-force protection (`sshguard`) bans automatically, and remote hosts use TOFU `known_hosts`.
- **Firewall auto-revert**: after changing `nftables` / `ufw` rules, if the front end does not confirm within 15 seconds the previous rules are restored so you cannot lock yourself out.
- **Config snapshots**: changes to Nginx / sshd and similar configs keep the latest 5 versions for one-click rollback.
- **File trash**: deleted files move to the hidden `.panel_trash` directory on the node and can be restored or purged.
- **Anti-scan**: the website module can enable a catch-all block (see [Websites and Certificates](Websites-and-Certs.en)).

## Data and outbound safety

- **Credential vault**: TOTP secrets, DNS API tokens, SSH private keys, database passwords, remote-storage configs, notification tokens and similar secrets are encrypted at rest with AES-256-GCM. The master key is `<data dir>/master.key` (`0600`; it can also be injected through `PANEL_MASTER_KEY`). Back it up together with the database.
- **SSRF protection**: outbound HTTP validates the resolved IP **at dial time** and rejects cloud metadata (`169.254.169.254`, …), link-local, unspecified and multicast addresses; setting `block_private_outbound=true` additionally rejects private and loopback ranges.
- **Audit log**: mutating requests and security events are recorded with sensitive fields redacted; clearing the audit log needs the `security:write` permission plus confirmation.
- **Security baseline and CVEs**: a built-in baseline check (`/api/v1/security/baseline`) and OSV.dev-based CVE scanning with upgrade (only entries that have a fixed version are shown).

## Suggested hardening checklist

1. Change the initial password right after installing, enable 2FA and store the recovery codes safely.
2. Set a hard-to-guess secret entrance.
3. Bind a domain to the panel and use a trusted ACME certificate.
4. Use `operator` / `viewer` or custom roles day to day rather than `admin`.
5. In the cloud security group, open only what is necessary: `18888` (restrict it with the IP whitelist if you can); if you have no remote nodes, `19999` does not need to be public.
6. Set up [backups](Backup-and-Restore.en) and back up `master.key`; configure [notification channels](Alerts-and-Notifications.en) so security events reach you.
7. Run the security baseline check and CVE scan regularly, and [update](Install-and-Ports.en) promptly.

---

**Sources**: `SECURITY.md` (defense-in-depth list), `internal/auth/auth.go` (`MaxFailedAttempts = 5`, `LockDuration = 24h`, `SessionTTL = 7d`, 3-minute MFA ticket), `internal/auth/middleware.go` (IP-blacklist rejection, CSRF `40305`), `internal/auth/rbac.go` (built-in roles, deny-by-default for unmapped routes), `cmd/panel-server/main.go` (`reset-*` subcommands), `internal/server/api/server_routes.go` (`/api/v1/auth/*`, `/api/v1/security/ip-blacklist`, `/api/v1/firewall/*`, `/api/v1/ssh/*`), `docs/ARCHITECTURE.md` (§3 security), `CHANGELOG.md` (v1.0.0 RBAC redaction, audit clearing, SSRF, three SSH auth modes), `CONTRIBUTING.md` (RBAC mapping rule).
