[中文 CHANGELOG](../../CHANGELOG.md) | **English**

# Release Notes (English Summary)

> **The Chinese [CHANGELOG.md](../../CHANGELOG.md) is the authoritative record.** This page is a condensed English summary of the five most recent versions (v1.0.10 – v1.0.6), grouped by Added / Changed / Fixed / Security. Version numbers and dates match the CHANGELOG. If the two differ, the CHANGELOG wins.

## Unreleased

### Added
- **Unified Log Center**: multi-node log search across Docker containers, systemd (`journalctl`), Nginx logs and Agent logs with keyword, level and time filters, fleet fan-out (`GET /api/v1/fleet/logs`), RBAC redaction and deep links from alerts.
- **Asset & Cost Reports**: new **Cost Report** tab under Nodes with monthly/annual spend trends, vendor/group breakdowns, renewal calendar with RFC 5545 `.ics` export/subscription, traffic-vs-quota comparisons and configurable waste hints.
- **WAF & Access Protection**: per-site Nginx `limit_req`/`limit_conn`, global/site IP allow/deny with self-lockout checks, cached country CIDR geo rules, fail2ban/CrowdSec/SSH Guard unified ban list and 403/429/444 hit stats (see `docs/WAF.md`).
- **Cloudflare Integration**: new **Cloudflare** tab under Network with Vault-sealed accounts, Tunnel lifecycle + `cloudflared` node deploy (Docker/systemd), DNS search/proxy/batch ops, selective & post-deploy cache purge hooks, Rulesets WAF diff & sync (wired to `panel_waf`), plus one-click site Tunnel expose and cache purge modals.
- **Podman / Docker Swarm / K3s (Lightweight)**: runtime probing and switching (Docker / Podman), Swarm services/nodes/tasks/stacks management, and K3s overview, pod logs, deployment scale/restart, one-click install (`cn` mirror aware) and `dry-run=server` YAML apply.
- **i18n, English Docs & Wiki Sources**: added `scripts/i18n-audit.mjs` (`pnpm run i18n:audit`), completed English UI coverage and status page i18n, added `README.en.md`, `docs/en/ARCHITECTURE.md`, `docs/en/RELEASE_NOTES.md`, bilingual `docs/GLOSSARY.md`, `docs/wiki/` sources, `scripts/publish-wiki.sh` and `.github/workflows/wiki-sync.yml`.

## v1.0.10 (2026-12-24)

### Added
- **Zstatic CDN province/city ISP probe quick-pick (`zstaticcdn.com`)**: ships the complete official node directory (**31 province-level + 231 city-level nodes across the three ISPs**).
- New endpoint `GET /api/v1/monitors/zstatic-nodes` with a 30-minute cache, `?refresh=1` online sync and automatic offline fallback.
- New **`+ Province/City ISP Probe`** batch-add dialog under "Ops → Monitors", plus cascading quick-pick inside the new-probe dialog (province-level `IPv4 / IPv6 / dual-stack`; city-level `China Telecom / China Unicom / China Mobile` to fill in a TCPing target in one click).
- **Disk benchmark (master and remote nodes)**: new `POST /api/v1/disks/bench` backed by a pure-Go engine (incompressible pseudo-random data + `fsync` + Linux `FADV_DONTNEED` to drop the page cache). It measures sequential 1M write/read and 4K random read/write (MB/s, IOPS, average latency), with a concurrency lock, virtual-filesystem rejection, free-space validation and automatic temp-file cleanup.
- New **Disk Benchmark** tab under "Host → Disks & Mounts": pick a mount point or custom path, sizes of `128 MB / 256 MB / 512 MB / 1 GB`, 4 KPI cards, an NVMe/SSD/HDD grade tag and a per-session comparison table. Each physical disk in the `S.M.A.R.T.` list also gets a shortcut **Benchmark** button.

