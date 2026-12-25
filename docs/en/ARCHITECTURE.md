[中文](../ARCHITECTURE.md) | **English**

# Panel Architecture, Database Schema and API Specification

> **About this translation**: this is a condensed English edition of the Chinese [docs/ARCHITECTURE.md](../ARCHITECTURE.md), which remains the authoritative document. Section numbers and headings are kept identical so the two files can be cross-referenced. Code, paths, SQL and API routes are kept verbatim. Some figures (table count, number of sidebar items) describe the original design baseline; since v1.0.9 the sidebar has been consolidated into 11 items (see `frontend/src/lib/navMeta.ts` and the [Glossary](../GLOSSARY.md)).

> **Positioning**: a minimal, noise-free, single-binary, high-performance operations panel.  
> **Tech stack**: front end `React 19 + TypeScript + Vite + Tailwind CSS v4 + HeroUI v3` (default `:18888`) ｜ back end `Go 1.26 + modernc.org/sqlite (CGO_ENABLED=0)` (default `:19999`).  
> **Locked core decisions**: minimal interaction (white first, black second); a master + lightweight Go Agent multi-node architecture (independent WebUI, plus a pure managed lightweight mode via `--web-port=0` / `-tags agent_lite`); native in-kernel WireGuard auto-meshing (`wg0`); minimal port forwarding (reusing the `wg0` private network); a security credential vault (P0), a closed-loop firewall (P0), off-site backup targets (P1), 10 notification channels + a two-way Telegram Bot (P1), and Prometheus metrics export.

---

## 1. Design Principles and Engineering Topology

### 1.1 Minimal Monochrome Interaction Guidelines

- **Color system (strict monochrome)**:
  - **Light / pure white (default)**: canvas `#ffffff`, card `#fafafa`, border `#e4e4e7`, primary text `#09090b`, secondary text `#71717a`.
  - **Dark / pure black (secondary toggle)**: canvas `#09090b`, card `#111113`, border `#27272a`, primary text `#fafafa`, secondary text `#a1a1aa`.
  - No decorative gradients, glassmorphism, marketing copy or redundant subtitles; pages are built from high-density data tables, live metric cards and single-step modals.
- **Status and typography rules**:
  - Only three minimal status symbols: a solid dot `●` (running / online / healthy), a hollow dot `○` (stopped / offline / disabled) and a high-contrast outlined badge `[!]` (error / alert / pending renewal).
  - IPs, ports, PIDs, container IDs, SHA-256 values, byte rates, timestamps and Cron expressions must use a monospace font (`JetBrains Mono` / `ui-monospace`) with `tabular-nums` alignment.
- **Global frame**:
  - **Top bar (`48px`)**: global node switcher `[● Node ▾]`, `Ctrl+K` command palette, active background-task indicator, light/dark theme switch, account/session menu.
  - **Sidebar**: expanded (`200px`) or icon-only collapsed (`48px`); 4 groups with 18 top-level entries in the original design (Overview 2, Core Services 5, Host Ops 6, Security & Admin 5).

### 1.2 Ports, Runtime Shapes and the Global Network Region

| Environment | Port plan | Communication and hosting |
| :--- | :--- | :--- |
| **Local development** | Front end `:18888` / back end `:19999` | The Vite dev server listens on `:18888` and proxies `/api`, `/ws` and `/entrance` to `127.0.0.1:19999` |
| **Production single binary** | Web `:18888` / control plane `:19999` | `frontend/dist` is compiled into `panel-server` via `go:embed`; `:18888` serves the UI and same-origin API/WS (protected by the security entrance), while `:19999` is dedicated to the remote `panel-agent` TLS/WSS (optional SHA-256 fingerprint pinning) registration and heartbeat channel. The `panel-server` symlink `/usr/local/bin/panel` doubles as the rescue CLI (`info` / `reset-password` / `reset-2fa` / `reset-whitelist` / `reset-https`) |

- **Global network region policy (`settings.network_region`, default `global`)**: switch between **overseas `global` (default)** and **China mainland `cn`** in one click; it drives the upstream sources used for installation and package management across the system (a single node can override it through `nodes.region_mode` with `inherit | global | cn`):

| Component | Overseas `global` (official direct, default) | China mainland `cn` (mirror acceleration) |
| :--- | :--- | :--- |
| **System repos / Docker install** | `deb.debian.org` / `get.docker.com` | Aliyun / Tsinghua TUNA / `get.docker.com --mirror Aliyun` |
| **Docker Registry** | Docker Hub direct (`registry-1.docker.io`) | Domestic `registry-mirrors` written to `daemon.json` automatically |
| **Node.js & npm** | `nodejs.org/dist` + `registry.npmjs.org` | `npmmirror.com/mirrors/node` + `registry.npmmirror.com` |
| **Python (`uv`) & PyPI** | GitHub Releases + `pypi.org/simple` | Domestic reverse-proxy mirror + `pypi.tuna.tsinghua.edu.cn/simple` |
| **Go & GOPROXY** | `go.dev/dl` + `proxy.golang.org,direct` | `golang.google.cn/dl` + `goproxy.cn,direct` |

### 1.3 Single Go Module Repository Layout

```text
Panel/
├── go.mod                          # Single Go module (Go 1.26), zero CGO (CGO_ENABLED=0)
├── Makefile / Dockerfile / docker-compose.yml / SECURITY.md
├── cmd/
│   ├── panel-server/               # Master entry point (embeds front end + built-in local agentcore)
│   └── panel-agent/                # Managed-node binary (standalone WebUI :18888 by default; --web-port=0 / -tags agent_lite disables the front end)
├── internal/
│   ├── auth/                       # Security entrance, Argon2id, sessions, TOTP 2FA, brute-force lockout, RBAC, API token scopes
│   ├── store/                      # Pure-Go SQLite connection, WAL init, 41-table schema and incremental migrations
│   ├── vault/                      # Master Key management, AES-256-GCM encrypt/decrypt, TLS hot reload, offline SVG QR codes
│   ├── version/                    # Version and build metadata injection
│   ├── embedfs/                    # go:embed frontend/dist (embedfs_lite.go supports the agent_lite build tag)
│   ├── provider/                   # Cross-platform OS abstraction (provider_linux.go / provider_windows.go / mock.go)
│   ├── server/
│   │   ├── api/                    # Sub-domain HTTP/WS routes, node gateway and tgbot glue (handlers_*.go)
│   │   ├── nodehub/                # Agent WSS session pool, http_stream proxy, event upload (agent_event), heartbeat scheduling
│   │   ├── proxyhttp/              # Outbound proxy pool + SafeClient/SafeDialContext against DNS rebinding and cloud-metadata SSRF
│   │   ├── acme/                   # x/crypto/acme issuance/renewal (incl. remote HTTP-01) + 7 DNS providers
│   │   ├── storage/                # Local / S3 / pure-Go SFTP v3 / WebDAV + AES-256-GCM chunked encryption
│   │   ├── alerts/                 # Host / remote-node / container-crash / certificate-expiry alert engine (persists alert_events)
│   │   ├── monitors/               # HTTP/TCP/Ping multi-node uptime probe engine and history
│   │   ├── ddns/                   # Dynamic DNS update scheduler (reuses the 7 DNS providers)
│   │   ├── notify/                 # 10 push channels (TG/Bark/Email/Webhook/WeCom/DingTalk/Feishu/ServerChan/PushPlus/ntfy)
│   │   ├── tgbot/                  # Two-way Telegram Bot operations engine
│   │   ├── cve/                    # Go BuildInfo + host package managers (apt/dnf/yum/apk) OSV.dev CVE scan and fix
│   │   ├── ai/                     # OpenAI-compatible SSE streaming proxy
│   │   ├── tasks/                  # Cancellable async task manager (Unix process-group SIGKILL)
│   │   └── catalog/                # Upstream version catalog cache
│   └── agentcore/                  # Execution core shared by the master and remote Agents (metrics/docker/website/dbclient/runtime/files/forward/wireguard/process/disk/ssh/sshguard/hostsys/traffic/tools/cron)
├── frontend/                       # React 19 + TypeScript + Vite + Tailwind CSS v4 + HeroUI v3
│   └── src/
│       ├── views/                  # 18 route views
│       └── components/             # Shared components and sub-domain modules (websites/containers/settings/network/tools)
├── scripts/                        # install.sh / update.sh / uninstall.sh (SHA-256 + SPKI pinning)
└── docs/
    ├── ARCHITECTURE.md             # This architecture specification
    └── assets/                     # Light/dark vector previews (preview-light.svg / preview-dark.svg)
```

---

## 2. Core Architecture and Network Paths

### 2.1 Master + Lightweight Go Agent Multi-Node Architecture

Every node operation goes through the `agentcore` execution abstraction. When the request header `X-Node-ID` is `local` (or omitted), the master calls the local `agentcore` in-process. When `X-Node-ID` is a remote node ID, the master uses `NodeHub` to multiplex concurrent RPCs, terminal PTY streams and chunked `http_stream` / `ws_proxy` requests over the **outbound TLS/WSS WebSocket (self-signed certificate SHA-256 fingerprint pinning and `enroll_token` / rotating `agent.secret` authentication supported)** that the node has already established. This traverses NAT and internal firewalls transparently, so no panel service port needs to be opened on the managed host (a later release may evolve this into a dedicated `mTLS + yamux` multiplexed transport).

