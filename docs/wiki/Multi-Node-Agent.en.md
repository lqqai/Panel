[中文](Multi-Node-Agent) | **English**

# Multi-Node Agent

Panel uses a "master + lightweight agent" architecture: each managed node runs `panel-agent`, which **dials out** to the master's Agent Hub (`:19999` by default, TLS / WSS). Managed nodes therefore do not have to expose any panel business port to the internet, and machines behind NAT or an intranet can be connected as well.

```text
Browser ──HTTPS──> master panel-server (:18888)
                      │ X-Node-ID: local  → executed in-process
                      │ X-Node-ID: <node> → relayed through the Agent Hub
                      ▼
           Agent Hub (:19999, wss://…/ws/agent)  <── outbound WSS ──  panel-agent (each VPS)
```

## Connecting a new node

1. On the master UI's **Nodes** page, add a node. The panel creates a pending node and generates a **one-time enrollment token** and a **one-line install command** (backed by `POST /api/v1/nodes`).
2. Run that command as root on the target VPS. It fetches a script generated on the fly by the master: `GET /api/v1/agent/install.sh?token=…&node_id=…`, with an optional `web_port` parameter (the agent's own Web UI port; `0` / `off` disables it).
3. The script will:
   - detect the architecture (`amd64` / `arm64`) and download the agent from `GET /api/v1/agent/binary` (with the `X-Enroll-Token` header), verifying SHA-256 when the master can provide one;
   - for self-signed certificates or direct-IP access, pin the master certificate via SPKI public-key pinning and pass the `--tls-sha256` fingerprint to the agent;
   - write `/etc/panel-agent/env` (`PANEL_ENROLL_TOKEN`, `PANEL_WEB_PORT`, mode `0600`) and `/etc/systemd/system/panel-agent.service`, then enable and restart `panel-agent`;
   - open the agent's Web port in `ufw` / `firewalld` when either is active.
4. After a few seconds the node shows up as online on the Nodes page.

The generated systemd unit starts the agent like this:

```text
/opt/panel/panel-agent --master wss://<master>:19999/ws/agent --node-id <node-id> --data /opt/panel/agent-data [--tls-sha256 <fingerprint>]
```

> The master address in the script comes from the `Host` you used to open the panel. With a domain plus an ACME certificate no `--tls-sha256` is added; with an IP address or a self-signed certificate the certificate fingerprint is pinned. Open the panel through the address you want agents to use long-term before copying the install command.

## Agent command-line options

| Flag | Environment variable | Description |
|---|---|---|
| `--master` | `PANEL_MASTER_URL` | Master WebSocket URL, e.g. `wss://198.51.100.10:19999/ws/agent` |
| `--token` | `PANEL_ENROLL_TOKEN` | Node enrollment token |
| `--node-id` | `PANEL_NODE_ID` | Assigned node ID |
| `--data` | — | Agent state directory (`/opt/panel/agent-data` for root) |
| `--web-port` | `PANEL_WEB_PORT` | Standalone agent Web UI port (default `18888`; `0` or `off` disables it) |
| `--tls-sha256` | `PANEL_TLS_SHA256` | Pinned SHA-256 of the master's TLS leaf certificate |
| `--version` | — | Print the version and exit |

A lite agent (build tag `agent_lite`, no front end, smaller binary) is published in releases as `panel-agent-lite-linux-<arch>` for "managed-only" scenarios.

## Managing nodes

- **Asset data**: record vendor, group, expiry, billing cycle, renewal price, currency, monthly traffic quota with reset day, and notes per node. An empty or `0` quota means unlimited (`∞`). Expiry and traffic quota (80% / 95%) trigger reminders; see [Alerts and Notifications](Alerts-and-Notifications.en).
- **Cross-node summary**: one screen with containers, websites, certificates and alerts of all online nodes.
- **Upgrading agents**: the master compares each node's `Commit SHA` and flags outdated nodes. Upgrade a single node or use "upgrade outdated only" (`POST /api/v1/nodes/upgrade-all`, supporting `only_outdated` / `node_ids`). Agent upgrades run a `--version` pre-check and a watchdog: if the new version fails to start, `ExecStopPost` swaps `panel-agent.bak` back.
- **Batch operations**: run commands per group (`POST /api/v1/nodes/batch-exec`), distribute files (`batch-file`) and Compose files.
- **Token rotation / removal**: `POST /api/v1/nodes/{id}/rotate-token` rotates the enrollment token; deleting a node requires the `X-Confirm-Action: true` confirmation.
- **Built-in Web UI**: by default each agent also serves its own Web UI on `:18888`, synchronized with the master's admin account and secret entrance; disable it with `--web-port 0` if you do not need it.
- **WireGuard mesh**: optional kernel WireGuard (`wg0`) auto-mesh, default subnet `10.66.0.0/24` and UDP `51820`. Public nodes connect peer-to-peer; NAT nodes relay through the master (`PersistentKeepalive=25`). When a port-forward target is another node's `wg0` address, traffic automatically uses the encrypted tunnel.

## Common problems

- A node stays offline: run `journalctl -u panel-agent -f` on the node, then make sure the master's `19999/tcp` is reachable from it and allowed by the cloud security group. More in [Troubleshooting](Troubleshooting.en).
- Nodes drop after changing the master's certificate or domain: see "Agent cannot connect" in Troubleshooting.

---

**Sources**: `internal/server/api/handlers_nodes.go` (script generated by `handleAgentInstallScript`: paths, `env` file, systemd unit, `--tls-sha256`, `ExecStopPost` rollback), `internal/server/api/server_routes.go` (`/ws/agent`, `/api/v1/agent/install.sh`, `/api/v1/agent/binary`, `/api/v1/nodes/*`), `cmd/panel-agent/main.go` (flags and environment variables), `.github/workflows/release.yml` (`panel-agent-lite-linux-*`), `docs/ARCHITECTURE.md` (topology, WireGuard, `X-Node-ID`), `CHANGELOG.md` (v1.0.0 node assets / `only_outdated`, v1.0.2 Hub certificate logic).
