**中文** | [English](Roadmap-and-New-Features.en)

# 规划与新功能

> **说明**：下述 6 项功能已写入工作区代码与 [CHANGELOG（Unreleased）](https://github.com/lqqai/Panel/blob/main/CHANGELOG.md)，正式版本号与发布日期以 GitHub Release 与 CHANGELOG 为准。

## 已公布的长期路线图

来自仓库 [README](https://github.com/lqqai/Panel#roadmap)：

- 社区远程应用商店持续扩充（目标 100+ 模板；当前内置 32 个，见[应用商店](App-Store)）。
- 更丰富的 AI 自动化诊断剧本与自定义巡检模板。
- 面向第三种语言的多语言独立字典包与按 key 查找改造。

## 新增功能（Unreleased）

### 统一日志中心

- 入口：**运维 → 日志中心**（或从告警列表点击「查看日志」带节点、来源、时间窗深链跳转）。
- 覆盖范围：Docker 容器、systemd (`journalctl`)、Nginx 访问/错误日志、Agent 自身日志，支持跨节点聚合（`GET /api/v1/fleet/logs`）。
- 安全与降级：仅读权限、不拼 shell、只读角色自动脱敏；非 Linux 节点优雅降级返回空与提示。

### 服务器资产与成本报表

- 入口：**节点 → 成本报表**。
- 能力：月度/年度费用趋势、按商家与分组分摊、续费日历及 RFC 5545 `.ics` 导出/只读订阅链接、月流量配额对比与可配置规则的浪费提示。

### WAF 与访问防护

- 入口：**网站 → 防护**（站点级）与 **运维 → 安全审计 → 入侵防护 → 封禁列表**（全局与联动）。
- 能力：Nginx `limit_req`/`limit_conn` 限速、全局与站点 IP/CIDR 允许/拒绝、基于缓存国家 CIDR 的地区屏蔽、fail2ban/CrowdSec/SSH Guard 统一封禁列表与 403/429/444 命中统计。
- 详见仓库文档 `docs/WAF.md`。

### Cloudflare 集成深化

- 入口：**网络 → Cloudflare**，以及 **网站** 列表中的「Tunnel / 清缓存」快捷弹窗。
- 能力：Vault 加密多账号、Tunnel 创建/Ingress 路由/橙云 CNAME/部署 `cloudflared`（Docker/systemd）、DNS 搜索/代理/批量操作、精准清缓存与 Git 部署自动清缓存 Hook、WAF Rulesets 自定义规则差异预览与同步（已接入 `panel_waf` 源）。

### Podman / Docker Swarm / K3s 轻量支持

- 入口：**容器** 页面右上角「运行时」按钮；检测到 Swarm / K3s 后自动出现对应 Tab。
- 能力：Docker / Podman（rootful/rootless）探测与默认运行时切换；Swarm 服务/节点/任务/Stack 管理与扩缩容/重启/部署；K3s 概览、Pod 日志、Deployment 扩缩容/重启、一键安装（支持 `cn` 镜像）与先 `dry-run=server` 预检的 YAML 应用。

### 多语言补全、英文文档与 Wiki

- 新增 `scripts/i18n-audit.mjs`（`pnpm run i18n:audit`）与全站英文覆盖补全（含登录页与公开状态页）。
- 新增 `README.en.md`、`docs/en/ARCHITECTURE.md`、`docs/en/RELEASE_NOTES.md`、`docs/GLOSSARY.md` 中英对照、`docs/wiki/` 双语源与 `.github/workflows/wiki-sync.yml` 同步工作流。