```mermaid
flowchart LR
    UI["Browser UI (:18888)"] -->|"HTTPS / WSS + X-Node-ID"| GW["Master Gateway (panel-server)"]
    GW -->|"Auth / Vault / SQLite"| DB["SQLite WAL + AES-256-GCM Vault"]
    GW -->|"X-Node-ID = local"| LocalCore["In-Process agentcore"]
    GW -->|"X-Node-ID = node_x"| Hub["NodeHub (:19999 /ws/agent)"]
    Agent1["panel-agent A (NAT Ready)"] -->|"Outbound WSS/TLS WebSocket + http_stream"| Hub
    Agent2["panel-agent B (NAT Ready)"] -->|"Outbound WSS/TLS WebSocket + http_stream"| Hub
    Agent1 -->|"Executes RPC / PTY / File / Docker"| OS1["Remote Host A"]
    Agent2 -->|"Executes RPC / PTY / File / Docker"| OS2["Remote Host B"]
```

### 2.2 Minimal Port Forwarding (Reusing the `wg0` Kernel-Encrypted Private Network)

Port forwarding is bound to the currently selected node and needs only a **listen port + protocol + target `IP:port`**. Targeting `127.0.0.1` or an address in the same subnet is a direct forward; targeting another node's `wg0` private address (e.g. `10.66.0.2:443`) automatically travels across nodes through the kernel WireGuard tunnel, with no separate application-layer tunnel engine to maintain.

```mermaid
flowchart LR
    Client["Client"] -->|"TCP / UDP :listen_port"| NodeA["Node A (panel-agent forwarder)"]
    NodeA -->|"Target = 127.0.0.1:port"| LocalSvc["Local Service"]
    NodeA -->|"Target = 10.66.0.2:port (via wg0)"| NodeB["Node B (10.66.0.2) Service"]
```

### 2.3 Native In-Kernel WireGuard Auto-Mesh Architecture (`wg0`)

Panel uses native Linux kernel WireGuard (driven by Go `wgctrl` and Netlink, no extra daemon, near-zero memory overhead). The master acts as the control plane and assigns virtual private IPs (e.g. `10.66.0.0/24`) plus peer public keys and endpoints:
- **Full-mesh between public nodes**: nodes with public IPs connect peer-to-peer automatically (`UDP :51820`); cross-node Nginx reverse proxying, database interconnects and forwarding all travel over the encrypted `wg0`.
- **Relay for NAT nodes**: nodes without public IPs are configured with `PersistentKeepalive=25` and connect to the master Hub (with `net.ipv4.ip_forward=1`), giving the whole cluster transparent reachability.
- **Admin client access**: one click generates a standard `.conf` file and QR code, so Windows / macOS / phone clients using the official WireGuard app can reach all private cluster services.

```mermaid
flowchart LR
    M["Master Hub 10.66.0.1 (198.51.100.10:51820)"] <-->|"Full-Mesh UDP P2P"| A1["Edge Node 10.66.0.2 (203.0.113.20:51820)"]
    NAT["NAT Node 10.66.0.3 (Behind NAT)"] -->|"Keepalive 25s -> Hub Relay"| M
    Client["Admin Client 10.66.0.201 (.conf / QR)"] -->|"WireGuard Client"| M
    M -.->|"wgctrl Netlink Sync"| OS_M["Private Services (10.66.0.x:5432 / :6379)"]
```

---

## 3. Security Model and Cross-Platform Abstraction

### 3.1 AES-256-GCM Credential Vault

- **Master Key**: a 32-byte random key generated on first start and persisted as `master.key` (in production `DATA_DIR/master.key` with mode `0600`); it can also be injected through the `PANEL_MASTER_KEY` environment variable.
- **Initial password**: when `PANEL_INIT_PASS` is not set, a 128-bit random password is generated and written to `DATA_DIR/init_admin.txt` (`0600`); the plaintext is never printed to logs or startup output.
- **Ciphertext format**: `enc:v1:<base64(12B_nonce || ciphertext || 16B_tag)>`.
- **Encrypted scope**: TOTP secrets, DNS API keys/secrets, ACME account private keys, TLS certificate private keys, SSH private keys and passwords, database passwords, S3/SFTP/WebDAV credentials, alert-channel tokens, node-certificate CA private keys and Compose environment variables are all encrypted through the Vault before being written to disk. API responses always mask them as `••••••••` or return only a "changed" status.

### 3.2 Authentication, Sessions and Guardrails for High-Risk Operations

1. **Hidden security entrance (Secret Entrance)**: configurable as `/entrance/:code`. Requests without a valid entrance cookie that are not legitimate API/Agent routes get an empty `404` (no redirect page, no Server-header fingerprint).
2. **Password and brute-force protection**: panel login passwords are stored with `Argon2id`. The login endpoint counts failures in a sliding window per `IP + username`; 5 consecutive failures lock the account for 15 minutes, write a `security` audit record and trigger a notification.
3. **Two-factor authentication and revocable sessions**: after a successful password check, if 2FA is on, a one-time `mfa_ticket` valid for 3 minutes and bound to the source IP is issued. A 6-digit TOTP code (with `totp_last_step` replay protection) or a one-time recovery code completes the login; the settings page shows a backend-generated offline SVG QR code (`qr_matrix`). A server-side `sessions` record is created and an `HttpOnly + SameSite=Strict` session cookie (or Bearer token) is issued; online devices can be listed and revoked one by one.
4. **High-risk operations and anti-lockout protection**:
   - Deleting a database/business DB, deleting a site, removing a container/Compose stack, force-killing a system process, emptying the trash, rotating a node token and upgrading all nodes enforce the request header `X-Confirm-Action: true`.
   - **Multi-node and streaming**: the Hub supports chunked `http_stream` proxying; S3 / WebDAV / pure-Go SFTP v3 off-site backups support optional AES-256-GCM chunked encryption; log queries are paginated and async tasks can be cancelled in real time.
   - **SSH anti-lockout check**: before password login is disabled, the target host's current user `~/.ssh/authorized_keys` must contain at least one valid public key; when the `sshd` port changes, the firewall module is probed automatically and the new port is flagged or opened.
   - **Config snapshot rollback and 15s firewall auto-revert**: edits to Nginx, sshd and similar configs keep the latest 5 snapshots for one-click rollback; `nftables`/`ufw` rule changes automatically revert to the old rules if the front end does not confirm within 15 seconds.
   - **Origin-scan protection for websites**: an optional default catch-all block (HTTP `return 444` + `ssl_reject_handshake on`) prevents scanning the public IP from leaking real domain certificates.
   - **File trash**: deletions are renamed into the node's hidden `.panel_trash` directory and registered in the `file_trash` table, with one-click restore or permanent purge.
   - **Zero pre-installed dependencies**: Panel does not pre-install Docker, Nginx/OpenResty, PostgreSQL, MySQL or Redis; when needed you pick the engine and version for one-click install, or adopt an existing instance.

### 3.3 Linux (Production) and Windows (Local Development) Abstraction Matrix

`internal/provider` hides OS differences behind platform interfaces (build tags `linux` / `windows`) so the full front end and back end can be developed and debugged on a Windows machine.

| Capability | Linux production (`provider_linux.go`) | Windows local development (`provider_windows.go`) |
| :--- | :--- | :--- |
| **Metrics** | `gopsutil` + `/proc/stat` / `/proc/loadavg` / `/proc/net/dev` | Real Windows metrics via `gopsutil` (Load1/5/15 emulated as 0.00 or queue depth) |
| **Docker** | Docker Engine Unix socket (`/var/run/docker.sock`) + `docker compose` | Docker Desktop named pipe (`//./pipe/docker_engine`) + `docker compose` |
| **Web / Nginx** | Reads/writes `/etc/nginx` or `/usr/local/openresty/nginx`, runs `nginx -t` / `reload` | Renders configs into the sandbox directory `./data/mock/nginx/` with a built-in structural syntax-check mock |
| **Firewall** | Auto-detects `nft` / `ufw` / `firewall-cmd` and applies/reads rules uniformly | In-memory + JSON state-file mock for rule CRUD and listening-port detection |
| **Processes and services** | `/proc` traversal + `syscall.Kill` + `systemctl` | `gopsutil` process traversal + Windows process termination + simulated service list |
| **SSH / terminal PTY** | `creack/pty` launches local `/bin/bash` + reads/writes `/etc/ssh/sshd_config` | `ConPTY` / PowerShell child-process wrapper + sandboxed `sshd_config` emulation |
| **Port forwarding** | High-performance zero-copy Go forwarding / `nftables` DNAT (targets `10.66.0.x` go through `wg0` automatically) | User-space Go TCP/UDP local port forwarding |
| **WireGuard mesh (`wg0`)** | Kernel `wireguard` module + `wgctrl` / Netlink + `nftables` allowing `UDP 51820` | Topology allocation, key generation, `.conf`/QR export and mock node status for integration testing |
| **Disk analysis and cleanup** | `statfs` + concurrent directory-tree scan + cleaning `/var/log/journal` / package caches / dangling images | Directory-tree scan + cleanup restricted to sandbox/temp directories (never the system disk) |

