[中文](Alerts-and-Notifications) | **English**

# Alerts and Notifications

The alerting pipeline has three parts: **rules and probes** (produce events) → **notification channels** (deliver them to you) → **silences and presets** (control the noise). You will find it under Operations → Monitors and on the notification-channel settings page.

## Alert rules

| Metric (`metric_type`) | Meaning |
|---|---|
| `cpu` / `mem` / `disk` / `load` | A host resource stays above the threshold for a period of time |
| `node_offline` | A node goes offline |

A rule can target one node or `*` (all nodes) and has a threshold, a duration (default 60 s) and a cooldown (default 1800 s, so you are not spammed). **Alert events** are persisted and can be viewed or cleared on the monitors page. Besides these rules the engine also raises:

- **Node assets**: expiry reminders (lead time is configurable) and monthly traffic-quota warnings (80% / 95%; an empty quota means unlimited and never fires);
- **Containers**: unexpected-exit alerts (including online remote nodes);
- **Certificates**: expiry / renewal failure;
- **Backups and cron jobs**: failure notifications;
- **Security events**: for example SSH brute-force bans;
- **New releases**: a push is sent once when a new version is found, and an audit entry is recorded.

A one-click "recommended alert preset" applies a sensible rule set quickly, and **maintenance silence windows** (`/api/v1/monitors/silences`) mute notifications during maintenance.

## Probes and status pages

- **Uptime probes**: HTTP / TCP / Ping, optionally run from a chosen node, with history (including latency and packet loss). "Province / city three-carrier probes" let you bulk-pick domestic TCPing targets from the built-in Zstatic node directory.
- **Public status page**: `/status/{slug}` serves a sanitized multi-node probe page (CPU / memory / disk / live bandwidth / monthly traffic and recent probe history) that strictly hides IPs, prices and credentials; you choose which nodes to show.
- **Prometheus**: scrape `GET /api/v1/metrics/prometheus` using an API token that has the `dashboard:read` permission.

## Notification channels (10)

| Channel | Notes |
|---|---|
| Telegram | Optional two-way bot (see below) |
| WeCom (`wecom`) | Bot webhook |
| DingTalk (`dingtalk`) | Signing supported |
| Feishu / Lark (`feishu`) | Signature verification supported |
| ServerChan (`serverchan`) | Turbo / ³ |
| PushPlus (`pushplus`) | |
| ntfy | Priority levels supported |
| Bark | iOS push |
| Email (`email`) | SMTP |
| Webhook | Generic HTTP POST |

Each channel subscribes to event categories individually: `alert`, `uptime`, `cert`, `backup`, `security`, `cron` and `ddns`, and offers a **Test** button (`POST /api/v1/notifications/channels/{id}/test`). Channel tokens and secrets are stored encrypted by the credential vault, and the API only returns redacted values.

### Telegram two-way bot

The Telegram channel can enable a two-way bot with one click:

- Read-only commands: `/status`, `/nodes`, `/traffic`, `/containers`, `/alerts`;
- Actions that ask for confirmation: `/restart`, `/start`, `/stop`, `/service`;
- Read-only by default, and you can restrict it to specific `user_id`s.
- One bot token cannot be polled by several programs at once (Telegram's `getUpdates` conflict returns 409).

## AI root-cause analysis

After an alert fires, the configured AI model can analyze the root cause asynchronously (redacted, de-duplicated, at most 12 times per hour) and the result appears in the monitor events area. You can also run "AI analyze" on a container, journal, website, cron job or failed task. Commands the AI suggests are risk-classified (read-only / modifying / dangerous); anything that is not read-only needs your approval and is written to the audit log.

---

**Sources**: `docs/ARCHITECTURE.md` (`alert_rules`, `notify_channels` event subscriptions, the 10-channel list, `monitors` / `status_pages`), `internal/server/alerts/alerts.go` (`cpu` / `mem` / `disk` / `load` evaluation), `internal/server/notify/*.go` (channel-type `case`s), `internal/server/api/server_routes.go` (`/api/v1/monitors/*`, `/api/v1/notifications/*`, `/status/{slug}`), `README.md` (Telegram bot commands, Prometheus FAQ), `CHANGELOG.md` (v1.0.0 alerts / AI root-cause analysis, v1.0.7 alert presets and maintenance silence, v1.0.8 new-version push, v1.0.10 Zstatic probes).
