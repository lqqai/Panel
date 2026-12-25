# Panel

**中文** | [English](README.en.md)

面向**多台 VPS 玩家的集中运维面板** — 柔和护眼的深炭灰/极简浅色双主题，React 19 + HeroUI v3 + Go `CGO_ENABLED=0` 单二进制（Web UI `:18888` / Agent Hub `:19999`）。

> **在线只读演示（Read-Only Sandbox）**  
> 演示地址：[http://94.16.105.240](http://94.16.105.240) ｜ 只读账号：`demo` ｜ 密码：`DemoPanel123!`（登录页支持「一键登录演示」）  
> 演示环境运行在非 root `systemd` 沙箱中，`PANEL_DEMO_MODE=1` 强制屏蔽全部写操作、交互终端、文件浏览与敏感接口，仅用于功能展示。

<p align="center">
  <img src="docs/assets/preview-dark.png" alt="Panel Dark Dashboard" width="49%" />
  <img src="docs/assets/preview-light.png" alt="Panel Light Dashboard" width="49%" />
</p>

<p align="center">
  <img src="docs/assets/preview-fleet.png" alt="Multi-Node Fleet & Assets" width="49%" />
  <img src="docs/assets/preview-appstore.png" alt="App Store 32+ Templates" width="49%" />
</p>

<p align="center">
  <img src="docs/assets/preview-files.png" alt="Dual-Pane File Manager" width="49%" />
  <img src="docs/assets/preview-tools.png" alt="Tools & Diagnostics" width="49%" />
</p>

## 为什么选择 Panel？

| 维度 | 宝塔 / 1Panel | 哪吒监控 | **Panel** |
|---|---|---|---|
| 多台 VPS 集中管理 | 偏单机 | 监控为主，弱运维 | **主控 + Agent Hub 双向运维 + 跨节点汇总视图** |
| 资产管理（到期/费用/流量） | 无 | 仅基础探针 | **到期提醒、月费/年费折算、流量配额保护、分组标签** |
| 网络 / 隧道 / 测速 | 弱 | 弱 | **内置 NodeQuality / iperf3 / 端口转发 / WireGuard / frp / realm / gost** |
| PT / 影音生态 | 弱 | 无 | **内置 qBittorrent Seedbox 调优、Vertex、Emby + 115 套件** |
| 通知与移动运维 | 通用告警 | 单向通知 | **企微/钉钉/飞书/Server酱/PushPlus/ntfy/Bark/TG 双向操作 Bot** |
| 权限与安全 | 偏基础 | 单用户 | **自定义角色矩阵、按节点/容器授权、强制 HTTPS、2FA、审计** |

## 核心亮点

- **节点资产管理与跨节点视图**：记录每台机器的商家、分组、到期时间、计费周期、续费价格、月流量配额与重置日（留空或 `0` 默认无限 `∞`），提供总月费折算、到期预警与跨节点流量告警；「跨节点汇总」一屏查看全部在线节点的容器、网站、证书与告警，支持节点 `Commit SHA` 对比与 **「仅升级落后节点」**、按分组批量执行指令和下发 Compose。
- **容器 Compose 双向编辑与自动纳管**：创建/编辑/复用容器支持表单 ↔ `docker-compose.yml` 双向无损切换、镜像更新检测与一键拉新重建；自动扫描宿主机外部 Docker Compose 项目并一键纳管编辑。
- **远程应用商店（32+ 内置模板）**：支持 `appstore/index.json` 远程在线同步、CasaOS / 1Panel / Compose 一键导入转表单，离线内置兜底；表单化填写参数（服务端自动生成随机密钥、端口冲突检测），支持安装时可选一键绑定域名反向代理并自动签发证书、一键升级（自动升级前备份 + 失败回滚）及一键备份到备份中心。
- **小白 / 极客双模式与可定制大菜单**：默认 **小白模式** 聚焦网站、容器、数据库、工具与通俗化健康总览/建站 3 步提醒（隐藏晦涩指标）；一键切换 **极客模式** 解锁完整监控图表与多节点高级工具；放大加宽左侧菜单并支持按模式独立拖拽排序与显隐。
- **可执行 AI 悬浮助手（自动只读诊断闭环）**：默认接入 Cloudflare Workers AI 免费源（`@cf/openai/gpt-oss-20b`），单行清爽悬浮窗支持完整 Markdown 渲染（含嵌套行内代码、表格、代码块复制）与多会话历史持久化；默认开启「自动只读」——纯只读诊断命令自动执行并回传分析（最多 5 步），修改/高危命令暂停等待批准并记录审计。
- **Tsubasa / Hysteria 2 与多标签 WebSSH**：内置 Tsubasa 与 Hysteria 2 一键托管，支持扫码导入二维码、一键放行对应 UDP 防火墙端口与 `yamabiko.toml` 导出；WebSSH 支持多标签页并发保持多个本机与远程会话。
- **细粒度权限与安全基线**：预置 `admin` / `operator` / `viewer` 三种角色并支持自定义权限矩阵，可按节点甚至单个容器授权（分享单台机器给朋友或合租伙伴）；默认强制 HTTPS、Argon2id、TOTP 2FA + 备用恢复码、隐藏安全入口、SSH 防爆破自动封禁、TOFU `known_hosts`、高危操作 `X-Confirm-Action: true`。
- **Git 部署发布流水线**：配合 Node / Python / Go / 静态运行时，支持 HTTPS Token / 自动生成 Ed25519 部署密钥、GitHub / Gitea / GitLab 验签 Webhook、原子 `current` 软链切换、受管 `systemd` 服务、健康检查失败自动回滚与历史版本一键回滚。
- **本土化推送与 Telegram Bot 双向运维**：内置 Telegram、企业微信、钉钉（支持加签）、飞书/Lark（支持签名）、Server酱（Turbo/³）、PushPlus、ntfy、Bark、SMTP 与 Webhook；Telegram 通道支持一键开启双向 Bot（`/status`、`/nodes`、`/traffic`、`/containers`、`/alerts`、二次确认的 `/restart`/`/start`/`/stop`/`/service`），默认只读并可限定 `user_id`。
- **移动端与 PWA 体验**：支持 PWA 安装与移动端底部快捷栏、卡片化告警视图。

> **关于建站与 PHP / WordPress 定位说明**：Panel 聚焦多 VPS 集中运维，网站模块保持轻量，原生仅支持**静态站**与 **OpenResty / Nginx 反向代理**，不内置原生 PHP-FPM 环境。如需运行 **WordPress 等 PHP 应用**，请直接使用应用商店内置的 **WordPress + MariaDB Docker 模板**一键部署并绑定反向代理；Node.js / Python / Go / 前端静态项目推荐使用「运行环境与部署 → Git 部署」。

## 一键安装

```bash
# 默认安装（终端交互模式下可自定义 Web / Hub 端口，回车使用默认 18888 / 19999）
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash

# 通过参数自定义端口（加 -y / --non-interactive 可跳过交互提示）
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash -s -- --web-port 28888 --api-port 29999 -y
```

支持环境变量自定义：
- `PANEL_WEB_PORT=18888`、`PANEL_API_PORT=19999`、`PANEL_DATA_DIR=/opt/panel/data`
- `PANEL_NON_INTERACTIVE=1`（跳过交互式端口提示）
- `PANEL_INIT_PASS=...`（未设置时自动生成 128 位随机密码并写入 `init_admin.txt`，权限 `0600`）
- `PANEL_LOCAL_INSTALL=1`（允许安装当前目录本地 `./panel-server` / `panel-agent`）
- `PANEL_SKIP_CHECKSUM=1`（默认强制校验 SHA-256，仅内网自建镜像可跳过）
- `PANEL_LOG_LEVEL=info`、`PANEL_LOG_FORMAT=text|json`（结构化日志配置）

### Docker Compose 部署（可选，免编译开箱即用）

官方多架构镜像（`linux/amd64` / `linux/arm64`）自动发布至 GHCR 与 Docker Hub：
- GHCR：`ghcr.io/lqqai/panel:latest`
- Docker Hub：`lqqai/panel:latest`

```bash
docker compose up -d
```

> **容器化运行限制说明**：Docker 部署的 `panel-server` 默认处于独立网络与命名空间内，无法直接管理宿主机的 `systemd` 服务、宿主机防火墙（ufw/iptables）、物理磁盘 S.M.A.R.T. 与 `/etc/fstab`；如需管理宿主机容器可按 `docker-compose.yml` 注释挂载 `/var/run/docker.sock`。生产环境推荐通过一键脚本部署为宿主机服务。

## 更新、卸载与救援命令

```bash
panel update                 # 校验 SHA-256、自动备份与失败回滚
panel uninstall              # 完整卸载（加 --keep-data 保留数据）
panel info                   # 查看版本、端口、安全入口与白名单
panel reset-password [新密码] # 重置管理员密码并清空登录黑名单
panel reset-2fa              # 紧急解除 2FA
panel reset-entrance [code]  # 清除或重设隐藏安全入口
panel reset-https            # 重置为自签名证书
```

## 本地开发

**Linux / macOS**：
```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build
cd ..
go vet ./... && go test -race -count=1 ./...
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

**Windows (PowerShell 5.1)**：
```powershell
cd frontend; pnpm install --frozen-lockfile; pnpm run lint; pnpm test; pnpm run typecheck; pnpm build
cd ..
go vet ./...; go test -count=1 ./...
$env:PANEL_ALLOW_HTTP="1"; go run ./cmd/panel-server
```

## FAQ

- **忘记密码或触发 24h IP 黑名单？** SSH 登录服务器执行 `panel reset-password` 或 `panel reset-blacklist`。
- **同一个 Telegram Bot Token 能同时给多个程序用吗？** 不能，Telegram `getUpdates` 会与其它轮询程序或 Webhook 冲突（报错 409）。
- **如何接入 Prometheus / Grafana？** 抓取 `GET /api/v1/metrics/prometheus`（使用带 `dashboard:read` 权限的 API Token）。
- **数据库升级失败怎么办？** 每次 schema 版本升级前会自动执行 WAL checkpoint 并备份到 `data/backups/pre-migrate-vN-<ts>.db`，每步迁移在独立 SQL 事务内执行，失败自动回滚。

## 文档索引

- 架构说明：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- OpenAPI 规范：[docs/openapi.yaml](docs/openapi.yaml)
- 术语表：[docs/GLOSSARY.md](docs/GLOSSARY.md)
- 应用商店模板提交指南：[appstore/README.md](appstore/README.md)
- 贡献指南：[CONTRIBUTING.md](CONTRIBUTING.md)
- 公开只读 Demo 部署与录屏指南：[docs/DEMO.md](docs/DEMO.md)
- 安全策略：[SECURITY.md](SECURITY.md)

## Roadmap

- 社区远程应用商店持续扩充（目标 100+ 模板）
- 更丰富的 AI 自动化诊断剧本与自定义巡检模板
- 面向第三种语言的多语言独立字典包与按 key 查找改造