### Changed
- The cross-node "Latency Chart" now supports `domain:port` TCPing probes with packet-loss parsing, replaces the native `<select>` with `HeroSelect`, and can append targets from the Zstatic quick-pick.

### Fixed
- Fixed the "Ops → Security & Audit → Intrusion Protection → sshd Security" card being rendered a second time in the top bar, which misaligned the secondary tabs.

## v1.0.9 (2026-12-22)

### Changed
- **Minimal 11-item menu**: the left menu goes from 18 items / 6 groups to 11 items / 4 groups (7 items in Simple Mode): `Overview / Nodes`, `Apps / Websites / Databases`, `Network / Files / Terminal / Host`, `Ops / Settings`.
- Redundant entries removed: the front-end `Runtimes` (Node/Python/Go and Git deploy); `Tools` merged into `Network` (Simple Mode shows the toolbox directly); `Processes / Disks / System` merged into `Host` (`HostHubView`); `Monitors / Backups / Crons / Security & Audit` merged into `Ops` (`OpsHubView`); `sshd Security` moved to `Ops → Security & Audit → Intrusion Protection`.
- Also removed the duplicate `Task History` tab, the `Enroll & Upgrade` tab, the empty `Power Control` page and the duplicate language-switch card in Settings.
- **Layout unification**: the four summary cards on top of `Nodes` share the same font size, spacing and height; `Fleet Resources` uses `HeroSelect` + `ViewportCard` `.panel-table`; the Nginx engine bar on `Websites` only shows on the `Sites` tab; `Databases` merges into one instance table with an engine filter and an engine-picker dialog; `Files` uses the standard `PageToolbar`; `Host` shows kernel tuning and hostname/NTP side by side.
- Global gradients and `HeroTabs` scroll-fade masks removed.

### Added
- **Automatic compatibility for all legacy routes and deep links**: `normalizeRoute` and `useHashSubTab` redirect old bookmarks/links to the new location and the matching sub-tab; the menu preference storage is upgraded to `v2` with automatic migration.

### Fixed
- Fixed the top-bar node dropdown being clipped, the task drawer popping open by default and squeezing the home cards (it is now collapsed by default), and the mobile terminal sizing and quick-key bar overflow.

## v1.0.8 (2026-12-22)

### Added
- **Background update scanner**: 20 seconds after startup and every 30 minutes the master checks the latest Release and caches it (`/api/v1/system/version` responds in milliseconds). It compares versions and, for in-place rebuilds of the same version, build timestamps (`computeHasUpdate`). When a new version appears it pushes one notification through the notification channels and writes an audit record.
- **Update banner** on desktop and mobile: a `de-ai-ui`-style banner below the top bar with a one-click "Go to Update" and per-version dismiss; the front end syncs silently every 10 minutes.
- **iOS-native mobile experience (follows the `de-ai-ui` spec)**: `viewport-fit=cover`, safe-area insets, tap-delay removal, `16px` inputs to avoid auto-zoom, and every `Modal` becomes an **iOS bottom sheet** on phones.
- **Glassmorphism 5-tab mobile UI (auto-enabled below `768px`; desktop unchanged)**: Overview / Apps / Websites / Monitors / More, with a node-switch pill in the top bar, card-flow app management with Action Sheets, upstream 502 detection with one-click HTTPS, 7-day certificate auto-renewal, node probes / do-not-disturb / full-screen mobile WebSSH (40px touch quick-key bar) and an Apple-Settings-style "More" hub.

### Fixed
- Fixed the line wrap in the `Network Throughput` chart title, unified the "Running Services" wording, added `aria-label` to standalone switches, and cleaned up legacy `hub.docker.com` tags.
- Fixed the `HeroTabs` highlight pill misalignment on mobile and `AiDrawer` showing the background in full screen.

## v1.0.7 (2026-12-22)