---

## 4. Full SQLite Database Schema (41 Tables, `PRAGMA user_version = 2`)

The connection always enables `PRAGMA journal_mode=WAL;`, `PRAGMA busy_timeout=5000;`, `PRAGMA foreign_keys=ON;` and `PRAGMA synchronous=NORMAL;`. Besides the core tables below, `internal/store/schema.go` also contains `ip_blacklist`, `node_quality_runs`, `iperf3_runs`, `ssh_known_hosts`, `traffic_daily`, `ssh_bans`, `remote_mounts`, `uptime_monitors` (with `probe_node_id`), `monitor_checks`, `alert_events`, `ddns_tasks`, `script_snippets` and `status_pages`; `certificates` gained `issue_node_id` to support remote HTTP-01 validation and renewal. Columns marked `[AES-GCM]` must be stored encrypted through the Vault. (The `PRAGMA user_version` shown here is the design baseline; later releases raised the schema version — see the CHANGELOG, e.g. Schema v4/v5/v6.)

### 4.1 Authentication and Global Settings Domain (4 tables)

```sql
CREATE TABLE users (
    id              TEXT PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,          -- Argon2id
    totp_secret_enc TEXT DEFAULT '',        -- [AES-GCM]
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until    INTEGER NOT NULL DEFAULT 0,
    last_login_at   INTEGER NOT NULL DEFAULT 0,
    last_login_ip   TEXT DEFAULT '',
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,      -- SHA-256 of session token
    ip           TEXT NOT NULL,
    user_agent   TEXT DEFAULT '',
    expires_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    created_at   INTEGER NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions(user_id);

CREATE TABLE settings (
    key          TEXT PRIMARY KEY,          -- panel_name, network_region ('global'|'cn'), outbound_proxy, entrance_code, ip_whitelist_json...
    value        TEXT NOT NULL,             -- [AES-GCM] when is_encrypted = 1
    is_encrypted INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL
);

CREATE TABLE api_tokens (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    token_prefix     TEXT NOT NULL,
    token_hash       TEXT NOT NULL UNIQUE,
    scopes_json      TEXT NOT NULL DEFAULT '["*"]',
    allowed_ips_json TEXT NOT NULL DEFAULT '[]',
    expires_at       INTEGER NOT NULL DEFAULT 0,
    last_used_at     INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL
);
```

### 4.2 Multi-Node and Metrics Domain (2 tables)

```sql
CREATE TABLE nodes (
    id               TEXT PRIMARY KEY,      -- fixed 'local' for the master host; UUID/ULID for remote nodes
    name             TEXT NOT NULL UNIQUE,
    is_local         INTEGER NOT NULL DEFAULT 0,
    public_ip        TEXT DEFAULT '',
    agent_port       INTEGER NOT NULL DEFAULT 0,
    region_mode      TEXT NOT NULL DEFAULT 'inherit', -- inherit | global | cn
    os               TEXT DEFAULT '',
    arch             TEXT DEFAULT '',
    kernel_version   TEXT DEFAULT '',
    agent_version    TEXT DEFAULT '',
    enroll_token_hash TEXT DEFAULT '',      -- hash of the one-time enrollment token
    cert_serial      TEXT DEFAULT '',
    cert_fingerprint TEXT DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'offline', -- online | offline | pending
    latency_ms       INTEGER NOT NULL DEFAULT 0,
    tags_json        TEXT DEFAULT '[]',
    last_seen_at     INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

CREATE TABLE metric_points (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id         TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    ts              INTEGER NOT NULL,       -- Unix seconds (raw 10s aggregation / downsampled history)
    cpu_pct         REAL NOT NULL,
    mem_pct         REAL NOT NULL,
    mem_used_bytes  INTEGER NOT NULL,
    mem_total_bytes INTEGER NOT NULL,
    load1           REAL NOT NULL,
    load5           REAL NOT NULL,
    load15          REAL NOT NULL,
    net_rx_bps      INTEGER NOT NULL,
    net_tx_bps      INTEGER NOT NULL,
    disk_read_bps   INTEGER NOT NULL,
    disk_write_bps  INTEGER NOT NULL
);
CREATE INDEX idx_metrics_node_ts ON metric_points(node_id, ts);
```

### 4.3 Containers and App Store Domain (2 tables)

```sql
CREATE TABLE app_templates (
    id              TEXT PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL,          -- database | proxy | runtime | tool
    version         TEXT NOT NULL,
    compose_yaml    TEXT NOT NULL,
    env_schema_json TEXT NOT NULL DEFAULT '[]',
    is_builtin      INTEGER NOT NULL DEFAULT 0,
    source_url      TEXT DEFAULT '',
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE compose_stacks (
    id            TEXT PRIMARY KEY,
    node_id       TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    work_dir      TEXT NOT NULL,
    template_slug TEXT DEFAULT '',
    compose_yaml  TEXT NOT NULL,
    env_enc       TEXT DEFAULT '',          -- [AES-GCM] full raw .env content (written to disk with 0600)
    status        TEXT NOT NULL DEFAULT 'stopped', -- running | partial | stopped | error
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    UNIQUE(node_id, name)
);
```

### 4.4 Websites, ACME Certificates and DNS Domain (4 tables)

```sql
CREATE TABLE dns_accounts (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    provider        TEXT NOT NULL,          -- cloudflare | dnspod | alidns
    credentials_enc TEXT NOT NULL,          -- [AES-GCM] API token / SecretId+Key JSON
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE acme_accounts (
    id                TEXT PRIMARY KEY,
    email             TEXT NOT NULL,
    ca_provider       TEXT NOT NULL,        -- letsencrypt | zerossl
    private_key_enc   TEXT NOT NULL,        -- [AES-GCM]
    registration_json TEXT NOT NULL,
    eab_kid           TEXT DEFAULT '',
    created_at        INTEGER NOT NULL
);

CREATE TABLE certificates (
    id              TEXT PRIMARY KEY,
    primary_domain  TEXT NOT NULL,
    domains_json    TEXT NOT NULL,          -- ["example.com", "*.example.com"]
    source          TEXT NOT NULL,          -- acme | upload
    challenge_type  TEXT NOT NULL,          -- dns01 | http01 | manual
    acme_account_id TEXT REFERENCES acme_accounts(id) ON DELETE SET NULL,
    dns_account_id  TEXT REFERENCES dns_accounts(id) ON DELETE SET NULL,
    cert_pem        TEXT NOT NULL,
    key_pem_enc     TEXT NOT NULL,          -- [AES-GCM]
    issuer          TEXT DEFAULT '',
    not_before      INTEGER NOT NULL DEFAULT 0,
    not_after       INTEGER NOT NULL DEFAULT 0,
    auto_renew      INTEGER NOT NULL DEFAULT 1,
    renew_status    TEXT NOT NULL DEFAULT 'ok', -- ok | pending | failed
    renew_error     TEXT DEFAULT '',
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE websites (
    id                 TEXT PRIMARY KEY,
    node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    domains_json       TEXT NOT NULL,       -- ["a.com", "www.a.com"]
    engine             TEXT NOT NULL DEFAULT 'nginx', -- nginx | openresty
    site_type          TEXT NOT NULL,       -- proxy | static | custom
    listen_ports_json  TEXT NOT NULL DEFAULT '[80]',
    root_dir           TEXT DEFAULT '',
    proxy_target       TEXT DEFAULT '',
    websocket_enabled  INTEGER NOT NULL DEFAULT 1,
    cert_id            TEXT REFERENCES certificates(id) ON DELETE SET NULL,
    https_enabled      INTEGER NOT NULL DEFAULT 0,
    force_https        INTEGER NOT NULL DEFAULT 0,
    http2_enabled      INTEGER NOT NULL DEFAULT 1,
    http3_enabled      INTEGER NOT NULL DEFAULT 0,
    access_log_enabled INTEGER NOT NULL DEFAULT 1,
    custom_conf        TEXT DEFAULT '',
    vhost_path         TEXT NOT NULL,
    enabled            INTEGER NOT NULL DEFAULT 1,
    status             TEXT NOT NULL DEFAULT 'active',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);
```

### 4.5 Databases and Off-Site Backup Domain (4 tables)

