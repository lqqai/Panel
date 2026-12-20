# Panel

极简黑白风格轻量级 Linux 服务器运维面板（React 19 + HeroUI v3 + Go 1.26 `CGO_ENABLED=0` 单二进制，Web UI `:18888` / Agent Hub `:19999`）。

<p align="center">
  <img src="docs/assets/preview-light.svg" alt="Panel Light Theme Preview" width="49%" />
  <img src="docs/assets/preview-dark.svg" alt="Panel Dark Theme Preview" width="49%" />
</p>

## 核心特性

- **生产默认强制 HTTPS**：Linux 生产环境默认在 `:18888` / `:19999` 启用 TLS（同端口明文 HTTP 自动 `308` 跳转 HTTPS），支持 `panel-acme.crt/.key` 热重载、界面一键签发/续期 Let's Encrypt 域名与短期 IP 证书、或自动 ECDSA P-256 自签名证书。
- **多节点集中运维与闭环协同**：出站 WSS/TLS WebSocket 复用隧道 + SHA-256 指纹固定（`--tls-sha256`），支持 `http_stream` 流式传输、节点令牌轮换、拖拽排序与国家矢量国旗；主控统一聚合远程异步任务与取消、统一调度远程备份 Cron、远程 Agent 反向事件推送（Cron/SSH 防爆破/流量配额）、远程 HTTP-01 ACME 验证与断线重连证书补偿同步、远程容器异常退出告警持久化，以及多前置负载均衡同步。
- **Agent 双模式（独立 WebUI / 轻量纯受控）**：默认可在受控节点开启独立 WebUI (`:18888`)；接入节点时可关闭开关（`--web-port=0`）或使用 `-tags agent_lite` 编译无内嵌前端的轻量受控二进制。
- **全栈运维与高阶工具箱**：Docker 镜像/数据卷/网络全生命周期、Compose 实时聚合日志流（`docker compose logs -f`）、锁死稳定版本且带参数 Schema 的 12 个内置应用模板及远程 JSON 源导入；网站结构化编辑（含主 `.conf` 手改检测与防覆盖预警）、实时日志与 **7 家 DNS 服务商**（Cloudflare / DNSPod / 腾讯云 API 3.0 / 阿里云 / 华为云 / Porkbun / AWS Route 53）；S.M.A.R.T. 与 NFS/SMB/Rclone 挂载、主机系统调优与月流量配额保护、`NodeQuality` / `iperf3` / 网络诊断，以及一键托管 `cloudflared` / `frpc` / `frps` / `realm` / `gost`。
- **统一监控备份与系统安全**：独立「全局备份与恢复中心」（S3 / SFTP v3 / WebDAV / WAL 安全数据库备份 / AES-256-GCM 分块加密）与「拨测监控与告警中心」（支持指定远程探测节点的 HTTP/TCP/Ping Uptime、公开状态页、**Prometheus `/api/v1/metrics/prometheus` 指标导出**、**10 大通知通道** Telegram / Bark / Email / Webhook / 企业微信 / 钉钉 / 飞书 / Server酱 / PushPlus / ntfy 及 **双向 Telegram Bot 运维控制**）；支持 `proxyhttp.SafeClient` 网络层防 DNS Rebinding / 云 Metadata SSRF、SSH 三模式认证、TOFU `known_hosts`、多用户只读 `viewer` RBAC、2FA 备用恢复码、高危操作二次确认头 `X-Confirm-Action: true` 与脱敏审计日志。

## 支持的 Linux 发行版

| 发行版系列 | 包管理器 | 面板服务 & Docker | Web 引擎装/卸 | 系统包 / CVE 修复 | 原生 DB 一键安装 |
| :--- | :--- | :---: | :---: | :---: | :---: |
| Debian 11 / 12 / 13 | `apt` | ✓ | ✓ | ✓ | ✓ |
| Ubuntu 20.04 / 22.04 / 24.04 | `apt` | ✓ | ✓ | ✓ | ✓ |
| RHEL / Rocky / AlmaLinux / CentOS | `dnf` / `yum` | ✓ | ✓ | ✓ | ✓ |
| Alpine Linux | `apk` | ✓ (`openrc`) | ✓ | ✓ | 容器模式 |

> Windows 仅用于本地前后端开发调试（内置 Mock 抽象层），生产部署请使用 Linux（`amd64` / `arm64`）。

## 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/hugqq/Panel/main/scripts/install.sh | sudo bash
```

支持环境变量自定义：
- `PANEL_WEB_PORT=18888`、`PANEL_API_PORT=19999`、`PANEL_DATA_DIR=/opt/panel/data`
- `PANEL_INIT_PASS=...`（未设置时自动生成 128 位随机密码并仅写入 `init_admin.txt` 权限 `0600`，不在日志或 systemd 单元中暴露明文；Vault 主密钥以 `master.key` 权限 `0600` 持久化）
- `PANEL_LOCAL_INSTALL=1`（显式允许安装当前目录或脚本旁的本地 `./panel-server` / `panel-agent` 二进制文件）
- `PANEL_SKIP_CHECKSUM=1`（默认强制校验 `checksums.txt` SHA-256，仅内网自建镜像无校验文件时可跳过）

## Docker Compose 部署主控（可选）

```bash
git clone https://github.com/hugqq/Panel.git && cd Panel
docker compose up -d --build
```

默认暴露 `:18888`（Web UI）与 `:19999`（Agent Hub），数据持久化在 `./data`。

## 一键更新与卸载

```bash
# 一键更新（校验 SHA-256、WAL 安全备份与失败自动回滚，并同步更新 panel-agent 与脚本）
panel update
# 或
curl -fsSL https://raw.githubusercontent.com/hugqq/Panel/main/scripts/update.sh | sudo bash

# 完整卸载（保留 Docker 容器、网站与业务文件）
panel uninstall
# 或保留 /opt/panel/data 数据目录
panel uninstall --keep-data
```

## Prometheus 指标采集

使用带 `read` 或 `*` 作用域的 API Token 拉取标准 OpenMetrics 文本：

```yaml
scrape_configs:
  - job_name: panel
    scheme: https
    metrics_path: /api/v1/metrics/prometheus
    bearer_token: "pnl_live_xxxxxxxx"
    static_configs:
      - targets: ["your-panel-host:18888"]
```

## 常用救援命令（`/usr/local/bin/panel`）

- `panel info`：查看版本、端口、安全入口、镜像区域与 IP 白名单
- `panel version`：查看当前版本与构建架构
- `panel reset-password [新密码]`：重置管理员密码、清空 `ip_blacklist` 并注销现有会话
- `panel reset-2fa`：紧急解除 TOTP 双因素验证
- `panel reset-whitelist`：清空 IP 白名单
- `panel reset-blacklist [ip]`：解除指定 IP 或清空 24 小时登录黑名单
- `panel reset-entrance [code]`：清除或重设隐藏安全入口路径
- `panel reset-https`：清除自定义/DB 绑定的 HTTPS 证书并移除 `panel-acme.crt/.key` 后重置自签名证书（Linux 生产环境仍强制启用 HTTPS；本地开发可设 `PANEL_ALLOW_HTTP=1` 允许 HTTP）

## 本地开发编译

```bash
make all               # 构建前端 + 当前平台 panel-server / panel-agent
make build-linux       # 构建 Linux amd64/arm64 静态二进制
make build-agent-lite  # 构建无内嵌前端的轻量受控 panel-agent-lite
```

本地调试允许 HTTP：`PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server`

## 安全漏洞披露

请勿在公开 Issue 提交安全漏洞，详情参见 [SECURITY.md](SECURITY.md)。