### Fixed
- **Database install dialog contrast**: the selected "Container / Native host" deployment cards were unreadable (black on black) in light mode; they now use a high-contrast light surface with an outline, so titles, subtitles and the "Recommended / systemd" tags are legible in both themes.
- Unchecked `HeroCheckbox` now has an explicit border and background so it no longer disappears inside light-yellow hint boxes.
- Password managers no longer pop up red markers on the database admin user/password inputs (`autoComplete="off"` / `new-password`, `data-lpignore`, `data-1p-ignore`).

### Added
- **Certificates and websites**: certificate list shows expiry date / days left, an auto-renew switch (7 days before) and automatic multi-node distribution; one-click HTTPS for a site (matches a wildcard certificate or issues in place and binds it), one-click adoption of existing Nginx configs, and reverse-proxy upstream 502 health detection with one-click container restart / AI diagnosis.
- **Container ↔ website linkage and safe upgrades**: the container list shows bound domains and warns when a port change needs the website updated; scheduled update policies (`Notify only` / `Auto upgrade + rollback`), an automatic rollback tag before each upgrade, and one-click rollback.
- **Public multi-node probe page**: `/status/{slug}` is rebuilt as a neutral, Nezha-style probe page (cluster-wide live bandwidth + SVG latency lines, strict masking, CSP-compliant). The top-bar node switcher becomes a rich dropdown (online / flag / CPU / memory / traffic / expiry / offline badges), and a `Sync Upgrade` banner appears when outdated Agents are detected.
- **Alert presets, maintenance silence, `CodeEditor` and mobile WebSSH**: one-click recommended alert bundles and maintenance silence windows; a lightweight code editor (line numbers, syntax highlighting, instant YAML/JSON/Nginx validation) used across configs and file editing; authenticated image/audio/video preview in the file manager; a touch quick-key bar for mobile WebSSH.

### Changed
- `de-ai-ui` polish: simplified Simple Mode home (CPU / memory / disk / network cards only), a neutral L0/L1/L2 grayscale, unified `lucide` stroke width `1.65`, global `tabular-nums`, and geek-mode charts upgraded to smooth Bézier curves with area gradients and a hover crosshair tooltip.
- The `Jenkinsfile` now cleans up old Docker Hub tags after pushing `latest` and `<short_sha>`.

## v1.0.6 (2026-12-22)

### Changed
- **End-to-end responsiveness (no more slow or blank first paint)**: `metrics.Overview()` becomes a zero-blocking in-memory snapshot — static host info is cached at startup, and disk / swap / top processes are refreshed in the background every 6 seconds, so request paths no longer scan `/proc`.
- Remote forward statistics refresh asynchronously and concurrently (`refreshAllForwardStats()` only runs when enabled remote forward rules exist; 15-second cooldown, concurrent 2.5s timeout), removing the 2–25s stall of `GET /api/v1/forwards` on the home page.
- Short caches and connection reuse: Docker Unix-socket connection pool (5s availability cache); short-TTL caches for `FirewallStatus` (10s), web `EngineStatus` (30s) and remote task aggregation (2.5s, timeout tightened to 1.5s), invalidated immediately on writes.
- **HTTP Gzip + HTTP/2**: new `gzipMiddleware` (`sync.Pool` + `BestSpeed`, bypasses WS/SSE/download exports); the Web HTTPS listener enables `h2` ALPN (Agent Hub stays on HTTP/1.1 WebSocket).
- **Front end**: `DashboardView` echoes cached data per node immediately and renders all endpoints concurrently and progressively (Simple Mode skips `/api/v1/forwards`); `api.ts` de-duplicates concurrent GETs to the same path; `Shell.tsx` polling gets a re-entrancy lock and runs at `2s / 8s`.

### Added
- **Simple Mode home rebuilt with four live cards**: the three "What do you want to do?" guide cards are replaced by **CPU, Memory, Disk and Network** cards (core count / load, free space, live up/down rate and monthly traffic progress), with a skeleton screen while loading.

### Fixed
- The home page no longer flashes "Your server desktop is still empty" or false firewall/backup reminders while loading.