```sql
CREATE TABLE db_servers (
    id                 TEXT PRIMARY KEY,
    node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    engine             TEXT NOT NULL,       -- postgres | mysql | redis
    deploy_mode        TEXT NOT NULL,       -- container | external
    container_id       TEXT DEFAULT '',
    host               TEXT NOT NULL,
    port               INTEGER NOT NULL,
    admin_user         TEXT DEFAULT '',
    admin_password_enc TEXT DEFAULT '',     -- [AES-GCM]
    status             TEXT NOT NULL DEFAULT 'unknown',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);

CREATE TABLE db_databases (
    id           TEXT PRIMARY KEY,
    server_id    TEXT NOT NULL REFERENCES db_servers(id) ON DELETE CASCADE,
    db_name      TEXT NOT NULL,
    username     TEXT DEFAULT '',
    password_enc TEXT DEFAULT '',           -- [AES-GCM]
    charset      TEXT DEFAULT 'utf8mb4',
    remark       TEXT DEFAULT '',
    created_at   INTEGER NOT NULL,
    UNIQUE(server_id, db_name)
);

CREATE TABLE storage_targets (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    type       TEXT NOT NULL,               -- local | s3 | sftp | webdav
    config_enc TEXT NOT NULL,               -- [AES-GCM] Endpoint/Bucket/AK/SK/Path JSON
    is_default INTEGER NOT NULL DEFAULT 0,
    status     TEXT NOT NULL DEFAULT 'unknown',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE backup_records (
    id           TEXT PRIMARY KEY,
    node_id      TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    category     TEXT NOT NULL,             -- postgres | mysql | redis | website | directory | panel
    source_id    TEXT DEFAULT '',
    source_name  TEXT NOT NULL,
    storage_id   TEXT NOT NULL REFERENCES storage_targets(id) ON DELETE RESTRICT,
    object_path  TEXT NOT NULL,
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    sha256       TEXT DEFAULT '',
    is_encrypted INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL,             -- running | success | failed
    error_msg    TEXT DEFAULT '',
    started_at   INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL
);
CREATE INDEX idx_backups_cat_time ON backup_records(category, created_at DESC);
```

### 4.6 Network (Forward Tunnels + WireGuard Mesh), SSH and File Trash Domain (6 tables)

> **Note**: firewall rules use the live kernel state of the target host (`nftables`/`ufw`/`firewalld`) as the single source of truth. The master keeps no redundant rule cache, so it cannot drift from manual changes made in a terminal.

```sql
CREATE TABLE forward_rules (
    id             TEXT PRIMARY KEY,
    entry_node_id  TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    listen_port    INTEGER NOT NULL,
    protocol       TEXT NOT NULL,           -- tcp | udp | tcp+udp
    target_node_id TEXT REFERENCES nodes(id) ON DELETE CASCADE, -- cross-node forward target; empty = direct to external/local
    target_addr    TEXT NOT NULL,           -- e.g. 127.0.0.1:443 (cross-node forwards go through the target's wg0 IP automatically)
    auto_firewall  INTEGER NOT NULL DEFAULT 1,
    enabled        INTEGER NOT NULL DEFAULT 1,
    rx_bytes       INTEGER NOT NULL DEFAULT 0,
    tx_bytes       INTEGER NOT NULL DEFAULT 0,
    remark         TEXT DEFAULT '',
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    UNIQUE(entry_node_id, protocol, listen_port)
);

CREATE TABLE runtime_venvs (
    id             TEXT PRIMARY KEY,
    node_id        TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    lang           TEXT NOT NULL DEFAULT 'python',
    venv_path      TEXT NOT NULL,
    version        TEXT NOT NULL,
    created_at     INTEGER NOT NULL,
    UNIQUE(node_id, venv_path)
);

CREATE TABLE ssh_keys (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    algorithm       TEXT NOT NULL,          -- ed25519 | rsa4096
    public_key      TEXT NOT NULL,
    private_key_enc TEXT NOT NULL,          -- [AES-GCM]
    passphrase_enc  TEXT DEFAULT '',        -- [AES-GCM]
    fingerprint     TEXT NOT NULL,
    created_at      INTEGER NOT NULL
);

CREATE TABLE ssh_hosts (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    group_name        TEXT DEFAULT 'default',
    host              TEXT NOT NULL,
    port              INTEGER NOT NULL DEFAULT 22,
    username          TEXT NOT NULL DEFAULT 'root',
    auth_type         TEXT NOT NULL,        -- key | password
    ssh_key_id        TEXT REFERENCES ssh_keys(id) ON DELETE SET NULL,
    password_enc      TEXT DEFAULT '',      -- [AES-GCM]
    last_connected_at INTEGER NOT NULL DEFAULT 0,
    remark            TEXT DEFAULT '',
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE TABLE file_trash (
    id            TEXT PRIMARY KEY,
    node_id       TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    original_path TEXT NOT NULL,
    trash_token   TEXT NOT NULL UNIQUE,     -- actual file name under .panel_trash
    is_dir        INTEGER NOT NULL DEFAULT 0,
    size_bytes    INTEGER NOT NULL DEFAULT 0,
    deleted_by    TEXT NOT NULL,
    deleted_at    INTEGER NOT NULL
);
CREATE INDEX idx_trash_node_time ON file_trash(node_id, deleted_at DESC);

CREATE TABLE wg_networks (
    id             TEXT PRIMARY KEY,
    interface_name TEXT NOT NULL DEFAULT 'wg0',
    cidr           TEXT NOT NULL DEFAULT '10.66.0.0/24',
    listen_port    INTEGER NOT NULL DEFAULT 51820,
    hub_node_id    TEXT NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
    mtu            INTEGER NOT NULL DEFAULT 1420,
    auto_firewall  INTEGER NOT NULL DEFAULT 1,
    enabled        INTEGER NOT NULL DEFAULT 1,
    updated_at     INTEGER NOT NULL
);

CREATE TABLE wg_peers (
    id                TEXT PRIMARY KEY,
    network_id        TEXT NOT NULL REFERENCES wg_networks(id) ON DELETE CASCADE,
    peer_type         TEXT NOT NULL,        -- node | client
    node_id           TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    name              TEXT NOT NULL,
    overlay_ip        TEXT NOT NULL UNIQUE, -- e.g. 10.66.0.1 / 10.66.0.201
    public_key        TEXT NOT NULL,
    private_key_enc   TEXT NOT NULL,        -- [AES-GCM]
    preshared_key_enc TEXT DEFAULT '',      -- [AES-GCM]
    endpoint          TEXT DEFAULT '',      -- e.g. 198.51.100.10:51820
    is_nat            INTEGER NOT NULL DEFAULT 0,
    keepalive_sec     INTEGER NOT NULL DEFAULT 25,
    allowed_ips_json  TEXT NOT NULL DEFAULT '[]',
    rx_bytes          INTEGER NOT NULL DEFAULT 0,
    tx_bytes          INTEGER NOT NULL DEFAULT 0,
    last_handshake_at INTEGER NOT NULL DEFAULT 0,
    enabled           INTEGER NOT NULL DEFAULT 1,
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);
```

### 4.7 Cron Jobs, Alert Notifications, Async Tasks, CVE/AI and Audit Log Domain (10 tables)

