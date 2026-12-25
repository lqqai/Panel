**中文** | [English](FAQ.en)

# 常见问题（FAQ）

## 安装与使用

**Panel 支持哪些系统？**
生产安装脚本支持 Linux 的 `amd64` 与 `arm64`，需要 root 与 `systemd`。Windows / macOS 仅用于本地开发联调，详见[开发与贡献](Development-and-Contributing)。

**需要预先安装 Docker、Nginx 或数据库吗？**
不需要。Panel 默认不预装这些组件，用到时在面板里选择引擎与版本一键安装，或纳管已有实例。

**默认端口是多少？能改吗？**
Web UI `18888`、Agent Hub `19999`。安装时用 `--web-port` / `--api-port`（或对应环境变量）修改；已安装的机器重新运行安装脚本并传入新端口即可。注意：已接入的 Agent 的 systemd 单元里写着安装时的 `--master` 地址，改 Hub 端口后需要用新地址重新接入。详见[安装与端口](Install-and-Ports)。

**可以放在反向代理后面、使用纯 HTTP 吗？**
生产环境的 Linux 默认强制 HTTPS。仅在受信任的反向代理环境里，才可通过 `PANEL_ALLOW_HTTP=1` 允许纯 HTTP（见 `docker-compose.yml` 注释）。

**能跑 PHP / WordPress 吗？**
Panel 不内置 PHP-FPM。请使用应用商店里的 WordPress + MariaDB 模板并绑定反向代理，见[应用商店](App-Store)。

**界面有英文吗？**
有，界面支持中英文切换，并支持 PWA 安装与移动端底部快捷栏。

**AI 助手默认用什么模型？**
默认预置 Cloudflare Workers AI 免费源（默认模型 `@cf/openai/gpt-oss-20b`），也可以在设置里添加任意 OpenAI 兼容端点。可通过环境变量 `PANEL_CF_ACCOUNT_ID` / `PANEL_CF_API_TOKEN` 预置 Cloudflare 凭据。默认开启「自动只读」：纯只读的诊断命令自动执行并回传（最多 5 步），修改或高危命令必须经你批准并记入审计。

## 登录与安全

**忘记密码，或触发了 24 小时 IP 黑名单？**
SSH 登录服务器执行 `panel reset-password`（或只解封：`panel reset-blacklist`）。见 [CLI 救援命令](CLI-Rescue)。

**2FA 设备丢了？**
有备用恢复码就用恢复码；没有就在服务器上执行 `panel reset-2fa`。

**忘了安全入口？**
`panel info` 会显示；`panel reset-entrance` 清除或重设。

**如何让朋友只看或只管我的某一台机器 / 某个容器？**
创建自定义角色，并按节点甚至单个容器授权，见[安全加固](Security-Hardening)。

## 运维

**同一个 Telegram Bot Token 能同时给多个程序用吗？**
不能。Telegram 的 `getUpdates` 会与其它轮询程序或 Webhook 冲突并报 409。见[告警与通知](Alerts-and-Notifications)。

**如何接入 Prometheus / Grafana？**
抓取 `GET /api/v1/metrics/prometheus`，使用带 `dashboard:read` 权限的 API Token。

**数据库升级失败怎么办？**
每次 schema 版本升级前会自动执行 WAL checkpoint，并备份到 `<数据目录>/backups/pre-migrate-vN-<ts>.db`；每步迁移在独立 SQL 事务内执行，失败自动回滚。见[故障排查](Troubleshooting)。

**更新失败会怎样？**
`panel update` 会校验 SHA-256，更新前备份数据库与旧二进制，新版本起不来时自动回滚。见[安装与端口](Install-and-Ports)。

**为什么 Docker 部署的面板管不了宿主机防火墙 / systemd？**
容器里的 `panel-server` 在独立的网络与命名空间里。生产环境推荐用一键脚本部署为宿主机服务；需要管宿主机容器，请挂载 `/var/run/docker.sock`。

**节点流量显示 `∞` 是什么意思？**
没有配置月流量配额（留空或 `0`）时默认不限，显示 `∞`。

## 其它

**如何报告安全问题？**
请通过仓库的 GitHub Security Advisories 私下报告，详见 [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md)。

**如何贡献应用模板或代码？**
见[应用商店](App-Store)的“贡献模板”与[开发与贡献](Development-and-Contributing)。

---

**依据**：`README.md`（FAQ、一键安装、AI 助手、Docker 限制）、`CHANGELOG.md`（v1.0.0 流量无限配额、Cloudflare Workers AI、PWA；v1.0.2 AI 自动只读）、`scripts/install.sh`、`internal/server/api/handlers_nodes.go`（Agent 单元中的 `--master`）、`cmd/panel-server/main.go`（`PANEL_ALLOW_HTTP`、救援命令）、`docker-compose.yml`、`SECURITY.md`、`internal/store/store.go`（`pre-migrate`）。
