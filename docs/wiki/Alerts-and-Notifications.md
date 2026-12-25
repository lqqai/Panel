**中文** | [English](Alerts-and-Notifications.en)

# 告警与通知

告警链路由三部分组成：**规则与探测**（产生事件）→ **通知渠道**（送达你）→ **静默与预设**（控制噪音）。入口在「运维 → 监控状态」及通知渠道设置页。

## 告警规则

| 指标（`metric_type`） | 含义 |
|---|---|
| `cpu` / `mem` / `disk` / `load` | 主机资源超过阈值并持续一段时间 |
| `node_offline` | 节点离线 |

每条规则可指定节点（`*` 表示全部节点），并设置阈值、持续时长（默认 60 秒）与冷却时间（默认 1800 秒，避免重复轰炸）。**告警事件**会持久化，可在监控页查看、清空。除这些规则外，引擎还会产生：

- **节点资产**：到期提醒（提前天数可配置）与月流量配额预警（80% / 95%，留空配额即无限不触发）；
- **容器**：异常退出告警（覆盖在线远程节点）；
- **证书**：到期 / 续期失败；
- **备份与计划任务**：失败通知；
- **安全事件**：如 SSH 防爆破封禁；
- **新版本**：发现新版本时推送一次并记录审计。

一键「推荐告警套装」可快速套用常用规则；**维护静默窗口**（`/api/v1/monitors/silences`）可在维护期间屏蔽通知。

## 拨测与状态页

- **Uptime 拨测**：HTTP / TCP / Ping，可指定从哪个节点发起探测，保留历史记录；历史曲线含延迟与丢包。「省市三网拨测」可从内置的 Zstatic 节点目录里批量选择国内省 / 市三网 TCPing 目标。
- **公开状态页**：`/status/{slug}` 提供脱敏的多节点探针页（CPU / 内存 / 磁盘 / 实时网速 / 月流量与最近拨测历史），严格隐藏 IP、价格与凭据，可选择展示哪些节点。
- **Prometheus**：抓取 `GET /api/v1/metrics/prometheus`，使用具备 `dashboard:read` 权限的 API Token。

## 通知渠道（10 种）

| 渠道 | 说明 |
|---|---|
| Telegram | 支持双向 Bot（见下） |
| 企业微信（`wecom`） | 机器人 Webhook |
| 钉钉（`dingtalk`） | 支持加签 |
| 飞书 / Lark（`feishu`） | 支持签名校验 |
| Server酱（`serverchan`） | Turbo / ³ |
| PushPlus（`pushplus`） | |
| ntfy | 支持优先级 |
| Bark | iOS 推送 |
| 邮件（`email`） | SMTP |
| Webhook | 通用 HTTP POST |

每个渠道可单独订阅事件类别：`alert`、`uptime`、`cert`、`backup`、`security`、`cron`、`ddns`，并提供「测试」按钮（`POST /api/v1/notifications/channels/{id}/test`）。渠道的 Token / 密钥由凭据保险箱加密保存，接口只返回脱敏内容。

### Telegram 双向 Bot

在 Telegram 渠道上可一键开启双向 Bot：

- 只读命令：`/status`、`/nodes`、`/traffic`、`/containers`、`/alerts`；
- 带二次确认的操作：`/restart`、`/start`、`/stop`、`/service`；
- 默认只读，并可限定允许的 `user_id`。
- 同一个 Bot Token 不能同时被多个程序轮询（Telegram `getUpdates` 冲突会报 409）。

## AI 根因分析

告警触发后可异步调用已配置的 AI 模型做根因分析（脱敏、去重、每小时最多 12 次），结果显示在监控事件区；也可以对容器、journal、网站、计划任务与失败任务一键「AI 分析」。AI 给出的命令按风险分级（只读 / 修改 / 高危），非只读命令必须经你批准并记入审计。

---

**依据**：`docs/ARCHITECTURE.md`（`alert_rules`、`notify_channels` 订阅事件、10 通道列表、`monitors` / `status_pages`）、`internal/server/alerts/alerts.go`（`cpu` / `mem` / `disk` / `load` 判定）、`internal/server/notify/*.go`（渠道类型 `case`）、`internal/server/api/server_routes.go`（`/api/v1/monitors/*`、`/api/v1/notifications/*`、`/status/{slug}`）、`README.md`（Telegram Bot 命令、Prometheus FAQ）、`CHANGELOG.md`（v1.0.0 告警 / AI 根因分析、v1.0.7 告警预设与维护静默、v1.0.8 新版本推送、v1.0.10 Zstatic 拨测）。