```sql
CREATE TABLE cron_jobs (
    id              TEXT PRIMARY KEY,
    node_id         TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    job_type        TEXT NOT NULL,          -- shell | db_backup | site_backup | dir_backup | url_check | disk_clean | log_rotate
    cron_expr       TEXT NOT NULL,
    payload_json    TEXT NOT NULL,
    storage_id      TEXT REFERENCES storage_targets(id) ON DELETE SET NULL,
    retention_count INTEGER NOT NULL DEFAULT 7,
    timeout_sec     INTEGER NOT NULL DEFAULT 1800,
    alert_on_fail   INTEGER NOT NULL DEFAULT 1,
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_run_at     INTEGER NOT NULL DEFAULT 0,
    last_status     TEXT DEFAULT '',
    next_run_at     INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE cron_job_runs (
    id           TEXT PRIMARY KEY,
    job_id       TEXT NOT NULL REFERENCES cron_jobs(id) ON DELETE CASCADE,
    trigger_type TEXT NOT NULL,             -- schedule | manual
    started_at   INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    duration_ms  INTEGER NOT NULL DEFAULT 0,
    exit_code    INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL,             -- running | success | failed | timeout
    output_log   TEXT DEFAULT ''
);
CREATE INDEX idx_job_runs ON cron_job_runs(job_id, started_at DESC);

CREATE TABLE notify_channels (
    id                     TEXT PRIMARY KEY,
    name                   TEXT NOT NULL,
    channel_type           TEXT NOT NULL,   -- telegram | bark | email | webhook
    config_enc             TEXT NOT NULL,   -- [AES-GCM] TG BotToken+ChatID / Bark Server+Key / SMTP / HTTP POST Webhook JSON
    subscribed_events_json TEXT NOT NULL,   -- ["alert","uptime","cert","backup","security","cron","ddns"] (legacy aliases such as alert_metric/node_offline remain compatible)
    enabled                INTEGER NOT NULL DEFAULT 1,
    created_at             INTEGER NOT NULL,
    updated_at             INTEGER NOT NULL
);

CREATE TABLE alert_rules (
    id                TEXT PRIMARY KEY,
    node_id           TEXT NOT NULL,        -- '*' = all nodes, or a specific node_id
    metric_type       TEXT NOT NULL,        -- cpu | mem | disk | load | node_offline
    threshold         REAL NOT NULL,
    duration_sec      INTEGER NOT NULL DEFAULT 60,
    cooldown_sec      INTEGER NOT NULL DEFAULT 1800,
    enabled           INTEGER NOT NULL DEFAULT 1,
    last_triggered_at INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL
);

CREATE TABLE audit_logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     TEXT DEFAULT '',
    username    TEXT DEFAULT '',
    category    TEXT NOT NULL,              -- auth | operation | security
    node_id     TEXT DEFAULT '',
    module      TEXT NOT NULL,              -- container | website | file | ssh | firewall | setting...
    action      TEXT NOT NULL,              -- create | delete | exec | login_fail...
    target      TEXT DEFAULT '',
    ip          TEXT NOT NULL,
    user_agent  TEXT DEFAULT '',
    status_code INTEGER NOT NULL,
    latency_ms  INTEGER NOT NULL,
    detail_json TEXT DEFAULT '{}',
    created_at  INTEGER NOT NULL
);
CREATE INDEX idx_audit_created ON audit_logs(created_at DESC);

CREATE TABLE async_tasks (
    id          TEXT PRIMARY KEY,
    node_id     TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    task_type   TEXT NOT NULL,              -- install_engine | docker_pull | backup | agent_upgrade
    title       TEXT NOT NULL,
    status      TEXT NOT NULL,              -- running | done | failed
    log_text    TEXT DEFAULT '',
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE config_snapshots (
    id          TEXT PRIMARY KEY,
    node_id     TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_path TEXT NOT NULL,
    content     TEXT NOT NULL,
    created_by  TEXT NOT NULL,
    created_at  INTEGER NOT NULL
);
CREATE INDEX idx_snap_node_path ON config_snapshots(node_id, target_path, created_at DESC);

CREATE TABLE docker_registries (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    registry_url    TEXT NOT NULL,
    username        TEXT DEFAULT '',
    password_enc    TEXT DEFAULT '',        -- [AES-GCM]
    is_mirror       INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL
);

CREATE TABLE cve_scans (
    id             TEXT PRIMARY KEY,
    node_id        TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    scope          TEXT NOT NULL,           -- panel | os
    total_packages INTEGER NOT NULL DEFAULT 0,
    vuln_count     INTEGER NOT NULL DEFAULT 0,
    high_count     INTEGER NOT NULL DEFAULT 0,
    findings_json  TEXT NOT NULL DEFAULT '[]',
    scanned_at     INTEGER NOT NULL
);

CREATE TABLE ai_providers (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    base_url    TEXT NOT NULL,              -- any OpenAI-compatible endpoint, e.g. https://api.deepseek.com/v1
    api_key_enc TEXT NOT NULL,              -- [AES-GCM]
    model       TEXT NOT NULL,
    is_default  INTEGER NOT NULL DEFAULT 0,
    enabled     INTEGER NOT NULL DEFAULT 1,
    updated_at  INTEGER NOT NULL
);
```

---

## 5. Complete RESTful + WebSocket API Specification

### 5.1 Global Protocol Conventions

- **Prefixes**: REST `/api/v1/...` ｜ WebSocket `/ws/v1/...` ｜ Agent registration channel `/ws/agent` (served on `:19999`).
- **Request headers**:
  - `Authorization: Bearer <token>` (or the automatically sent `HttpOnly` cookie `panel_sid`).
  - `X-Node-ID: <local|node_id>`: selects the node a command is routed to; defaults to `local`.
  - `X-Confirm-Action: true`: second-confirmation flag for high-risk change/delete endpoints.
- **Unified response body**:

```json
{
  "code": 0,
  "data": {},
  "message": "ok"
}
```

- **Paginated response shape**: `{ "items": [], "total": 0, "page": 1, "page_size": 20 }`.
- **Core error codes**: `0` success, `40001` parameter/syntax validation failed, `40101` unauthenticated or session revoked, `40102` 2FA verification required, `40301` account locked or high-risk confirmation missing, `40404` node/resource not found, `50201` remote Agent offline or channel timeout. (The front end maps these through `ERROR_CODE_EN`; additional codes such as `40302`–`40305`, `40901`, `41301`, `42901`, `50001` and `50401` also exist in practice.)

### 5.2 Authentication, Security Entrance and Multi-Node (Auth & Nodes)

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/entrance/:code` | Validates the entrance code and sets the entrance cookie; a miss returns an empty `404` |
| `POST` | `/api/v1/auth/login` | Username + password login (returns a session, or `require_2fa: true` + `mfa_ticket`) |
| `POST` | `/api/v1/auth/2fa/verify` | Submit `mfa_ticket` and a 6-digit TOTP code to finish login |
| `POST` | `/api/v1/auth/logout` | Sign out and revoke the current server-side session |
| `GET` | `/api/v1/auth/me` | Current user, 2FA status and a summary of global settings |
| `POST` | `/api/v1/auth/2fa/setup` | Generate a TOTP secret and an `otpauth://` QR URI |
| `POST` | `/api/v1/auth/2fa/enable` | Verify the first code and formally enable 2FA |
| `POST` | `/api/v1/auth/2fa/disable` | Disable 2FA after verifying the current password + a 2FA code |
| `GET` | `/api/v1/auth/sessions` | List all online sessions (IP, UA, last active time) |
| `DELETE` | `/api/v1/auth/sessions/:id` | Force a specific session offline |
| `GET/POST/DELETE` | `/api/v1/auth/api-keys` | Issue and revoke personal API keys (scopes and IP restrictions supported, for CI/CD webhooks) |
| `GET` | `/api/v1/nodes` | Node list (online status, latency, OS/arch, CPU/Mem snapshot) |
| `POST` | `/api/v1/nodes` | Create a pending node, generating a one-time enrollment token and a one-line install command |
| `POST` | `/api/v1/nodes/upgrade-all` | Push a new `panel-agent` to all online nodes with SHA-256 verification for a smooth upgrade |
| `PUT` | `/api/v1/nodes/:id` | Edit node name, tags and public entry IP |
| `DELETE` | `/api/v1/nodes/:id` | Unbind a node and revoke its enrollment token and sessions (requires `X-Confirm-Action`) |
| `GET` | `/api/v1/agent/install.sh` | Dynamically generate the one-click `panel-agent` install script (with SPKI certificate pinning and SHA-256 verification) |
| `GET` | `/ws/agent` | Agent TLS/WSS (optional SHA-256 fingerprint pinning) multiplexed WebSocket endpoint |

### 5.3 Dashboard Metrics

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/metrics/overview` | Snapshot of the current node's host info, CPU, memory, load, NICs, disks and uptime |
| `GET` | `/api/v1/metrics/history` | Historical metric series (`?range=1h\|6h\|24h\|7d`) |
| `GET` | `/ws/v1/metrics/live` | 2-second live metric WebSocket push stream (supports `?node_id=`) |

### 5.4 Containers, One-Click `docker run`, Compose and App Store

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/docker/containers` | Container list (status, image, port mappings, CPU/Mem share) |
| `POST` | `/api/v1/docker/containers` | Create and start a container from a structured form (see `ContainerCreateSpec` below) |
| `POST` | `/api/v1/docker/containers/:id/recreate` | Recreate a container from a modified `ContainerCreateSpec` |
| `POST` | `/api/v1/docker/containers/:id/:action` | Lifecycle control (`start \| stop \| restart \| pause \| unpause`) |
| `DELETE` | `/api/v1/docker/containers/:id` | Delete a container (supports `?force=1&remove_volumes=0`, requires `X-Confirm-Action`) |
| `POST` | `/api/v1/docker/run/parse` | Parse a pasted `docker run ...` command line into a `ContainerCreateSpec` form preview |
| `POST` | `/api/v1/docker/run/exec` | Execute a one-click `docker run` (structured form or raw command), streaming pull and create results |
| `GET` | `/ws/v1/docker/containers/:id/logs` | Live view/search of container stdout/stderr logs |
| `GET` | `/ws/v1/docker/containers/:id/exec` | Interactive container exec terminal (`/bin/sh` or `/bin/bash`) |
| `GET` | `/api/v1/docker/stacks` | Compose stack list |
| `POST` | `/api/v1/docker/stacks` | Create a Compose stack (YAML + encrypted `.env`), optionally starting it immediately |
| `PUT` | `/api/v1/docker/stacks/:id` | Update Compose YAML and environment variables |
| `POST` | `/api/v1/docker/stacks/:id/:action` | Stack control (`up \| down \| restart \| pull`) |
| `DELETE` | `/api/v1/docker/stacks/:id` | Stop and delete a Compose stack (requires `X-Confirm-Action`) |
| `GET` | `/ws/v1/docker/stacks/:id/logs` | Aggregated live log stream of a Compose stack |
| `GET` | `/api/v1/apps/templates` | List built-in and custom app templates |
| `POST` | `/api/v1/apps/templates` | Add/import a custom app template (extensible) |
| `DELETE` | `/api/v1/apps/templates/:id` | Delete a custom app template |
| `POST` | `/api/v1/apps/install` | Instantiate an app template into a Compose stack and start it in one click |
| `GET` | `/api/v1/docker/images` | Image list |
| `POST` | `/api/v1/docker/images/pull` | Pull an image (SSE/streaming progress) |
| `DELETE` | `/api/v1/docker/images/:id` | Delete an image |
| `POST` | `/api/v1/docker/prune` | One-click cleanup of dangling images, unused networks and build cache |
| `GET` | `/api/v1/docker/volumes` | Volume list |
| `DELETE` | `/api/v1/docker/volumes/:name` | Delete a volume |
| `GET` | `/api/v1/docker/networks` | Docker network list |
| `POST` | `/api/v1/docker/networks` | Create a Docker network (bridge / macvlan) |
| `DELETE` | `/api/v1/docker/networks/:id` | Delete a Docker network |
| `GET/POST/DELETE` | `/api/v1/docker/registries` | Registry mirrors (`daemon.json`) and encrypted private-registry credential management |

