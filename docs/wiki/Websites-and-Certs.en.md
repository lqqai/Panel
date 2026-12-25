[中文](Websites-and-Certs) | **English**

# Websites and Certificates

Panel's website module is intentionally lightweight. It natively supports **static sites** and **OpenResty / Nginx reverse proxies** (site types `proxy` / `static` / `custom` in the database). There is **no built-in PHP-FPM**: to run WordPress or other PHP apps, install the WordPress + MariaDB template from the [App Store](App-Store.en) and expose it through a reverse-proxy site. For Node.js / Python / Go / static front-end projects, use "Runtimes and Deploy → Git deploy".

## Creating a site

1. **Install a web engine**: Panel does not pre-install Nginx / OpenResty. Under **Websites**, pick an engine (`nginx` or `openresty`) and a version to install on demand — or uninstall it again. Existing Nginx configurations can be scanned and adopted (`discovered` / `adopt`).
2. **Create the site**: enter domains, type (reverse proxy / static site / custom config), upstream address or root directory, and whether to enable WebSocket, HTTP/2 and so on. Panel generates and validates the vhost.
3. **Point the domain**: in beginner mode the 3-step wizard reads the ports of running containers to prefill the upstream, shows an A-record cheat sheet for Cloudflare / Alibaba Cloud / Tencent Cloud, and can open `80/443` with one click.
4. **Enable HTTPS**: a site can turn on HTTPS in one click — Panel first looks for a matching wildcard certificate and otherwise issues one in place and binds it.

## Configuration safety nets

- A snapshot is taken before every change (the latest 5 versions are kept) and can be rolled back with one click; after writing, `nginx -t` validates the result and Panel rolls back automatically if it fails.
- Custom snippets go to `panel-extra/*.extra.conf`; if the main `.conf` was edited by hand, Panel warns and avoids overwriting it.
- Reverse-proxy sites get an **upstream 502 health check** with one-click container restart and AI troubleshooting.
- **Anti-scan protection**: with the default catch-all block enabled, requests for unbound hosts get `return 444` and TLS handshakes use `ssl_reject_handshake on`, so scanning the public IP does not reveal your certificate domains.
- Access logs can be viewed live and cleared; per-site security options are available in the site details.

## HTTPS certificates (ACME)

| Item | Details |
|---|---|
| Issuance | ACME automatic issuance (`/api/v1/certs/issue`) with **DNS-01** (wildcards supported) or **HTTP-01** validation; existing certificates can also be uploaded |
| CAs | Let's Encrypt and ZeroSSL (EAB configurable for the latter) |
| DNS providers | Cloudflare, DNSPod, Alibaba Cloud DNS (`alidns`), Tencent Cloud (`tencentcloud`), Huawei Cloud (`huaweicloud`), Porkbun, AWS Route 53 — 7 in total |
| Auto-renewal | Auto-renewal can be toggled per certificate and renews 7 days before expiry |
| Multi-node | Remote nodes support remote HTTP-01 validation; certificates can be synced to selected nodes and are re-synced automatically after a node reconnects |
| Display | The list shows expiry date, days remaining and renewal status |

Private keys are stored encrypted by the credential vault (AES-256-GCM); the API never returns them in clear text.

## HTTPS for the panel itself

On production Linux the panel's Web port and the Agent Hub always use TLS: a self-signed certificate is generated on first start. In **Settings** you can upload a certificate or issue an ACME certificate for the panel's domain (`/api/v1/settings/tls/*`). Certificates are hot-reloaded, no restart required. If something goes wrong with the certificate, [`panel reset-https`](CLI-Rescue.en) clears it and falls back to self-signed.

> When an agent connects by public IP it pins the self-signed certificate fingerprint; with a domain and an ACME certificate the domain certificate is returned based on SNI. See [Multi-Node Agent](Multi-Node-Agent.en).

## DDNS and DNS records

Panel reuses the same DNS provider accounts for **DDNS** scheduling (`/api/v1/ddns`): it can detect the current public IP and update records periodically.

---

**Sources**: `README.md` (website scope, PHP / WordPress note), `docs/ARCHITECTURE.md` (site types, `default-block`, config snapshots, certificate / ACME account schema, DNS providers), `internal/server/api/server_routes.go` (`/api/v1/websites/*`, `/api/v1/certs/*`, `/api/v1/ddns*`, `/api/v1/settings/tls*`), `internal/server/acme/acme.go` (DNS provider `case` list), `CHANGELOG.md` (v1.0.0 `panel-extra`, `nginx -t` rollback, remote HTTP-01; v1.0.7 one-click HTTPS, 7-day auto-renewal, 502 detection; v1.0.3 site wizard), `cmd/panel-server/main.go` (TLS hot reload and self-signed certificate).
