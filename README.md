<div align="center">

# Panel

**多 VPS 集中运维面板 · 单二进制 · 零外部依赖 · AI 原生 · 插件可扩展**

[English](README.en.md) · [在线演示](http://94.16.105.240) · [公开探针大屏](http://94.16.105.240/probe) · [官方插件市场](https://github.com/lqqai/panel-marketplace)

<p>
  <a href="https://github.com/lqqai/Panel/releases"><img src="https://img.shields.io/github/v/release/lqqai/Panel?style=flat-square&color=0b0b0c" alt="Release" /></a>
  <a href="https://github.com/lqqai/Panel/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/lqqai/Panel/ci.yml?branch=main&style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-1.26%20%7C%20CGO__ENABLED%3D0-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-19%20%7C%20Vite%208-18181b?style=flat-square&logo=react&logoColor=61dafb" alt="Frontend" />
  <a href="https://github.com/lqqai/panel-marketplace"><img src="https://img.shields.io/badge/Marketplace-14%2B%20Plugins-059669?style=flat-square" alt="Plugin Marketplace" /></a>
  <img src="https://img.shields.io/badge/Probe-6.5%20MB-2563eb?style=flat-square" alt="panel-probe" />
  <img src="https://img.shields.io/github/license/lqqai/Panel?style=flat-square&color=52525b" alt="License" />
</p>

</div>

---

> **在线只读演示**：[http://94.16.105.240](http://94.16.105.240) ｜ 账号 `demo` ｜ 密码 `DemoPanel123!`（支持一键登录，`PANEL_DEMO_MODE=1` 沙箱拦截全部写操作与敏感接口）

<p align="center">
  <img src="docs/assets/preview-dark.png" alt="Panel Dark Dashboard" width="49%" />
  <img src="docs/assets/preview-light.png" alt="Panel Light Dashboard" width="49%" />
</p>

<p align="center">
  <img src="docs/assets/preview-fleet.png" alt="Multi-Node Fleet & Assets" width="49%" />
  <img src="docs/assets/preview-appstore.png" alt="App Store Templates" width="49%" />
</p>

## 核心亮点

- **极致轻量三档端侧**：主控 / Agent / **零 SQLite 探针 `panel-probe`（6.54 MB）**，256M 小内存 VPS 无压力运行；前端基于 Vite 8 + Rolldown，主入口仅 `208 kB`。
- **公开探针大屏 (`/probe`)**：独立免登录展示地区国旗、实时速率、延迟/丢包微折线图与月流量进度条，支持 `?embed=1` 嵌入博客（自动屏蔽 IP、账单与敏感字段）。
- **CI/CD 零停机部署**：GitOps 流水线 + **DockerHub / GHCR Webhook**（HMAC 验签）驱动容器 `rolling` / **`blue_green` 蓝绿健康检查切换**，失败自动回滚到上一镜像 Digest。
- **插件化架构与官方插件市场**：内置 9 大模块开关实时控制界面（K3s / Swarm / ZFS+PVE 默认按需开启），原生对接独立仓库 **[lqqai/panel-marketplace](https://github.com/lqqai/panel-marketplace)**，首批提供 **14 款声明式工具包**（NextTrace、融合怪 Go、IPQuality、全球 DoH DNS 传播、Rathole、sing-box、NetBird、RustDesk、SafeLine、CrowdSec、Caddy+Coraza、Rclone、磁盘大文件分析器、Endlessh）及 Go HTTP/HMAC Webhook 外部扩展模板。
- **多云灾备与企业级安全**：支持 **S3 IAM Role（EC2 IMDSv2 / EKS IRSA）/ Env / GCP Metadata 免静态密钥**、Multipart 分片、Restic/Kopia 增量、主控 DR 冷备与 **备份前磁盘余量预检**；内置 Passkey、OIDC/LDAP SSO、细粒度节点/容器 RBAC、WebSSH Asciicast 录像回放、L7 OWASP WAF 与 RFC 5424 SIEM。
- **AI 原生运维闭环**：内联 **可执行运维计划卡片（风险定级 → 人工批准 → 执行流回传继续分析）**，内置统一 AI Gateway（`pnl_ai_...`）、本地 Ollama/vLLM 探测与标准 **MCP Server**（`/api/v1/mcp`）。

## 一键安装

```bash
# Linux 宿主机（推荐）
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash

# 自定义端口与无交互安装
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash -s -- --web-port 28888 --api-port 29999 -y
```

```bash
# Docker Compose（多架构镜像 ghcr.io/lqqai/panel:latest）
docker compose up -d
```

## 插件市场

官方声明式工具包与扩展注册中心已独立维护于 **[github.com/lqqai/panel-marketplace](https://github.com/lqqai/panel-marketplace)**，Panel 默认自动同步以下索引，也支持添加任意第三方或私有源：

```text
https://raw.githubusercontent.com/lqqai/panel-marketplace/main/index.json
```

## 常用对比

| 维度 | 1Panel / 宝塔 | Coolify / Dokploy | 哪吒 / Komari | **Panel** |
| :--- | :---: | :---: | :---: | :---: |
| 多 VPS 集中运维 + 资产账单 | 弱 | 偏单 PaaS | 仅探针 | **完整闭环** |
| 公开探针大屏（可嵌入） | 无 | 无 | 强 | **内置 `/probe`** |
| 蓝绿 Webhook + Digest 回滚 | 弱 | 强 | 无 | **内置** |
| 穿透组网 + L7 WAF + 零信任 | 弱 | 偏反代 | 无 | **内置** |
| AI 计划闭环 + MCP + Gateway | 弱 | 基础 MCP | 无 | **全套原生** |
| 独立插件市场 + 单二进制 | 重 / 多依赖 | 重 | 弱 | **6.5MB 探针 + Git 市场** |

## 救援命令

```bash
panel update                  # 校验 SHA-256 在线更新（自动备份与回滚）
panel info                    # 查看版本、端口与安全入口
panel reset-password [新密码] # 重置管理员密码并解封黑名单
panel reset-2fa               # 紧急解除 2FA
panel uninstall --keep-data   # 卸载并保留数据
```