**`ContainerCreateSpec` structured container-creation contract** (shared in both directions by `POST /api/v1/docker/containers` and `POST /api/v1/docker/run/parse`):

```json
{
  "name": "web-gateway",
  "image": "openresty/openresty:alpine",
  "force_pull": false,
  "auto_remove": false,
  "publish_all_ports": false,
  "ports": [
    { "host_ip": "0.0.0.0", "host_port": 8080, "container_port": 80, "protocol": "tcp" }
  ],
  "networks": [
    { "network": "bridge", "mac_address": "", "ipv4": "", "ipv6": "" }
  ],
  "mounts": [
    { "type": "bind", "source": "/opt/panel/www", "target": "/usr/share/nginx/html", "read_only": false }
  ],
  "extra_hosts": [
    { "hostname": "pg.internal", "ip": "10.66.0.1" }
  ],
  "entrypoint": [],
  "command": [],
  "working_dir": "",
  "user": "",
  "open_stdin": false,
  "tty": true,
  "privileged": false,
  "resources": { "nano_cpus": 0, "cpu_shares": 1024, "memory_bytes": 0, "shm_size_bytes": 67108864 },
  "env": ["TZ=Asia/Shanghai"],
  "labels": { "managed-by": "panel" },
  "restart_policy": { "name": "unless-stopped", "maximum_retry_count": 5 }
}
```

### 5.5 Websites (Nginx/OpenResty), ACME Certificates and DNS

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/websites` | Site list (domains, type, engine, HTTPS expiry countdown, status) |
| `POST` | `/api/v1/websites/engine/install` | Asynchronously install (or uninstall) `nginx` / `openresty` in a chosen version |
| `POST` | `/api/v1/websites/default-block` | Toggle origin-scan protection (HTTP 444 for unbound domains + `ssl_reject_handshake on`) |
| `POST` | `/api/v1/websites` | Create a site (reverse proxy / static site / custom config); the vhost is generated and validated automatically |
| `GET` | `/api/v1/websites/:id` | Site details and the full config text |
| `PUT` | `/api/v1/websites/:id` | Update site config, bind a certificate, force HTTPS, HTTP/2/3, WebSocket |
| `DELETE` | `/api/v1/websites/:id` | Delete the site config and reload (requires `X-Confirm-Action`) |
| `POST` | `/api/v1/websites/:id/toggle` | Enable/disable a site |
| `POST` | `/api/v1/websites/nginx/test` | Run the `nginx -t` / `openresty -t` syntax check |
| `POST` | `/api/v1/websites/nginx/reload` | Gracefully reload Nginx / OpenResty |
| `GET` | `/ws/v1/websites/:id/logs` | Live site access.log / error.log |
| `GET` | `/api/v1/certs/acme-accounts` | ACME account list |
| `POST` | `/api/v1/certs/acme-accounts` | Register a Let's Encrypt / ZeroSSL account |
| `DELETE` | `/api/v1/certs/acme-accounts/:id` | Delete an ACME account |
| `GET` | `/api/v1/certs` | SSL certificate list (issuer, SAN domains, expiry, auto-renew status) |
| `POST` | `/api/v1/certs` | Request an ACME certificate (DNS-01 wildcard / HTTP-01) |
| `POST` | `/api/v1/certs/upload` | Upload a managed PEM certificate and private key manually |
| `POST` | `/api/v1/certs/:id/renew` | Renew a single certificate immediately |
| `DELETE` | `/api/v1/certs/:id` | Delete a certificate (requires `X-Confirm-Action`) |
| `GET` | `/api/v1/dns/accounts` | DNS credential list (Cloudflare / DNSPod / Alibaba Cloud) |
| `POST` | `/api/v1/dns/accounts` | Add a DNS account and store its API key encrypted |
| `PUT` | `/api/v1/dns/accounts/:id` | Update DNS credentials |
| `DELETE` | `/api/v1/dns/accounts/:id` | Delete a DNS account |
| `GET` | `/api/v1/dns/accounts/:id/zones` | List the zones hosted under the account |
| `GET` | `/api/v1/dns/accounts/:id/zones/:zone/records` | Query DNS records of a zone (A / AAAA / CNAME / TXT / MX) |
| `POST` | `/api/v1/dns/accounts/:id/zones/:zone/records` | Add a DNS record |
| `PUT` | `/api/v1/dns/accounts/:id/zones/:zone/records/:rid` | Modify a DNS record |
| `DELETE` | `/api/v1/dns/accounts/:id/zones/:zone/records/:rid` | Delete a DNS record |

### 5.6 Databases (PostgreSQL / MySQL / Redis) and Off-Site Backup

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/databases/servers` | Database instance list (container-deployed or externally adopted) |
| `GET` | `/api/v1/catalog/versions` | Fetch and cache the latest stable/dev upstream versions (`?target=openresty\|nginx\|postgres\|mysql\|redis\|node\|python\|go&refresh=1`) |
| `POST` | `/api/v1/databases/engine/install` | One-click install of `postgres` / `mysql` / `redis` with chosen version, listen address and port |
| `GET` | `/api/v1/runtimes/:lang` | Installed `node` / `python` / `go` versions on the current node, the global default and mirror sources |
| `POST` | `/api/v1/runtimes/:lang/install` | Download a prebuilt binary and install the chosen version in seconds (Python via `uv`) |
| `POST` | `/api/v1/runtimes/:lang/use` | Atomically switch the global `/usr/local/bin/{node,python3,go}` symlinks |
| `DELETE` | `/api/v1/runtimes/:lang/:version` | Uninstall a specific inactive version |
| `PUT` | `/api/v1/runtimes/:lang/mirror` | Switch the `npm` / `PyPI` / `GOPROXY` mirror and the Corepack state |
| `GET/POST/DELETE` | `/api/v1/runtimes/python/venvs` | Project-level standalone `.venv` management |
| `POST` | `/api/v1/databases/servers` | Spin up a PG/MySQL/Redis container in one click, or adopt an existing instance |
| `PUT` | `/api/v1/databases/servers/:id` | Edit connection info or reset the admin password |
| `DELETE` | `/api/v1/databases/servers/:id` | Remove from management or destroy the instance (requires `X-Confirm-Action`) |
| `POST` | `/api/v1/databases/servers/:id/test` | Test instance connectivity |
| `GET` | `/api/v1/databases/servers/:id/dbs` | List PG / MySQL databases and their users |
| `POST` | `/api/v1/databases/servers/:id/dbs` | Create a database with a dedicated granted account |
| `DELETE` | `/api/v1/databases/servers/:id/dbs/:db` | Drop a database (requires `X-Confirm-Action`) |
| `POST` | `/api/v1/databases/servers/:id/users/password` | Change a database user's password |
| `GET` | `/api/v1/databases/redis/:id/info` | Redis memory, hit rate, connections and keyspace overview |
| `GET` | `/api/v1/databases/redis/:id/keys` | SCAN Redis keys with TTL/value preview |
| `DELETE` | `/api/v1/databases/redis/:id/keys` | Delete specific Redis keys |
| `GET` | `/api/v1/storages` | Backup target list (local / S3 / SFTP / WebDAV) |
| `POST` | `/api/v1/storages` | Add an off-site target and store it encrypted |
| `PUT` | `/api/v1/storages/:id` | Edit a target or set it as the default |
| `DELETE` | `/api/v1/storages/:id` | Delete a target |
| `POST` | `/api/v1/storages/:id/test` | Test write and list permissions of a target |
| `GET` | `/api/v1/backups` | Backup snapshot list (filter by category, node, target) |
| `POST` | `/api/v1/backups/run` | Trigger a database/website/directory backup manually and upload it to the target |
| `POST` | `/api/v1/backups/:id/restore` | Restore from a snapshot in one click (requires `X-Confirm-Action`) |
| `GET` | `/api/v1/backups/:id/download` | Download the backup archive |
| `DELETE` | `/api/v1/backups/:id` | Delete the backup record and the remote object |

