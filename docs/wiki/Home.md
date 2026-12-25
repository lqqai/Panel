**中文** | [English](Home.en)

# Panel Wiki

Panel 是面向**多台 VPS 玩家的集中运维面板**：Go `CGO_ENABLED=0` 单二进制，前端为 React 19 + HeroUI v3（通过 `go:embed` 内置），提供浅色 / 深炭灰双主题。一个主控（`panel-server`）加上若干轻量节点（`panel-agent`），即可在一个界面里管理容器、网站与证书、数据库、文件、备份、告警与通知。

> 本 Wiki 描述的是**当前仓库已实现**的行为。每页末尾的“依据”列出了对应的源码或文档位置；当 Wiki 与 [CHANGELOG](https://github.com/lqqai/Panel/blob/main/CHANGELOG.md) 或源码不一致时，以后者为准。

## 从哪里开始

| 我想…… | 去这里 |
|---|---|
| 5 分钟装好并登录 | [快速开始](Quick-Start) |
| 修改端口、用 Docker 部署、升级或卸载 | [安装与端口](Install-and-Ports) |
| 把更多 VPS 接入同一个面板 | [多节点接入](Multi-Node-Agent) |
| 一键安装 Nextcloud、Gitea、WordPress 等应用 | [应用商店](App-Store) |
| 建站、申请 HTTPS 证书 | [网站与证书](Websites-and-Certs) |
| 管理容器、编辑 Compose | [容器与 Compose](Containers-and-Compose) |
| 做异地备份、整机迁移 | [备份与恢复](Backup-and-Restore) |
| 配置告警与推送渠道 | [告警与通知](Alerts-and-Notifications) |
| 加固面板（2FA、安全入口、RBAC） | [安全加固](Security-Hardening) |
| 忘记密码、被封 IP、2FA 丢失 | [CLI 救援命令](CLI-Rescue) |
| 遇到问题 | [故障排查](Troubleshooting) · [常见问题](FAQ) |
| 参与开发 | [开发与贡献](Development-and-Contributing) |
| 了解正在开发的功能 | [规划与新功能](Roadmap-and-New-Features) |

## 核心能力一览

- **多节点集中运维**：主控 + 出站 WSS 长连接的 Agent，节点无需开放面板业务端口；节点资产（商家、到期、计费、流量配额）与跨节点汇总视图。
- **容器与 Compose**：表单与 `docker-compose.yml` 双向切换、镜像更新检测与一键升级 / 回滚、自动发现并纳管宿主机已有的 Compose 项目。
- **应用商店**：内置 32 个模板，支持远程索引同步与 CasaOS / 1Panel / Compose 导入。
- **网站与证书**：静态站与 OpenResty / Nginx 反向代理，ACME 自动签发与续期，7 家 DNS 服务商。
- **备份与迁移**：Local / S3 / WebDAV / SFTP 存储，可选 AES-256-GCM 加密；口令加密的整机迁移包。
- **告警与通知**：10 种推送渠道，Telegram 支持双向 Bot。
- **安全基线**：Argon2id、TOTP 2FA、隐藏安全入口、登录失败 IP 封禁、自定义角色权限（RBAC）、操作审计。

> 关于 PHP / WordPress：Panel 的网站模块保持轻量，原生仅支持**静态站**与 **OpenResty / Nginx 反向代理**，不内置 PHP-FPM。需要 WordPress 请使用应用商店中的 WordPress + MariaDB 模板。

## 在线演示

仓库 README 提供了一个只读演示环境（`PANEL_DEMO_MODE=1`，屏蔽全部写操作、交互终端与文件浏览），地址与只读账号见 [README](https://github.com/lqqai/Panel#readme)。

---

**依据**：`README.md`、`docs/ARCHITECTURE.md`、`CHANGELOG.md`、`appstore/index.json`（32 个模板）。
