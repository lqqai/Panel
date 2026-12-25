[中文](Roadmap-and-New-Features) | **English**

# Roadmap and New Features

> **Note**: the 6 features below are implemented in the repository and listed under **Unreleased** in [CHANGELOG.md](https://github.com/lqqai/Panel/blob/main/CHANGELOG.md). Final version numbers and dates follow GitHub Releases and the CHANGELOG.

## Published Long-Term Roadmap

From the repository [README](https://github.com/lqqai/Panel#roadmap):

- Keep growing the community remote App Store (target: 100+ templates; 32 are built in today, see [App Store](App-Store.en)).
- Richer AI automated-diagnosis playbooks and custom inspection templates.
- Independent dictionary packs and key-based lookup for a third UI language.

## Newly Implemented Features (Unreleased)

### Unified Log Center

- Location: **Ops → Logs** (or click **View Logs** on any alert event for a deep link with node, source and time window).
- Sources: Docker containers, systemd (`journalctl`), Nginx access/error logs and Agent logs, with cross-node aggregation (`GET /api/v1/fleet/logs`).
- Guardrails: read-only, argv-based execution, secret redaction for viewer roles, graceful degradation on non-Linux nodes.

### Asset & Cost Reports

- Location: **Nodes → Cost Report**.
- Features: monthly/annual spend trends, vendor/group cost breakdowns, renewal calendar with RFC 5545 `.ics` export/subscription, traffic-vs-quota comparisons and configurable waste hints.

### WAF & Access Protection

- Location: **Websites → Guard** (per-site) and **Ops → Security → Intrusion Protection → Ban List** (global & engines).
- Features: Nginx `limit_req`/`limit_conn`, global & per-site IP/CIDR allow/deny, cached country CIDR geo rules, unified fail2ban/CrowdSec/SSH Guard ban list and 403/429/444 hit stats.
- Details: `docs/WAF.md`.

### Cloudflare Integration

- Location: **Network → Cloudflare**, plus quick **Tunnel** / **Purge** actions on the **Websites** table.
- Features: Vault-sealed multi-account tokens, Tunnel lifecycle + ingress + proxied CNAME + `cloudflared` node deploy (Docker/systemd), DNS search/proxy/batch ops, selective & post-deploy cache purge hooks, and Rulesets WAF diff preview & sync (wired to `panel_waf`).

### Podman / Docker Swarm / K3s (Lightweight)

- Location: **Runtime** button on **Containers**; **Swarm** and **K3s** tabs appear automatically when detected.
- Features: Docker / Podman (rootful/rootless) detection & default runtime switching; Swarm services/nodes/tasks/stacks management; K3s overview, pod logs, deployment scale/restart, one-click install (`cn` mirror aware) and `dry-run=server` YAML apply.

### English i18n, Docs & Wiki

- Added `scripts/i18n-audit.mjs` (`pnpm run i18n:audit`) and completed English UI coverage (including login and public status pages).
- Added `README.en.md`, `docs/en/ARCHITECTURE.md`, `docs/en/RELEASE_NOTES.md`, bilingual `docs/GLOSSARY.md`, bilingual `docs/wiki/` sources and `.github/workflows/wiki-sync.yml`.