### 5.7 File Management and Trash (Files & Trash)

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/files/list` | List directory contents (sorting, hidden-file toggle, `?path=`) |
| `GET` | `/api/v1/files/content` | Read text file content (size-limited, for the online editor) |
| `PUT` | `/api/v1/files/content` | Save text file content |
| `POST` | `/api/v1/files/mkdir` | Create a directory or an empty file |
| `POST` | `/api/v1/files/rename` | Rename a file or directory |
| `POST` | `/api/v1/files/copy` | Batch copy |
| `POST` | `/api/v1/files/move` | Batch move |
| `POST` | `/api/v1/files/chmod` | Change permissions (e.g. `0644` / `0755`) and owner/group (recursive supported) |
| `POST` | `/api/v1/files/compress` | Archive (`tar.gz` / `zip`) |
| `POST` | `/api/v1/files/extract` | Extract into a directory |
| `POST` | `/api/v1/files/upload` | Multi-file / chunked streaming upload |
| `GET` | `/api/v1/files/download` | Streaming download (direct for one file, streamed archive for many) |
| `POST` | `/api/v1/files/delete` | Delete files (moved to `.panel_trash` by default; `permanent=true` requires `X-Confirm-Action`) |
| `POST` | `/api/v1/files/remote-download` | Fetch from a remote HTTP URL or Git repository into the current directory |
| `POST` | `/api/v1/files/transfer-node` | In dual-pane mode, send files from the current node directly to another node via a direct link or master streaming relay |
| `GET` | `/api/v1/files/search` | Recursive search by file name or file content (ripgrep) |
| `GET` | `/api/v1/files/checksum` | Compute SHA-256 / MD5 checksums |
| `GET` | `/api/v1/files/trash` | Trash item list |
| `POST` | `/api/v1/files/trash/:id/restore` | Restore a trash item to its original path |
| `DELETE` | `/api/v1/files/trash` | Empty the trash or permanently delete specific items |

### 5.8 Network: WireGuard Mesh, Minimal Port Forwarding and Firewall

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/wg/topology` | `wg0` mesh config, node mesh status, handshake times and client list |
| `POST` | `/api/v1/wg/deploy-ssh` | Given target `IP + SSH port + root password/key`, install the Agent, open ports and join the `wg0` mesh in one click |
| `PUT` | `/api/v1/wg/config` | Change the virtual subnet (e.g. `10.66.0.0/24`), listen port, MTU, or enable/disable `wg0` |
| `POST` | `/api/v1/wg/reconcile` | Immediately sync all nodes' `wg0` peer public keys and routes across the cluster |
| `POST` | `/api/v1/wg/clients` | Add an admin personal client and allocate a virtual IP automatically |
| `GET` | `/api/v1/wg/clients/:id/export` | Export the standard WireGuard `.conf` text and the QR-code payload |
| `DELETE` | `/api/v1/wg/clients/:id` | Revoke and remove a client peer |
| `GET` | `/api/v1/forwards` | Port-forward rule list (with live RX/TX byte counters) |
| `POST` | `/api/v1/forwards` | Create a forward from any node to any node/external IP (can open the entry port automatically) |
| `PUT` | `/api/v1/forwards/:id` | Edit a rule and hot-reload it |
| `DELETE` | `/api/v1/forwards/:id` | Delete a rule and close the listening port |
| `POST` | `/api/v1/forwards/:id/toggle` | Enable/disable a forward rule |
| `GET` | `/api/v1/forwards/stats` | Live traffic statistics of forward rules |
| `GET` | `/api/v1/firewall/status` | Firewall driver (`nftables`/`ufw`/`firewalld`) and on/off state of the current node |
| `POST` | `/api/v1/firewall/toggle` | Turn the system firewall on, or off entirely (disable/flush blocks, allow all ports) |
| `GET` | `/api/v1/firewall/rules` | Effective inbound/outbound allow and block rules |
| `POST` | `/api/v1/firewall/rules` | Add an allow or block rule (port/range, protocol, source IP/CIDR; supports the 15s anti-lockout confirmation) |
| `POST` | `/api/v1/firewall/confirm` | Confirm a firewall change and cancel the 15s auto-revert timer |
| `DELETE` | `/api/v1/firewall/rules` | Remove a specific firewall rule |
| `GET` | `/api/v1/firewall/listening-ports` | Scan ports currently listening on the system and their owning processes |

### 5.9 Process Management, Systemd and Disk Cleanup

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/processes` | Process list (PID, PPID, user, CPU%, MEM%, connection count, command line) |
| `POST` | `/api/v1/processes/:pid/kill` | Send a signal to a process (`SIGTERM` / `SIGKILL`; force kill requires `X-Confirm-Action`) |
| `GET` | `/api/v1/services` | `systemd` service units and their running state |
| `POST` | `/api/v1/services/:name/:action` | Service control (`start \| stop \| restart \| enable \| disable`) |
| `POST` | `/api/v1/services/custom` | Lightweight systemd generator (name / working directory / start command; hosts long-running Node/Python/Go projects) |
| `DELETE` | `/api/v1/services/custom/:name` | Stop and remove a managed `.service` unit |
| `GET` | `/ws/v1/services/:name/logs` | Live `journalctl -u` service logs |
| `GET` | `/api/v1/disks/mounts` | Mounted partition capacity, inode usage and read/write health |
| `GET` | `/api/v1/disks/analyze` | Scan a path for large files and top-directory usage (`?path=/`) |
| `POST` | `/api/v1/disks/clean/scan` | One-click scan for safely removable junk (system logs, package caches, temp files, dangling Docker resources, trash) |
| `POST` | `/api/v1/disks/clean/execute` | Clean the selected categories and return the bytes actually freed |

### 5.10 SSH Management (Key Pairs, Host Book and Web Terminal)

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/ssh/keys` | Key store list (name, algorithm, fingerprint, public-key preview) |
| `POST` | `/api/v1/ssh/keys` | Generate an `Ed25519` / `RSA-4096` key pair on the server or import a private key (AES-GCM encrypted) |
| `DELETE` | `/api/v1/ssh/keys/:id` | Delete a key (requires `X-Confirm-Action`) |
| `POST` | `/api/v1/ssh/keys/:id/authorize` | Write the public key into the current node's `~/.ssh/authorized_keys` in one click |
| `GET` | `/api/v1/ssh/hosts` | Saved SSH remote host book |
| `POST` | `/api/v1/ssh/hosts` | Add an SSH host profile (bound to a key or an encrypted password) |
| `PUT` | `/api/v1/ssh/hosts/:id` | Edit a host profile |
| `DELETE` | `/api/v1/ssh/hosts/:id` | Delete a host profile |
| `GET` | `/api/v1/ssh/sshd-config` | Read key security items of the node's `sshd_config` (port, root login, password auth) |
| `PUT` | `/api/v1/ssh/sshd-config` | Modify `sshd_config` and restart automatically (with the anti-lockout public-key pre-check) |
| `GET` | `/ws/v1/ssh/terminal` | Interactive `xterm.js` WebSocket (`?mode=local` for the node PTY, or `?host_id=` for a remote SSH host) |

### 5.11 Cron Jobs, Alert Notifications, Audit Logs and Panel Settings

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/crons` | Cron job list (with last status and next run time) |
| `POST` | `/api/v1/crons` | Create a scheduled job (Shell / backup / inspection / cleanup / log rotation) |
| `PUT` | `/api/v1/crons/:id` | Update the cron expression and parameters |
| `DELETE` | `/api/v1/crons/:id` | Delete a cron job |
| `POST` | `/api/v1/crons/:id/run` | Trigger one run immediately |
| `POST` | `/api/v1/crons/:id/toggle` | Enable/pause a job |
| `GET` | `/api/v1/crons/:id/runs` | Run history and standard-output logs |
| `GET` | `/api/v1/notifications/channels` | Notification channel list |
| `POST` | `/api/v1/notifications/channels` | Add a push channel (`Telegram Bot` / `Bark` / `Email SMTP` / `private Webhook HTTP POST`) |
| `PUT` | `/api/v1/notifications/channels/:id` | Update a channel and its subscribed events |
| `DELETE` | `/api/v1/notifications/channels/:id` | Delete a channel |
| `POST` | `/api/v1/notifications/channels/:id/test` | Send a test alert message |
| `GET` | `/api/v1/notifications/rules` | Threshold alert rule list |
| `POST` | `/api/v1/notifications/rules` | Add an alert rule (CPU / memory / disk / load / node offline) |
| `PUT` | `/api/v1/notifications/rules/:id` | Change the threshold or enable/disable a rule |
| `DELETE` | `/api/v1/notifications/rules/:id` | Delete an alert rule |
| `GET` | `/api/v1/audits` | Paginated audit log search (filter by category, module, node, time range) |
| `GET` | `/ws/v1/logs/stream` | Live system/panel log stream (`?source=panel\|system\|nginx`) |
| `GET` | `/api/v1/settings` | Read panel settings (incl. `network_region: global\|cn`, `outbound_proxy`, ports, security entrance, HTTPS, IP allowlist) |
| `PUT` | `/api/v1/settings` | Update panel settings; changing `network_region` switches the default Docker/Node/Python/Go mirror sources system-wide |
| `GET/PUT` | `/api/v1/host/tuning` | Quick kernel tuning (BBR+FQ, timezone, file-descriptor `ulimit`, IPv4 forwarding) |
| `GET` | `/api/v1/tasks` | Global background async task list and log stream |
| `GET/POST` | `/api/v1/snapshots` | Query and one-click rollback of the latest 5 config-file snapshots |
| `PUT` | `/api/v1/settings/password` | Change the admin login password |
| `POST` | `/api/v1/settings/migration/export` | Export an encrypted full-migration package (SQLite + site vhosts + certificates + SSH keys + Cron + WireGuard mesh) |
| `POST` | `/api/v1/settings/migration/import` | Import an encrypted migration package and restore in place on a new host |

### 5.12 Security Audit CVE Scan and Embedded AI Assistant

| Method | Path | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/security/cve/scan` | Asynchronously scan the panel's own SBOM and installed host packages for CVEs (via OSV.dev) |
| `GET` | `/api/v1/security/cve/latest` | Latest panel security baseline and host CVE findings |
| `POST` | `/api/v1/security/cve/fix` | Targeted `--only-upgrade` security patching (recorded in async tasks and the audit log) |
| `GET/POST/PUT/DELETE` | `/api/v1/ai/providers` | Manage any OpenAI-API-compatible provider (`Base URL` / `API Key` / `Model`) |
| `POST` | `/api/v1/ai/providers/:id/models` | Proxy a request to `{base_url}/models` to list available models |
| `POST` | `/api/v1/ai/chat/stream` | SSE streaming chat (carries a `scene: metrics\|compose\|nginx\|ssh\|cron\|cve` context; outputs suggestion previews only) |

