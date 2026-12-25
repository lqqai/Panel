[中文](README.md) | **English**

# Panel

A **centralized operations panel for people who run multiple VPS** — a soft, eye-friendly charcoal dark theme and a minimal light theme, built with React 19 + HeroUI v3 and a single Go `CGO_ENABLED=0` binary (Web UI on `:18888` / Agent Hub on `:19999`).

> **Live Read-Only Demo (Read-Only Sandbox)**  
> Demo: [http://94.16.105.240](http://94.16.105.240) ｜ Read-only account: `demo` ｜ Password: `DemoPanel123!` (the login page also offers a "one-click demo login")  
> The demo runs in a non-root `systemd` sandbox. `PANEL_DEMO_MODE=1` blocks all write operations, the interactive terminal, the file browser and sensitive endpoints; it exists for feature showcase only.

<p align="center">
  <img src="docs/assets/preview-dark.png" alt="Panel Dark Dashboard" width="49%" />
  <img src="docs/assets/preview-light.png" alt="Panel Light Dashboard" width="49%" />
</p>

<p align="center">
  <img src="docs/assets/preview-fleet.png" alt="Multi-Node Fleet & Assets" width="49%" />
  <img src="docs/assets/preview-appstore.png" alt="App Store 32+ Templates" width="49%" />
</p>

<p align="center">
  <img src="docs/assets/preview-files.png" alt="Dual-Pane File Manager" width="49%" />
  <img src="docs/assets/preview-tools.png" alt="Tools & Diagnostics" width="49%" />
</p>

## Why Panel?

| Dimension | BT Panel / 1Panel | Nezha Monitoring | **Panel** |
|---|---|---|---|
| Centralized multi-VPS management | Mostly single-host | Monitoring-first, light on ops | **Master + Agent Hub two-way operations, plus a cross-node Fleet Overview** |
| Asset management (expiry / cost / traffic) | None | Basic probe only | **Expiry reminders, monthly/yearly cost normalization, traffic-quota protection, groups and tags** |
| Network / tunnels / speed tests | Weak | Weak | **Built-in NodeQuality / iperf3 / port forwarding / WireGuard / frp / realm / gost** |
| PT / media ecosystem | Weak | None | **Built-in qBittorrent Seedbox tuning, Vertex, Emby + 115 suite** |
| Notifications and mobile ops | Generic alerts | One-way notifications | **Two-way action bot over WeCom / DingTalk / Feishu / ServerChan / PushPlus / ntfy / Bark / TG** |
| Permissions and security | Basic | Single user | **Custom role matrix, per-node / per-container grants, forced HTTPS, 2FA, audit** |

## Highlights

- **Node asset management and a cross-node view**: record each machine's provider, group, expiry date, billing cycle, renewal price, monthly traffic quota and reset day (leave empty or `0` for unlimited `∞`). You get a normalized total monthly cost, expiry warnings and cross-node traffic alerts. The Fleet Overview shows containers, websites, certificates and alerts of all online nodes on one screen, supports node `Commit SHA` comparison with **"Upgrade outdated nodes only"**, and can run commands and deploy Compose projects in bulk by group.
- **Two-way Compose editing and automatic adoption for containers**: creating / editing / reusing a container supports lossless switching between the form and `docker-compose.yml`, image update detection and one-click pull-and-recreate. External Docker Compose projects on the host are scanned automatically and can be adopted and edited in one click.
- **Remote App Store (32+ built-in templates)**: online sync of `appstore/index.json`, one-click import of CasaOS / 1Panel / Compose definitions into a form, with a built-in offline fallback. Parameters are filled in through forms (the server generates random secrets and detects port conflicts). On install you can optionally bind a domain to a reverse proxy with an automatically issued certificate; one-click upgrade (automatic pre-upgrade backup + rollback on failure) and one-click backup to the Backup Center are supported.
- **Simple / Geek modes and a customizable large menu**: the default **Simple Mode** focuses on websites, containers, databases, tools, a plain-language health overview and 3-step site-building reminders (obscure metrics are hidden). One click switches to **Geek Mode**, unlocking full monitoring charts and advanced multi-node tools. The widened left menu supports drag-to-reorder and show/hide, stored separately per mode.
- **Actionable floating AI assistant (automatic read-only diagnosis loop)**: it ships with the free Cloudflare Workers AI source (`@cf/openai/gpt-oss-20b`). The compact single-line floating window renders full Markdown (including nested inline code, tables and copyable code blocks) and persists multi-session history. "Auto read-only" is on by default — purely read-only diagnostic commands run automatically and their output is fed back for analysis (up to 5 steps), while modifying or high-risk commands pause for approval and are written to the audit log.
- **Tsubasa / Hysteria 2 and multi-tab WebSSH**: built-in one-click hosting of Tsubasa and Hysteria 2, with QR-code import, one-click opening of the matching UDP firewall port and `yamabiko.toml` export. WebSSH supports multiple tabs, keeping several local and remote sessions alive at once.
- **Fine-grained permissions and a security baseline**: the preset `admin` / `operator` / `viewer` roles plus a custom permission matrix; access can be granted per node or even per container (share a single machine with a friend or co-tenant). Defaults include forced HTTPS, Argon2id, TOTP 2FA + backup recovery codes, a hidden security entrance, SSH brute-force auto-ban, TOFU `known_hosts`, and `X-Confirm-Action: true` for high-risk operations.
- **Git deployment pipeline**: together with Node / Python / Go / static runtimes it supports HTTPS tokens or auto-generated Ed25519 deploy keys, signature-verified GitHub / Gitea / GitLab webhooks, atomic `current` symlink switching, managed `systemd` services, automatic rollback when the health check fails, and one-click rollback to earlier releases.
- **Localized push channels and two-way Telegram Bot operations**: built-in Telegram, WeCom, DingTalk (with signing), Feishu/Lark (with signing), ServerChan (Turbo/³), PushPlus, ntfy, Bark, SMTP and Webhook. The Telegram channel can enable a two-way bot in one click (`/status`, `/nodes`, `/traffic`, `/containers`, `/alerts`, and `/restart` / `/start` / `/stop` / `/service` with a second confirmation); it is read-only by default and can be restricted to specific `user_id`s.
- **Mobile and PWA experience**: PWA installation, a mobile bottom quick bar and card-style alert views.

> **Note on site building and PHP / WordPress**: Panel focuses on centralized multi-VPS operations, so the website module stays lightweight: it natively supports only **static sites** and **OpenResty / Nginx reverse proxy**, and does not bundle a native PHP-FPM environment. To run **PHP applications such as WordPress**, deploy the built-in **WordPress + MariaDB Docker template** from the App Store in one click and bind a reverse proxy to it. For Node.js / Python / Go / front-end static projects, use "Runtimes & Deploy → Git Deploy".

## One-Click Install

```bash
# Default install (in an interactive terminal you can customize the Web / Hub ports; press Enter to use the defaults 18888 / 19999)
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash

# Customize ports via flags (add -y / --non-interactive to skip interactive prompts)
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash -s -- --web-port 28888 --api-port 29999 -y
```

Customization via environment variables:
- `PANEL_WEB_PORT=18888`, `PANEL_API_PORT=19999`, `PANEL_DATA_DIR=/opt/panel/data`
- `PANEL_NON_INTERACTIVE=1` (skip the interactive port prompts)
- `PANEL_INIT_PASS=...` (when unset, a 128-bit random password is generated and written to `init_admin.txt` with mode `0600`)
- `PANEL_LOCAL_INSTALL=1` (allow installing the local `./panel-server` / `panel-agent` from the current directory)
- `PANEL_SKIP_CHECKSUM=1` (SHA-256 verification is enforced by default; skip it only for self-hosted internal mirrors)
- `PANEL_LOG_LEVEL=info`, `PANEL_LOG_FORMAT=text|json` (structured logging)

### Docker Compose Deployment (optional, no build required)

Official multi-arch images (`linux/amd64` / `linux/arm64`) are published to GHCR and Docker Hub automatically:
- GHCR: `ghcr.io/lqqai/panel:latest`
- Docker Hub: `lqqai/panel:latest`

```bash
docker compose up -d
```

> **Limitations of containerized deployment**: a `panel-server` running in Docker lives in its own network and namespaces by default, so it cannot directly manage the host's `systemd` services, the host firewall (ufw/iptables), physical-disk S.M.A.R.T. data or `/etc/fstab`. To manage host containers, mount `/var/run/docker.sock` as described in the comments of `docker-compose.yml`. For production, deploying as a host service with the one-click script is recommended.

## Update, Uninstall and Rescue Commands

```bash
panel update                 # Verify SHA-256, back up automatically and roll back on failure
panel uninstall              # Full uninstall (add --keep-data to keep your data)
panel info                   # Show version, ports, security entrance and allowlist
panel reset-password [new-password] # Reset the admin password and clear the login blacklist
panel reset-2fa              # Emergency 2FA removal
panel reset-entrance [code]  # Clear or reset the hidden security entrance
panel reset-https            # Reset to a self-signed certificate
```

## Local Development

**Linux / macOS**:
```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build
cd ..
go vet ./... && go test -race -count=1 ./...
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

**Windows (PowerShell 5.1)**:
```powershell
cd frontend; pnpm install --frozen-lockfile; pnpm run lint; pnpm test; pnpm run typecheck; pnpm build
cd ..
go vet ./...; go test -count=1 ./...
$env:PANEL_ALLOW_HTTP="1"; go run ./cmd/panel-server
```

## FAQ

- **Forgot your password, or hit the 24h IP blacklist?** SSH into the server and run `panel reset-password` or `panel reset-blacklist`.
- **Can one Telegram Bot token be shared by several programs?** No. Telegram `getUpdates` conflicts with other polling programs or webhooks (error 409).
- **How do I connect Prometheus / Grafana?** Scrape `GET /api/v1/metrics/prometheus` using an API token that has the `dashboard:read` permission.
- **What if a database upgrade fails?** Before every schema version upgrade, Panel runs a WAL checkpoint and backs up the database to `data/backups/pre-migrate-vN-<ts>.db`. Each migration step runs in its own SQL transaction and is rolled back automatically on failure.

## Documentation Index

- Architecture: [docs/en/ARCHITECTURE.md](docs/en/ARCHITECTURE.md) (English) / [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (中文)
- Release notes: [docs/en/RELEASE_NOTES.md](docs/en/RELEASE_NOTES.md) (English summary) / [CHANGELOG.md](CHANGELOG.md) (authoritative, 中文)
- OpenAPI specification: [docs/openapi.yaml](docs/openapi.yaml)
- Glossary: [docs/GLOSSARY.md](docs/GLOSSARY.md)
- App Store template submission guide: [appstore/README.md](appstore/README.md)
- Contributing guide: [CONTRIBUTING.md](CONTRIBUTING.md)
- Public read-only demo deployment and screen-recording guide: [docs/DEMO.md](docs/DEMO.md)
- Security policy: [SECURITY.md](SECURITY.md)

## Roadmap

- Keep growing the community remote App Store (target: 100+ templates)
- Richer AI-driven diagnostic playbooks and custom inspection templates
- Standalone per-language dictionary packs and key-based lookup for a third language
