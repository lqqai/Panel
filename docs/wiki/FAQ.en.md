[中文](FAQ) | **English**

# FAQ

## Installation and usage

**Which systems does Panel support?**
The production installer supports Linux on `amd64` and `arm64` and needs root and `systemd`. Windows / macOS are for local development only; see [Development and Contributing](Development-and-Contributing.en).

**Do I need to install Docker, Nginx or a database first?**
No. Panel pre-installs none of them. When you need one, pick an engine and version in the panel and install it with one click, or adopt an existing instance.

**What are the default ports, and can I change them?**
Web UI `18888`, Agent Hub `19999`. Change them at install time with `--web-port` / `--api-port` (or the matching environment variables); on an installed machine re-run the installer with the new ports. Note that the systemd unit of an enrolled agent contains the `--master` address from install time, so after changing the Hub port the agents must be re-enrolled with the new address. See [Install and Ports](Install-and-Ports.en).

**Can I run it behind a reverse proxy over plain HTTP?**
Production Linux enforces HTTPS by default. Only inside a trusted reverse-proxy environment can you allow plain HTTP with `PANEL_ALLOW_HTTP=1` (see the `docker-compose.yml` comments).

**Can it run PHP / WordPress?**
Panel has no built-in PHP-FPM. Use the WordPress + MariaDB template from the App Store and bind a reverse proxy; see [App Store](App-Store.en).

**Is there an English UI?**
Yes. The UI switches between Chinese and English, and supports PWA installation and a mobile bottom quick bar.

**Which model does the AI assistant use by default?**
A Cloudflare Workers AI free source is preconfigured (default model `@cf/openai/gpt-oss-20b`), and you can add any OpenAI-compatible endpoint in Settings. The environment variables `PANEL_CF_ACCOUNT_ID` / `PANEL_CF_API_TOKEN` preload Cloudflare credentials. "Auto read-only" is on by default: purely read-only diagnostic commands run automatically and feed their output back (up to 5 steps), while modifying or dangerous commands need your approval and are audited.

## Login and security

**Forgot the password, or hit the 24-hour IP blacklist?**
SSH into the server and run `panel reset-password` (or just unban with `panel reset-blacklist`). See [CLI Rescue Commands](CLI-Rescue.en).

**Lost the 2FA device?**
Use a recovery code if you have one; otherwise run `panel reset-2fa` on the server.

**Forgot the secret entrance?**
`panel info` prints it; `panel reset-entrance` clears or changes it.

**How can a friend only view or manage one of my machines / containers?**
Create a custom role and grant access per node or even per single container; see [Security Hardening](Security-Hardening.en).

## Operations

**Can one Telegram bot token be shared by several programs?**
No. Telegram's `getUpdates` conflicts with other polling programs or webhooks and returns 409. See [Alerts and Notifications](Alerts-and-Notifications.en).

**How do I hook up Prometheus / Grafana?**
Scrape `GET /api/v1/metrics/prometheus` with an API token that has the `dashboard:read` permission.

**What if a database upgrade fails?**
Before every schema upgrade Panel runs a WAL checkpoint and backs up to `<data dir>/backups/pre-migrate-vN-<ts>.db`; each migration step runs in its own SQL transaction and rolls back on failure. See [Troubleshooting](Troubleshooting.en).

**What happens if an update fails?**
`panel update` verifies SHA-256, backs up the database and the old binary first, and rolls back automatically if the new version cannot start. See [Install and Ports](Install-and-Ports.en).

**Why can a Docker-deployed panel not manage the host firewall / systemd?**
`panel-server` inside the container has its own network and namespaces. For production, deploy with the install script as a host service; to manage host containers, mount `/var/run/docker.sock`.

**What does `∞` mean for node traffic?**
When no monthly traffic quota is configured (empty or `0`) the quota is unlimited and shown as `∞`.

## Other

**How do I report a security issue?**
Report it privately through the repository's GitHub Security Advisories; see [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md).

**How do I contribute an app template or code?**
See "Contributing a template" in [App Store](App-Store.en) and [Development and Contributing](Development-and-Contributing.en).

---

**Sources**: `README.md` (FAQ, one-line install, AI assistant, Docker limitations), `CHANGELOG.md` (v1.0.0 unlimited traffic quota, Cloudflare Workers AI, PWA; v1.0.2 AI auto read-only), `scripts/install.sh`, `internal/server/api/handlers_nodes.go` (`--master` in the agent unit), `cmd/panel-server/main.go` (`PANEL_ALLOW_HTTP`, rescue commands), `docker-compose.yml`, `SECURITY.md`, `internal/store/store.go` (`pre-migrate`).