---

## 6. Front-End Route Mapping and Phased Roadmap

### 6.1 Minimal Sidebar Routes (12 Top-Level Entries — Original Design)

> Since v1.0.9 the sidebar is consolidated into 11 items (Overview, Nodes, Apps, Websites, Databases, Network, Files, Terminal, Host, Ops, Settings); old routes and deep links are redirected automatically. The table below keeps the original design for reference.

| Menu item | Front-end route | Built-in sub-tabs |
| :--- | :--- | :--- |
| Home | `/` | Monitoring dashboard (live 4-core chart + history switch + node overview) |
| Containers | `/containers` | Container list, one-click Run / App Store, Compose YAML, images/volumes/networks |
| Websites | `/websites` | Site list, SSL certificates (ACME), DNS-hosted records |
| Databases | `/databases` | Instances and databases (PG/MySQL/Redis), scheduled backup and restore, storage targets |
| Runtimes | `/runtimes` | Node.js / Python (uv) / Go multi-version install, global switch, mirrors and `.venv` |
| Files | `/files` | File directory (bookmarks / Grep / dual-pane cross-node transfer / 9-cell permissions / embedded terminal), multi-tab editor, trash |
| Network | `/network` | WireGuard mesh (`wg0`), minimal port forwarding, firewall rules, multi-node management |
| Processes | `/processes` | Process list, systemd services |
| SSH | `/ssh` | Web terminal, host book, key management, `sshd` security config |
| Disks | `/disks` | Partition overview, usage analysis, junk scan and cleanup |
| Crons | `/crons` | Scheduled jobs, run logs |
| Audit | `/audits` | CVE scan (panel + system), operation audit, login and security records, live system log stream |
| Settings | `/settings` | Basics and security entrance, 2FA and sessions, AI provider (OpenAI-compatible), alerts and push, host tuning & rescue CLI |

### 6.2 Four-Phase Implementation Roadmap

- **Phase 1 (security skeleton + local system operations MVP)**:
  - Set up the Go + React `shadcn/ui` project skeleton (`:18888` / `:19999`) and the cross-platform `provider` layer.
  - Implement Vault encryption, login/2FA/security entrance, audit log, monitoring dashboard, file management (incl. trash), processes and services, disk junk cleanup, SSH key pairs and Web terminal, local firewall and panel settings.
- **Phase 2 (container engine + cron jobs)**:
  - Integrate the Docker SDK: container lifecycle/logs/exec, command-parsing one-click `docker run`, Compose YAML orchestration, an extensible built-in app list, and `cron` scheduling with run logs.
- **Phase 3 (websites + DNS + certificates + databases and off-site backup)**:
  - Nginx/OpenResty vhost management, Cloudflare/DNSPod/Alibaba Cloud DNS integration, `lego` ACME issuance and renewal; PG/MySQL/Redis adoption and container deployment, plus scheduled S3/SFTP/WebDAV off-site backup and restore.
- **Phase 4 (remote multi-node Agent + WireGuard auto-mesh + port forwarding + alert/push loop + front-end engineering)**:
  - The `panel-agent` one-click install script (with SHA-256 and certificate pinning), WebSocket `http_stream` / streaming terminal access, automatic rollback of failed self-upgrades, and full-module reuse through the top-bar node switch; in-kernel WireGuard (`wg0`) auto-mesh with client `.conf`/offline SVG QR export, minimal port forwarding, page-visibility-aware polling, paginated audit and task cancellation, and strict TypeScript `noUnusedLocals`/`noUnusedParameters` checks.

---

## 7. v1.x Incremental Enhancements Index

| Capability | Endpoint / switch | Description |
| :--- | :--- | :--- |
| **Lightweight Agent mode** | `--web-port=0` / `-tags agent_lite` | Disables the standalone `:18888` WebUI; the `agent_lite` build tag does not embed the front-end `dist` assets |
| **Agent event upload** | WS `agent_event` | Remote Agents report Cron failures, SSH brute-force bans and monthly traffic-quota alerts to the master for unified push and persistence in `alert_events` |
| **Multi-node task aggregation** | `GET /api/v1/tasks` / `POST /api/v1/tasks/{id}/cancel?node_id=` | The master merges tasks of the local host and all online remote nodes and routes cancellation to the owning node |
| **Remote backup Cron** | `cron_jobs.node_id` | Backup-type cron jobs of remote nodes are scheduled by the master, which pulls the archive via `fetchRemoteBackupArchive` and uploads it |
| **Remote ACME HTTP-01** | `POST/DELETE /api/v1/agent/acme-challenge` | Issuance and renewal write the challenge file on the remote node referenced by `certificates.issue_node_id`; `syncNodeCerts` runs automatically on reconnect |
| **Structured website editing** | `PUT /api/v1/websites/{id}` | Detects manual edits of the main `.conf` (`409`/`40902`); pass `force_overwrite=true` to snapshot first and then overwrite |
| **Live aggregated Compose logs** | `GET /ws/v1/docker/stacks/{id}/logs` | Streams `docker compose logs -f` from the local host and remote Agents |
| **App template source sync** | `POST /api/v1/apps/templates/sync` | Incrementally imports templates from a remote JSON source (built-in templates are never overwritten); 12 version-locked built-in templates with `env_schema_json` |
| **7 DNS providers** | `dns_accounts.provider` | `cloudflare` / `dnspod` / `tencentcloud` (API 3.0) / `alidns` / `huaweicloud` / `porkbun` / `route53` |
| **Multi-node probes** | `POST /api/v1/agent/monitor-probe` | Set `probe_node_id` on `uptime_monitors` to run HTTP/TCP/Ping probes from a remote node |
| **Prometheus export** | `GET /api/v1/metrics/prometheus` | Exports build info, node metrics, probe status, certificate days left and monthly traffic (API token `read`/`*`) |
| **10 notification channels + TG Bot** | `internal/server/notify` & `tgbot` | Adds WeCom / DingTalk / Feishu / ServerChan / PushPlus / ntfy and a two-way Telegram Bot |
| **SSRF protection** | `proxyhttp.SafeClient` / `block_private_outbound` | `DialContext` blocks cloud-metadata / link-local / unspecified / multicast addresses before connecting (anti DNS rebinding) |
| **Unified Log Center** | `GET /api/v1/logs/{sources,search}`, `GET /api/v1/fleet/logs` | Multi-node log search across Docker containers, systemd (`journalctl`), Nginx logs and Agent logs with level/keyword/time filters and alert deep links |
| **Asset & Cost Reports** | `GET /api/v1/fleet/cost/*` | 12-month spend trends, vendor/group cost breakdowns, renewal calendar with RFC 5545 `.ics` export/subscription, traffic-vs-quota comparison and waste hints |
| **WAF & Access Protection** | `/api/v1/waf/*`, `internal/agentcore/waf` | Per-site `limit_req`/`limit_conn`, global & per-site IP allow/deny, cached country CIDR geo rules, fail2ban/CrowdSec/SSH Guard unified ban list and 403/429/444 hit stats |
| **Cloudflare Integration** | `/api/v1/cloudflare/*`, `internal/server/cloudflare` | Tunnel lifecycle + one-click expose (`cloudflared` via Docker/systemd), DNS batch/search/proxy management, selective & deploy-hook cache purge, Rulesets WAF diff & sync |
| **Podman / Swarm / K3s** | `/api/v1/runtime/*`, `/api/v1/swarm/*`, `/api/v1/k3s/*` | Runtime probing (Docker / Podman rootless/rootful), Swarm services/nodes/tasks/stacks management, and lightweight K3s overview, pod logs, scale/restart, install and `dry-run=server` YAML apply |
| **Bilingual UI, Docs & Wiki** | `scripts/i18n-audit.mjs`, `docs/en/*`, `docs/wiki/*` | Full English UI dictionary with audit script, `README.en.md`, English architecture/release notes, bilingual Wiki sources and GitHub Actions sync workflow |
