[中文](Home) | **English**

# Panel Wiki

Panel is a **centralized operations panel for people who run several VPSes**. It ships as a single Go binary (`CGO_ENABLED=0`) with an embedded React 19 + HeroUI v3 front end and light / charcoal-dark themes. One master (`panel-server`) plus any number of lightweight nodes (`panel-agent`) lets you manage containers, websites and certificates, databases, files, backups, alerts and notifications from one UI.

> This Wiki documents what is **actually implemented in the repository**. Each page ends with a "Sources" line pointing at the code or docs it is based on. If the Wiki and the [CHANGELOG](https://github.com/lqqai/Panel/blob/main/CHANGELOG.md) or the source disagree, the latter wins.

## Where to start

| I want to… | Go to |
|---|---|
| Install and log in within minutes | [Quick Start](Quick-Start.en) |
| Change ports, deploy with Docker, update or uninstall | [Install and Ports](Install-and-Ports.en) |
| Add more VPSes to the same panel | [Multi-Node Agent](Multi-Node-Agent.en) |
| Install Nextcloud, Gitea, WordPress and more in one click | [App Store](App-Store.en) |
| Host sites and get HTTPS certificates | [Websites and Certificates](Websites-and-Certs.en) |
| Manage containers and edit Compose files | [Containers and Compose](Containers-and-Compose.en) |
| Set up off-site backups and full migration | [Backup and Restore](Backup-and-Restore.en) |
| Configure alerts and push channels | [Alerts and Notifications](Alerts-and-Notifications.en) |
| Harden the panel (2FA, secret entrance, RBAC) | [Security Hardening](Security-Hardening.en) |
| Recover from a lost password, banned IP or lost 2FA | [CLI Rescue Commands](CLI-Rescue.en) |
| Fix a problem | [Troubleshooting](Troubleshooting.en) · [FAQ](FAQ.en) |
| Contribute code | [Development and Contributing](Development-and-Contributing.en) |
| See what is under development | [Roadmap and New Features](Roadmap-and-New-Features.en) |

## Capabilities at a glance

- **Multi-node operations**: a master plus agents that connect outbound over WSS, so nodes do not need to expose any panel business port. Node asset tracking (vendor, expiry, billing, traffic quota) and a cross-node summary view.
- **Containers and Compose**: switch losslessly between the form and `docker-compose.yml`, image update detection with one-click upgrade / rollback, and auto-discovery of existing Compose projects on the host.
- **App Store**: 32 built-in templates, remote index sync, and import from CasaOS / 1Panel / Compose.
- **Websites and certificates**: static sites and OpenResty / Nginx reverse proxies, automatic ACME issuance and renewal, 7 DNS providers.
- **Backup and migration**: Local / S3 / WebDAV / SFTP targets with optional AES-256-GCM encryption, plus passphrase-encrypted full-migration bundles.
- **Alerts and notifications**: 10 push channels; Telegram supports a two-way bot.
- **Security baseline**: Argon2id, TOTP 2FA, a secret entrance path, IP bans after failed logins, custom role permissions (RBAC), and audit logs.

> About PHP / WordPress: the website module is intentionally lightweight. It natively supports **static sites** and **OpenResty / Nginx reverse proxies** only, with no built-in PHP-FPM. To run WordPress, use the WordPress + MariaDB template from the App Store.

## Live demo

The repository README links to a read-only demo environment (`PANEL_DEMO_MODE=1`, which blocks all write operations, the interactive terminal and the file browser). The address and read-only account are listed in the [README](https://github.com/lqqai/Panel#readme).

---

**Sources**: `README.md`, `docs/ARCHITECTURE.md`, `CHANGELOG.md`, `appstore/index.json` (32 templates).
