[中文](Quick-Start) | **English**

# Quick Start

This page walks you through installing the Panel master on a fresh Linux server and logging in for the first time.

## Prerequisites

- Linux on `amd64` or `arm64` (the installer exits on any other architecture).
- Run the installer as **root** (it checks `EUID`); the host uses `systemd`.
- Access to GitHub Releases (by default the script downloads from `https://github.com/lqqai/Panel/releases/latest/download` and verifies SHA-256).
- No need to pre-install Docker, Nginx or a database — those are installed on demand from within the panel.

## 1. One-line install

```bash
# Default install: on an interactive terminal you are asked for the Web / Hub ports; press Enter for 18888 / 19999
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash

# Non-interactive with custom ports
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash -s -- --web-port 28888 --api-port 29999 -y
```

The installer downloads and verifies `panel-server` and `panel-agent`, writes and starts `/etc/systemd/system/panel-server.service`, creates the `/usr/local/bin/panel` command, and opens both ports in `ufw` or `firewalld` when either is active. See [Install and Ports](Install-and-Ports.en) for all options.

## 2. Find the login URL and initial password

At the end of the run the installer prints something like this (the actual output is authoritative):

```text
 PANEL installed successfully
 URL      : https://<server IP>:18888<secret entrance path>
 Hub Port : 19999
```

- Initial admin password: if `PANEL_INIT_PASS` is not set, a random 128-bit password is generated and written to `init_admin.txt` in the data directory (mode `0600`, `/opt/panel/data/init_admin.txt` by default). The installer prints that file when it finishes.
- Forgot it? Run `panel info` at any time to see the version, ports and secret entrance. For a lost password see [CLI Rescue Commands](CLI-Rescue.en).

## 3. First login

1. Open the URL in a browser. On production Linux the panel **enforces HTTPS** and starts with a self-signed certificate, so the browser warns that it is not trusted — that is expected. You can attach a domain certificate to the panel later in Settings.
2. Log in as `admin` with the initial password and change it right away.
3. If your cloud provider has a security group or external firewall, allow `18888/tcp` (Web UI). To connect remote nodes, also allow `19999/tcp` (Agent Hub).

## 4. Recommended first settings

| Step | Notes | See |
|---|---|---|
| Enable 2FA | TOTP plus one-time recovery codes | [Security Hardening](Security-Hardening.en) |
| Set a secret entrance | Requests without the entrance cookie get an empty 404 | [Security Hardening](Security-Hardening.en) |
| Configure a backup target | Local / S3 / WebDAV / SFTP | [Backup and Restore](Backup-and-Restore.en) |
| Add a notification channel | So alerts actually reach you | [Alerts and Notifications](Alerts-and-Notifications.en) |
| Connect a second server | One-line agent install | [Multi-Node Agent](Multi-Node-Agent.en) |

## Beginner mode vs. Geek mode

The UI starts in **beginner mode**: it focuses on websites, containers, databases and tools, and hides obscure metrics such as Load and Swap. Switch to **geek mode** from the top bar to get full monitoring charts, the process table and advanced multi-node tools. The left menu can be reordered and shown / hidden separately for each mode.

## Running locally for development (optional)

On non-Linux systems, or when `PANEL_ALLOW_HTTP=1` is set, the panel runs over plain HTTP to ease development:

```bash
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

See [Development and Contributing](Development-and-Contributing.en).

---

**Sources**: `README.md` (one-line install, environment variables), `scripts/install.sh` (root/arch checks, systemd unit, `/usr/local/bin/panel`, firewall rules, final URL and `init_admin.txt` output), `cmd/panel-server/main.go` (`isLocalDev` / `useHTTPS` logic, `panel info`), `docs/ARCHITECTURE.md` (initial password, secret entrance), `CHANGELOG.md` (v1.0.2 beginner / geek modes).
