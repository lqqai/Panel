[中文](Install-and-Ports) | **English**

# Install and Ports

## Default ports

| Port | Protocol | Purpose | Setting |
|---|---|---|---|
| `18888` | TCP (HTTPS, enforced in production) | Web UI and same-origin API / WebSocket | `--web-port` / `PANEL_WEB_PORT` |
| `19999` | TCP (TLS / WSS) | Agent Hub: registration, heartbeat and RPC channel for remote `panel-agent` | `--api-port` (alias `--hub-port`) / `PANEL_API_PORT` |
| `51820` | UDP | Default WireGuard (`wg0`) listen port, only when you use the mesh feature | mesh settings (default of `wg_networks.listen_port`) |

Notes:
- The two ports must differ and be within `1–65535`. The installer checks whether a port is already used by another process and asks for confirmation in interactive mode.
- Ports are stored in the database settings (`web_port` / `api_port`) and can be overridden by the `PANEL_WEB_PORT` / `PANEL_API_PORT` environment variables. `panel info` shows the effective values.
- Bind addresses can be restricted with `PANEL_WEB_HOST` and `PANEL_API_HOST` (for example to listen on `127.0.0.1` only).

## Installer options

```text
install.sh [options]
  -p, --web-port <port>     Web UI / HTTPS port (default: 18888)
      --api-port <port>     Agent Hub / API port (default: 19999, alias --hub-port)
      --data-dir <dir>      Data directory (default: /opt/panel/data)
  -y, --yes, --non-interactive   Skip interactive prompts
  -h, --help
```

Environment variables:

| Variable | Effect |
|---|---|
| `PANEL_WEB_PORT` / `PANEL_API_PORT` / `PANEL_DATA_DIR` | Same as the options above |
| `PANEL_NON_INTERACTIVE=1` | Skip interactive prompts |
| `PANEL_INIT_PASS` | Initial admin password; generated into `init_admin.txt` when unset |
| `PANEL_LOCAL_INSTALL=1` | Install the local `./panel-server` / `panel-agent` binaries from the current directory |
| `PANEL_SKIP_CHECKSUM=1` | Skip SHA-256 verification (enforced by default; only for self-hosted internal mirrors) |
| `PANEL_RELEASE_URL` / `PANEL_GITHUB_REPO` | Custom download source / repository (default `lqqai/Panel`) |
| `PANEL_LOG_LEVEL`, `PANEL_LOG_FORMAT=text\|json` | Structured logging level and format |

## File layout after install

| Path | Description |
|---|---|
| `/opt/panel/panel-server` | Master binary |
| `/opt/panel/panel-agent-linux-{amd64,arm64}`, `/opt/panel/panel-agent` | Agent binaries (served to nodes for install / upgrade) and a symlink for the host architecture |
| `/opt/panel/update.sh`, `/opt/panel/uninstall.sh` | Update / uninstall scripts |
| `/usr/local/bin/panel` | Symlink to `panel-server`; also the [rescue CLI](CLI-Rescue.en) |
| `/opt/panel/data` (configurable) | Data directory: `panel.db` (SQLite), `master.key` (vault master key, `0600`), `init_admin.txt`, `backups/`, `panel-tls.crt/.key`, `panel-acme.crt/.key` |
| `/etc/systemd/system/panel-server.service` | systemd unit `panel-server`, `Restart=always` |

Handy commands:

```bash
systemctl status panel-server
journalctl -u panel-server -f
curl -k https://127.0.0.1:18888/api/v1/health   # health check
```

## Docker Compose deployment

The repository ships a `docker-compose.yml` that pulls the official multi-arch image (`linux/amd64`, `linux/arm64`) by default:

```bash
docker compose up -d
```

- Image: `ghcr.io/lqqai/panel:latest`; the Docker Hub mirror `lqqai/panel:latest` also works.
- Published ports `18888` and `19999`; volume `./data:/opt/panel/data`; environment `PANEL_DATA_DIR`, `PANEL_WEB_PORT`, `PANEL_API_PORT`, optionally `PANEL_INIT_PASS` and `PANEL_ALLOW_HTTP`.
- To let the containerized master manage containers on the host, mount `/var/run/docker.sock` as described in the compose file comments.
- **Limitations**: `panel-server` inside a container lives in its own network and namespaces, so it cannot directly manage host `systemd` services, the host firewall (ufw / iptables), physical-disk S.M.A.R.T. or `/etc/fstab`. For production, prefer the install script and run Panel as a host service.
- Rescue commands inside the container: `docker exec -it panel-server panel info` (see `container_name` in the compose file).

## Updating

```bash
panel update                     # update from GitHub Releases (SHA-256 verified)
panel update --repo owner/repo   # use a different repository
panel update --url <binary or .gz URL>
panel update --file <local file>
```

What `update.sh` does: it runs a WAL checkpoint on `panel.db` and backs it up to `<data dir>/backups/pre-update-<timestamp>.db` (the latest 10 are kept), keeps the old binary as `.bak`, and automatically rolls back both the binary and the database if the new version fails to start. Additional flags: `--target <server|agent>`, `--agent`, `--service <name>`, `--skip-checksum`. The same upgrade can be done from the UI (Settings and the update banner); the master checks for new releases every 30 minutes.

Database schema upgrades are transactional: a backup is written to `backups/pre-migrate-vN-<timestamp>.db` first, and a failure rolls back.

## Uninstalling

```bash
panel uninstall                # asks for confirmation, type yes
panel uninstall --yes          # no prompt
panel uninstall --keep-data    # keep data, remove programs only
```

Uninstall stops and removes the `panel-server`, `panel-agent`, `panel-iperf3` and `panel-acme-renew` systemd units plus any `panel-tunnel-*` units, cleans up the `panel_fw` nftables table and `/usr/local/bin/panel`. **Docker containers and website configurations are left untouched.**

---

**Sources**: `scripts/install.sh` (options, environment variables, layout, systemd unit), `scripts/update.sh` (flags, `pre-update-*.db`, `.bak` rollback), `scripts/uninstall.sh` (removed units and files), `cmd/panel-server/main.go` (port resolution, `PANEL_WEB_HOST` / `PANEL_API_HOST`, `panel update|uninstall`), `docker-compose.yml`, `Dockerfile` (`ENV`, `EXPOSE`, `/usr/local/bin/panel` symlink), `internal/store/store.go` (`panel.db`, `pre-migrate-vN`), `README.md`, `docs/ARCHITECTURE.md` (WireGuard default port), `CHANGELOG.md` (v1.0.8 automatic update checks).
