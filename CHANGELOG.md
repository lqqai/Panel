# Changelog

## v1.0.15 (2026-12-27)

- **公开多节点探针大屏 (`/probe`)**：新增独立免登录实时探针大屏（地区国旗、实时 Rx/Tx 速率、延迟/丢包 SVG 微折线图、月流量进度条、搜索与分组筛选），严格屏蔽 IP / 账单 / 密钥；支持 `?embed=1` iframe 嵌入博客（独立 `/probe/app.js` 严格遵循 `script-src 'self'`）；后台「运维 → 监控状态 → 公开状态页」内建可视化配置与嵌入代码复制。
- **CI/CD Registry Webhook 与零停机蓝绿更新**：新增 `container_webhooks` 表与 `/api/v1/public/registry-webhook/{token}` 公开端点，支持 DockerHub、GHCR（HMAC `X-Hub-Signature-256` 验签）及通用 JSON 触发容器 `rolling` / `blue_green` 预检健康切换与失败自动回滚到上一镜像 Digest。
- **S3 IAM Role / Workload Identity 与备份前磁盘预检**：纯标准库支持 AWS EC2 IMDSv2、EKS IRSA STS `AssumeRoleWithWebIdentity`、Env 与 GCP Metadata 免静态密钥；归档前自动校验数据与临时目录可用空间（`GET /api/v1/backups/preflight`）。
- **插件化生态与独立官方市场 `lqqai/panel-marketplace`**：
  - 9 大内置模块开关全链路接通前后端 UI（`orchestrator_k3s` / `orchestrator_swarm` / `storage_adv` 默认关闭按需开启）。
  - 外部扩展补齐 SSRF 安全 `/health` Ping 探测、HMAC-SHA256 签名 `/events` 异步派发与管理员安全代理转发。
  - 原生对接独立官方市场仓库 **[lqqai/panel-marketplace](https://github.com/lqqai/panel-marketplace)**（14 款声明式工具包：NextTrace / 融合怪 Go / IPQuality / 全球 DoH DNS 传播 / Rathole / sing-box / NetBird / RustDesk / SafeLine / CrowdSec / Caddy+Coraza / Rclone / 磁盘大文件分析器 / Endlessh），支持多第三方源同步。
- **内置诊断、磁盘分析、网络重组与架构瘦身**：
  - 新增全球 5-DoH 并发 DNS 传播检查、`nexttrace` 诊断与交互式 `ncdu/duf` 目录占用树（`/api/v1/disks/analyze-tree`）。
  - 网络域由 8 个主 Tab 精简为 **5 个**（接口流量 / 穿透转发 / 虚拟组网 / 防火墙 / Cloudflare），移除重复 `cloudflared` 卡片并完整兼容旧深链。
  - 外置 `QBManifest` 34 条哈希至 `qb_manifest.json`（`//go:embed`）；拆解 3 个后端巨型 handler 与 5 个前端巨型视图；补全小白模式（网络/运维）并上线 AI 内联可执行计划卡片 `AiActionPlanCard`。
  - `docs/openapi.yaml` 同步至 **530** 条 REST 路由；精炼焕新带徽章 `README.md`。

## v1.0.14 (2026-12-27)

- **全局加载体验重构**：
  - 移除空白画布 + 左上角 `加载中...` 占位，统一引入顶部 2px 纯单色不确定进度条（`.panel-top-progress`，延迟 90ms 淡入防闪烁，支持 `prefers-reduced-motion`）。
  - 新增按页面结构匹配的 `PageLoadingSkeleton`（`table` / `dashboard` / `terminal` / `split` 四种变体）、`SubViewLoadingSkeleton` 与品牌冷启动页 `AppBootSplash`（`PanelLogo` + 细长单色轨道）。
  - 升级 `LoadingCard` 为错落宽度的多列表格骨架，并在侧边栏悬停/聚焦/触摸时自动预加载目标路由块，减少切页等待。
- **前端工具链与依赖升级**：
  - 升级至 `vite@8.4.6`（迁移至 Rolldown 原生 `rolldownOptions.output.codeSplitting.groups`）、`@vitejs/plugin-react@6.4.0`、`@xterm/xterm@6.0.0`、`lucide-react@1.96.0`、`typescript-eslint@8.77.0`、`globals@17.15.1`（`typescript` 保持 `^6.0.3` 以兼容 `typescript-eslint` 与 AST 工具脚本）。
  - 生产构建耗时缩短至 ~1.1s，主入口包体积由 464 KB 降至 **208.51 kB**（gzip `59.13 kB`）。
- **稳定性与规范修复**：
  - 包含 `nav.ts` 延迟切换标签回调的 `window` 存在性防护与 `dbclient/browser.go` 冗余 `fmt.Sprintf` 清理。

## v1.0.13 (2026-12-27)

- **Schema v8 & v9 全量架构与功能升级**：
  - **备份与灾备闭环**：修复 `compose_stacks` 表名引用与 `docker_volume` / `compose` 恢复路径，新增跨节点异机恢复（`target_node_id`）、备份完整性校验（`/verify`）、纯 Go AWS SigV4 **S3 Multipart 分片上传**（突破 4.5 GiB 限制）、**Restic / Kopia 增量去重仓库**、主控定时加密云端冷备（DR）与 `panel restore-dr` / `install.sh --restore-from-s3`。
  - **极限轻量探针 `panel-probe`（6.54 MB）**：全新零 SQLite 独立探针二进制（`cmd/panel-probe`），出站 WSS 指标采集与轻运维 RPC，体积较 `agent-lite`（27.3 MB）缩减 **76%**，适配 256M–512M 小内存 VPS；同步发布远程控制 CLI `panelctl`（含 `tunnel` 免 root 穿透子命令）。
  - **自托管零信任穿透网关（Pangolin 思路）**：新增站点级 Forward Auth 策略（`/api/v1/zerotrust/verify`，对接 Nginx `auth_request`、角色/用户白名单、2FA 强制、CIDR 绕过）与免 root 用户态 WSS 反向穿透隧道。
  - **L7 应用层 OWASP WAF**：扩展站点 WAF 引擎支持 SQLi / XSS / 路径穿越 / RCE / 恶意扫描器 / 敏感文件检测与在线规则测试（`POST /api/v1/waf/l7/test`），未启用时保持现有 vhost 配置字节不变。
  - **插件化按需开关中心**：新增 `plugins` 管理中心（9 大内置垂直模块按需启停 + 外部 HTTP/Webhook 扩展注册）。
  - **零配置 PaaS 与双向 GitOps**：Git 部署扩展 `auto` 自动框架识别（Next.js / Vite / Node / Go / Python / Dockerfile / Compose）、`dockerfile`/`compose` 运行时构建与回滚、共享环境变量组 `env_groups`，以及 Compose 栈双向 `git-sync` / `git-push`。
  - **自动化熔断、日志实时追踪、WHOIS/硬件/GPU**：事件驱动 Runbook 自动化引擎（流量 95% 熔断、磁盘 90% 清理、证书续签自动重载）、日志 Live Tail WebSocket / 导出 / 保存查询 / 关键字告警、域名 WHOIS/RDAP 到期监控、通知渠道路由过滤与周期维护静默、硬件温度传感器与 NVIDIA GPU 采集、容器历史资源曲线（SVG）。
  - **存储 / 虚拟化 / 代理 / 数据库 / 组网 / SSO / AI Gateway / IaC / MCP**：新增 ZFS/Btrfs 存储池快照、Proxmox VE/LXC 纳管、原生 Caddy 配置渲染、Nginx L4 `stream` 四层代理、多后端 Upstream 负载均衡与缓存/错误页、ACME GTS/Buypass/Custom CA 与续签 Hook、数据库表浏览/慢查询/用户授权及 MongoDB/ClickHouse、Tailscale/Headscale/EasyTier 与 WireGuard IPv6 双栈、纯 Go OIDC PKCE & LDAPv3 SSO、审计导出与 RFC 5424 SIEM 外发、多节点 AI 巡检剧本、原生 Function Calling、标准 **MCP Server**（`/api/v1/mcp`）、本地 Ollama/vLLM 探测与统一 OpenAI 兼容 **AI Gateway**（`pnl_ai_...`）、声明式 IaC 导出与 Dry-Run 应用、iOS WidgetKit 与 Android Capacitor 骨架、macOS `provider_darwin.go`、应用商店扩充至 **72 个模板**及 4 语键控 i18n（`zh` / `zh-TW` / `en` / `ja`）。
- **稳定性修复与工程优化**：
  - **P0 崩溃修复**：修复 `auth.GetPrincipal(nil)` 与 `fleetOnlineNodesFor(nil)` 在后台延迟探测任务中引发的空指针 panic（曾导致线上演示环境累计重启 815 次），并补充回归单测。
  - **全局 `safeGo` / `safeTicker` 容错**：所有后台定时协程统一增加 `recover()` 保护，并在 `/api/v1/health` 与 Prometheus `panel_bg_panics_total` 暴露计数。
  - **OpenAPI 与前端分包**：`docs/openapi.yaml` 自动对齐至 **490+** 条 REST 路由；Vite `manualChunks` 拆分 `vendor-react`/`vendor-xterm`/`vendor-yaml` 降低主包体积；新增 `scripts/e2e-live-smoke.py` 真机回归脚本。

## v1.0.12 (2026-12-26)

- **HTTP/3 (QUIC) 完整接线**：打通既有 `http3_enabled` 字段，开启 HTTPS + HTTP/3 时自动生成 `listen 443 quic;`（含 IPv6）、`http3 on;` 与 `Alt-Svc 'h3=":443"; ma=86400' always;`（不加 `reuseport` 避免多站冲突）；站点编辑弹窗与 SSL 绑定支持开关，站点列表展示 `HTTPS · H3 ✓` 标识。
- **文件临时外链分享**：新增 `file_shares` 表与公开分享页 `/share/{token}`，支持提取码校验、有效期（1h / 24h / 7d / 30d / 永久）、最大下载次数原子防超下、一键撤销以及本机与远端节点流式下载。
- **容器内文件浏览与在线配置编辑**：基于 `docker exec ls` 与 `docker cp` tar 流（无 shell 拼接注入、兼容精简镜像与已停止容器、遵循容器级 RBAC 授权范围），支持目录浏览、`CodeEditor` 在线编辑保存、单文件上传与下载。
- **WebSSH 会话录像与审计回放**：新增 `ssh_recordings` 表与 Asciicast v2 `.cast` 录制器（覆盖 SSH 主机、远端节点 PTY 与本机 PTY），支持在「审计日志 → SSH 录像」中按命令/目标检索、播放/暂停/`1x-4x` 倍速/进度条拖动回放及导出 `.cast`，并提供设置页录像开关。
- **移动端 Bearer Token 会话与 iOS 封装脚手架**：支持 `X-Panel-Client: mobile-app` 返回 `session_token`、`X-Entrance-Code` 安全入口头、WebSocket `?token=` 认证与 Capacitor CORS（`capacitor://localhost` / `ionic://localhost` 及自定义 `mobile_cors_origins`）；新增 Face ID / Passkey 应用隐私锁、`GET /api/v1/mobile/widget-summary` 小组件汇总接口，以及独立 `mobile-ios/` Capacitor 工程骨架。

## v1.0.11 (2026-12-26)

- **CVE 漏洞扫描全面重构**：移除 11 关键字包白名单与 Go 40 模块上限，按 `${Status}` 仅扫描已安装软件并按 `(源包名, 源版本)` 去重；接入 OSV `next_page_token` 分页（每批 500、最多 10 页）与混合详情拉取（普通包并发走 `POST /v1/query`，超大包如内核优先拉取全部发行版公告与最新 120 条并校验 `modified` 缓存）；归一化 `linux-signed-*` → `linux`、精确匹配 `Ubuntu:24.04:LTS` 与 Go 分支修复版本；内置 FIRST CVSS v3.0/v3.1 基础分计算与 CVSS v4/Ubuntu 严重度解析；扫描前 best-effort 刷新包索引，扩展 `dnf`/`apk` 安全更新并合并零时差 `SEC-UPDATE-*`；独立「暂无补丁高危」Tab 展示未修补 `CRITICAL`/`HIGH` 漏洞。
- **日常高频运维补齐**：
  - 数据库：单库一键导出 `.sql.gz` / 上传 `.sql(.gz)` 导入（支持远程流式代理），Redis 键值浏览、字符串新增/编辑、TTL 修改与删除。
  - 备份：手动备份弹窗暴露保留份数与 Docker 数据卷 / Compose 项目备份（严格名称校验防路径穿越与注入），首页新增「定时备份策略」面板与快捷创建。
  - 网站：静态站点支持拖拽上传 `dist.zip` 自动剥离单层顶级目录部署（防 ZipSlip 与软链接）；`access.log` 增加 2xx/3xx/4xx/5xx 状态码与 Top 5 IP / URL 统计条。
  - 容器：列表支持多选批量启动/停止/重启/删除，以及实时调整 CPU 核数与内存上限配额。
- **入口整理与多 VPS / 安全 / iOS 铺路**：
  - 去重「日志中心」（旧深链统一跳转新版 `monitors?tab=logcenter`），将「WAF 与封禁」页签显式命名，接回「主机 → 运行环境（Node/Python/Go）」与「容器 → Git 部署」。
  - 安全与 API Key：新增新 IP / 异地登录与爆破封禁自动告警推送（携带 GeoIP）；API Key 签发器升级为权限勾选、IP/CIDR 列表、有效期下拉与最近使用时间展示。
  - Telegram Bot 升级：容器异常退出告警附带「重启容器」Inline 一键操作按钮，新增 `/cve`、`/certs`、`/backup`、`/ai` 命令。
  - SSH 终端增强：支持 `1` / `1×2` / `2×2` 多机分屏、群发同步命令条（含 Ctrl+C）与侧边轻量 SFTP 文件抽屉。
  - Passkey 与移动端：内置纯 Go WebAuthn Passkey（Face ID / Touch ID，演示模式自动拦截）、多主控服务器切换、移动端 WebSSH 与 Passkey 入口、下拉刷新以及 Bark 推送级别选择。

- **统一日志中心（多节点聚合检索）**：覆盖容器（Docker）、systemd（`journalctl`）、Nginx 与 Agent 自身日志；支持来源、级别、关键字与时间窗口过滤，并提供跨节点扇出聚合（`GET /api/v1/fleet/logs`）及告警一键跳转深链；非 Linux 与只读角色安全降级/脱敏。
- **服务器资产与成本报表**：在「节点 → 成本报表」新增月度/年度费用趋势、按商家与分组分摊、续费日历与 RFC 5545 `.ics` 导出/只读订阅链接、月流量配额对比与可配置规则的浪费提示。
- **WAF 与访问防护**：站点安全配置新增 Nginx `limit_req`/`limit_conn` 限速与基于本地缓存国家 CIDR 的地区屏蔽（含配置快照回滚）；全局 IP 允许/拒绝列表与防自锁校验；统一聚合 SSH Guard / fail2ban / CrowdSec / 手动 / 站点规则的可视化封禁列表及 403/429/444 命中统计（详见 `docs/WAF.md`）。
- **Cloudflare 集成深化**：在「网络 → Cloudflare」新增 Vault 加密多账号管理、Tunnel 创建/路由/节点部署（Docker/systemd）、DNS 搜索/代理/批量操作、按 URL/Host/前缀/Tag 精准清缓存与 Git 部署后自动清缓存 Hook、WAF Rulesets 自定义规则及差异预览同步（已接入 `panel_waf` 规则源）；网站列表支持一键 Tunnel 暴露与清缓存。
- **Podman / Docker Swarm / K3s 轻量支持**：新增节点容器运行时探测与切换（Docker / Podman rootful/rootless）、Swarm 服务/节点/任务/Stack 管理，以及 K3s 概览、Pod 日志、Deployment 扩缩容/重启、一键安装（支持 `cn` 镜像）与先 `dry-run=server` 预检的 YAML 应用。
- **多语言补全、英文文档与 Wiki 源**：新增 `scripts/i18n-audit.mjs` 与 `i18n:audit` 审计脚本并补全现有页面与公共状态页英文翻译；新增 `README.en.md`、`docs/en/ARCHITECTURE.md`、`docs/en/RELEASE_NOTES.md`、`docs/GLOSSARY.md` 中英对照；提供双语 `docs/wiki/` 源、`scripts/publish-wiki.sh` 与 `.github/workflows/wiki-sync.yml`。

## v1.0.10 (2026-12-24)

- **Zstatic CDN 国内省/市三网拨测快选（`zstaticcdn.com`）**：
  - 内置官方完整节点目录（**31 个省级 + 231 个市级三网节点**）并新增 `GET /api/v1/monitors/zstatic-nodes` 接口（30 分钟缓存 + `?refresh=1` 在线同步 + 离线自动兜底）。
  - 在「运维 → 监控状态」新增 **`+ 省市三网拨测`** 批量勾选添加弹窗，以及新建拨测弹窗内的级联快选（支持省级 `IPv4 / IPv6 / 双栈` 与市级 `电信 / 联通 / 移动` 一键填入 TCPing 目标）。
  - 跨节点「延迟曲线」支持 `域名:端口` TCPing 探测与丢包解析，将原生 `<select>` 替换为 `HeroSelect`，并接入 Zstatic 快选追加目标。
- **磁盘测速（主控与远端节点通用）**：
  - 新增 `POST /api/v1/disks/bench`（内置纯 Go 测速引擎：不可压缩伪随机数据 + `fsync` + Linux `FADV_DONTNEED` 清除页缓存），实测顺序 1M 写/读与 4K 随机读/写（MB/s、IOPS、平均延迟）；内置并发锁、虚拟文件系统拦截、剩余空间校验与临时文件自动清理。
  - 在「主机 → 磁盘与挂载」新增 **`磁盘测速`** Tab（可选挂载点/自定义路径、`128 MB / 256 MB / 512 MB / 1 GB`、4 张 KPI 卡 + NVMe/SSD/HDD 等级标签 + 本次会话历史对比表），并在 `S.M.A.R.T.` 列表每块物理盘提供快捷 **`测速`** 跳转。
- **样式修复**：修复「运维 → 安全审计 → 入侵防护 → sshd 安全」误在顶栏重复渲染卡片导致二级 Tab 错位的问题。

## v1.0.9 (2026-12-22)

- **极简 11 项菜单与全站 Tab 扁平化重构**：
  - **左侧菜单从 18 项 / 6 组精简为 11 项 / 4 组（小白模式 7 项）**：`概览 / 节点`（总览）、`应用 / 网站 / 数据库`（服务）、`网络 / 文件 / 终端 / 主机`（设施）、`运维 / 设置`（管理）。
  - **彻底移除冗余入口**：删除前端 `Runtimes`（Node/Python/Go 与 Git 部署）；`工具` 并入 `网络`（小白直出工具箱）；`进程 / 磁盘 / 系统` 合并为 `主机`（[HostHubView](frontend/src/views/HostHubView.tsx)）；`监控 / 备份 / 计划 / 安全审计` 合并为 `运维`（[OpsHubView](frontend/src/views/OpsHubView.tsx)）；移除重复的 `任务历史` Tab、`接入与升级` Tab、`电源控制` 空页以及设置页重复的语言切换卡片；`sshd 安全` 迁入 `运维 → 安全审计 → 入侵防护`。
  - **全量旧路由 & 深链自动兼容**：新增 `normalizeRoute` 与 `useHashSubTab`，所有旧书签/链接自动无缝跳转到新位置及对应二级子 Tab；菜单偏好存储升至 `v2` 自动迁移。
- **全站布局统一与视觉精修**：
  - 统一 `节点` 顶部 4 张汇总卡字号/间距/高度，`跨节点资源` 改用 `HeroSelect` + `ViewportCard` `.panel-table`；`网站` Nginx 引擎管理栏仅在 `站点` Tab 显示；`数据库` 合并为统一实例表 + 引擎筛选 + 弹窗选引擎；`文件` 改用标准 `PageToolbar`；`主机` 内核调优与主机名/NTP 并排双栏布局。
  - 彻底清除全局渐变与 `HeroTabs` 滚动淡出遮罩/剪头，修复顶栏节点下拉被遮挡、任务抽屉默认收起（不自动弹出且不挤压主页卡片）以及移动端终端尺寸拟合与快捷按键条溢出。

## v1.0.8 (2026-12-22)

- **后台自动扫描新版本 & 醒目更新提示横幅**：
  - **后端定时扫描器**：主控启动 20 秒后及每 30 分钟自动检测最新 Release 并缓存（`/api/v1/system/version` 毫秒级返回）；支持版本号对比与同版本原地重打构建时间戳比对（`computeHasUpdate`）；发现新版本时自动通过通知通道推送一次并记录审计。
  - **桌面端与移动端更新提示条**：发现新版本时，顶栏下方自动弹出 `de-ai-ui` 风格更新横幅（含「前往更新」一键直达与按版本暂忽略），前端每 10 分钟静默同步。
- **iOS 原生级移动端彻底重构（遵循 `de-ai-ui` 规范）**：
  - **iOS App 底座与安全区**：`viewport-fit=cover`、`safe-area-inset-top/bottom`、防点击延迟、手机端输入框 `16px` 防自动缩放、全站 `Modal` 手机端自动转为 **iOS 底部 Sheet**、修复 `HeroTabs` 移动端高亮胶囊错位与 `AiDrawer` 全屏防透底。
  - **原生毛玻璃 5-Tab 专属界面（`< 768px` 自动启用，桌面端不变）**：精简重组为 **总览 / 应用 / 网站 / 监控 / 更多**，彻底告别 800–900px 桌面宽表；顶栏直出节点切换胶囊（底部 Sheet 选择）、AI 与任务入口；提供全卡片流应用管理 + Action Sheet、站点上游 502 检测与一键 HTTPS、证书 7 天自动续签、节点探针/免打扰静默/全屏移动 WebSSH（40px 触控快捷栏）及 Apple 设置风格「更多」中心。
  - **巡检细节修复**：修复 `网络吞吐` 图表标题换行、统一 `运行中的服务` 文案、为独立开关补齐 `aria-label`，并清理 `hub.docker.com` 历史旧标签。

## v1.0.7 (2026-12-22)

- **修复数据库安装弹窗配色对比度与细节体验**：
  - **部署方式选中态修复**：修复「容器部署 / 宿主机原生」选中卡片在浅色模式下黑底黑字看不清标题与副标题的问题，统一改为高对比度浅底描边高亮（`border-[var(--text)] bg-[var(--surface-2)] text-[var(--text)] ring-1`），浅/深双色下标题、副标题及「推荐 / systemd」标签均清晰易读。
  - **复选框未选中态可见性提升**：为 `HeroCheckbox` 增加显式边框与背景（`border-[var(--border-strong)] bg-[var(--bg-elevated)]`），在浅黄/淡色提示框内不再几乎隐形。
  - **屏蔽密码管理器误弹红标**：数据库管理员用户与密码输入框补齐 `autoComplete="off"` / `new-password`、`data-lpignore` 与 `data-1p-ignore`。
- **`de-ai-ui` 视觉精修与 9 项产品功能闭环（原地更新 `v1.0.7`）**：
  - **小白首页精简**：移除顶部冗余状态栏，打开首页直接展示 CPU / 内存 / 硬盘 / 网络四卡监控。
  - **视觉与交互图表精修**：升级纯中性 L0/L1/L2 灰阶、统一 `lucide` 线宽 `1.65`、全局启用 `tabular-nums` 等宽数字；极客监控折线图升级为平滑贝塞尔曲线 + 面积渐变 + 悬浮十字准星 Tooltip。
  - **证书与网站闭环**：证书列表展示到期时间/剩余天数、自动续签开关（倒数 7 天）及多节点自动同步分发；站点支持一键开启 HTTPS（自动匹配泛域名证书或就地签发并绑定）、已有 Nginx 配置扫描一键纳管，以及反代上游 502 健康检测/一键重启容器/AI 排查。
  - **容器双向联动与安全升级**：容器列表反向展示绑定域名并在改端口时提醒同步更新网站；支持定时更新策略（`仅检测通知` / `自动升级+回滚`）、升级前自动打回滚标签及一键回滚。
  - **公开多节点探针页与顶栏多机感知**：重构 `/status/{slug}` 为哪吒级纯中性探针页（集群实时总带宽 + SVG 延迟折线，严格脱敏与遵循 CSP）；顶栏节点切换升级为富信息下拉菜单（在线/国旗/CPU/内存/流量/到期/离线徽章），主控检测到落后 Agent 时顶部弹出 `一键同步升级` 横幅。
  - **告警预设、维护静默、`CodeEditor` 与移动 WebSSH**：新增一键推荐告警套装与维护静默窗口；新增轻量代码编辑器（行号/语法高亮/YAML·JSON·Nginx 即时校验）并接入全站配置与文件编辑；文件管理器支持图片/音视频鉴权预览；WebSSH 新增移动端触控快捷按键栏。
  - **Docker Hub 自动清理旧镜像标签**：`Jenkinsfile` 推送 `latest` 与 `<short_sha>` 后自动清理历史旧标签。

## v1.0.6 (2026-12-22)

- **全链路响应速度优化（告别首屏卡顿与闪空）**：
  - **`metrics.Overview()` 零阻塞内存快照**：将静态主机信息在启动时缓存，磁盘/Swap/Top 进程改为后台每 6 秒刷新快照，请求路径不再同步扫描 `/proc`。
  - **远程转发统计异步并发刷新**：`refreshAllForwardStats()` 仅在存在启用的远程转发规则时触发，且改用 15 秒冷却 + 并发 2.5s 超时后台刷新，彻底消除 `GET /api/v1/forwards` 阻塞首页 2–25s 的瓶颈。
  - **短缓存与连接复用**：复用 Docker Unix Socket 连接池（5s 可用性缓存）；为 `FirewallStatus`（10s）、Web `EngineStatus`（30s）与远程任务聚合（2.5s，超时收紧至 1.5s）增加短 TTL 缓存及写操作即时失效。
  - **HTTP Gzip 压缩 + Web HTTPS HTTP/2**：新增 `gzipMiddleware`（`sync.Pool` + `BestSpeed`，自动绕过 WS/SSE/下载导出）大幅压缩 JS/CSS/JSON 传输体积；Web HTTPS 监听开启 `h2` ALPN（Agent Hub 保持 HTTP/1.1 WebSocket）。
  - **前端消除请求瀑布 + 防重入轮询**：`DashboardView` 改为按节点立即回显缓存 + 全接口并发渐进渲染（小白模式跳过 `/api/v1/forwards`），`api.ts` 增加同路径 GET 并发去重，`Shell.tsx` 轮询加防重入锁并调整为 `2s / 8s`。
- **小白首页重构（四卡片实时监控 + 骨架屏防闪空）**：
  - 移除「你想做什么？」3 张引导卡，替换为 **CPU、内存、硬盘、网络** 4 张实时监控卡片（核心数/负载、剩余空间、实时上下行速率与本月流量进度）；
  - 加载期间展示服务桌面骨架屏，不再闪出「你的服务器桌面还是空的」或误报防火墙/备份提醒。

## v1.0.5 (2026-12-22)

- **AI 模型源设置页全面重构（告别反人类双栏长表单）**：
  - **卡片列表 + 弹窗配置**：顶部改为清晰的「我的 AI 模型源」卡片网格（空状态提供 4 大热门预设大卡片；已配置时展示默认状态徽章、模型胶囊、脱敏地址与快捷操作），不再把 Cloudflare 空表单长期占满左半屏；未配置 Cloudflare 免费源时提供轻量虚线补充入口。
  - **一键设为默认 & 实时测试连接**：卡片与配置弹窗均支持直接「测试连接」（返回耗时与可用模型数），非默认模型源支持一键「设为默认」（保留原加密密钥不变）。
  - **表单易用性与防密码管理器误识别**：所有输入项补齐明确中文 `<Label>` 与说明；统一禁止浏览器/密码管理器在 URL、Account ID、API Key 上误弹红标填充（`autoComplete="off"` / `new-password`、`data-lpignore`、`data-1p-ignore`）；API Key/Token 支持显隐切换眼睛图标；Cloudflare 模式将 `{account_id}` 原始长 URL 收纳进默认折叠的「高级选项」，并将双模型选择器合并为单个下拉框（选择「手动输入模型 ID…」时才展开输入框）。
  - **策略分区独立成卡**：将「告警触发后自动 AI 根因分析」「允许 AI 助手执行高危命令」与「定期 AI 自动巡检简报」拆出为下方独立的双列「自动化与安全策略」卡片区，开启定期巡检后再展开频率与执行小时配置。
  - **组件测试覆盖**：新增 `SettingsAiTab.test.tsx`，覆盖卡片渲染、一键设为默认请求载荷、弹窗字段标签、高级选项默认折叠与预设切换。

## v1.0.4 (2026-12-22)

- **全站 UI 统一重构（沿用小白模式现代舒展视觉语言）**：
  - **全局设计令牌与组件库升级**：重构 `index.css` 浅/深双色板、圆角层级（`16px` 卡片 / `10–12px` 控件与输入框 / 柔和阴影）、字号与表格留白；升级 `UiPrimitives.tsx`（`StatusDot` 去 ASCII `[!]` 改语义圆点、`HeroTabs`/`HeroSelect`/`HeroProgress`/`Modal`/`EmptyBox`/`ViewportCard` 全面更现代透气）。
  - **顶栏、工作区与登录页精简提质**：顶栏高度提升至 `56px`、主题切换浓缩为单图标按钮释放空间、页面标题清晰直出；工作区居中 `max-w-[1600px]` 并加大留白；登录页支持直接切换浅/深色主题；侧边栏底部新增圆形首字母头像；任务抽屉加宽升级。
  - **小白模式设置中心（`SimpleSettingsHub`）**：将 8 大默认小白入口最后一个「设置」也重构为 2×2 卡片中心（账号安全与 2FA、面板 HTTPS、AI 助手、版本更新），并支持一键下钻与「← 返回常用设置」。
  - **极客首页、节点状态墙与应用商店同步升级**：放大 KPI 指标卡与图标徽章、加高监控曲线、节点卡片与 32+ 应用商店模板卡片采用统一大圆角与 `AppIcon` `lg` 尺寸，整体观感一致性大幅提升。

## v1.0.3 (2026-12-22)

- **小白模式从零重构（全新结果导向体验，非旧页裁剪）**：
  - **我的服务器桌面（首页）**：轻量单行状态脉冲条（CPU/内存/硬盘剩余空间一目了然）+「你想做什么？」3 大场景卡（上线一个网站 / 安装常用软件 / 备份防丢数据）+ 统一「正在运行的服务桌面」（网站与应用融合卡片网格，直接点「打开 ↗」或「绑域名」）；无数据时推荐热门起步项目，底部仅提示待处理事项。
  - **网站画廊 + 3 步零门槛建站向导**：卡片式展示每个站点与 HTTPS 状态锁；新建向导自动读取运行中容器端口并支持一键预填（也可从首页/应用卡片「绑域名」直接带入），第 2 步自动生成 Cloudflare / 阿里云 / 腾讯云 A 记录对照表与一键放行 `80/443`，发布完成直达一键申请免费 HTTPS 或上传网页文件。
  - **CasaOS 风格应用中心（侧栏更名「应用」）**：精简为「我的应用」与「应用商店」双视图，每个应用带真实品牌 SVG 图标、通俗中文状态、一键「打开应用 ↗」、一键「绑域名」与有新版提示升级。
  - **数据库 / 工具 / 文件 / 备份小白化**：数据库支持一键安装推荐与「一键复制连接信息」；工具箱按目的分组（测速检查 / 安全穿透 / 影音下载）；文件管理器默认单栏并提供「网站目录 / 应用数据 / 根目录」快捷入口；备份重构为「时光机备份」三大一键备份卡片与快照时间线。
- 完整保留 `v1.0.2` 中的 **Agent Hub TLS 掉线 P0 修复**、**AI 悬浮窗自动只读诊断闭环** 与 **加宽可排序/显隐左侧菜单**。

## v1.0.2 (2026-12-22)

- **P0 修复（远程节点升级/签发面板 ACME 证书后全部掉线）**：修复主控签发或热加载域名 ACME 证书后，Agent Hub（`:19999`）把新证书返回给使用公网 IP 直连且固定 `panel-tls.crt` 指纹的远程 Agent，导致 TLS 指纹校验失败全部掉线的问题。新增 `HotReloadCert.GetAgentCertificate`（域名 SNI 返回 ACME 证书，裸 IP 无 SNI 始终返回稳定的 `panel-tls.crt` 自签证书），并同步修复 `handleAgentInstallScript` 与 `handleNodesUpgradeAll` 在 IP + ACME 并存场景下的证书钉扎逻辑。升级主控后，原本掉线的远程节点会自动重连恢复在线，无需登录远程机重新安装。
- **小白模式 / 极客模式双界面（默认小白模式）**：顶栏新增「小白 / 极客」一键切换开关（持久化偏好）。**小白模式**隐藏晦涩指标（Load/Swap/Bps），聚焦结果展示：通俗化健康状态首页（轻松/正常/偏紧）+ 4 大核心入口（建网站/装应用/管数据库/常用工具 + AI 体检）+ 上线必查清单；建站弹窗内置「小白建站 3 步提醒」（服务器 IP 一键复制、一键放行 `80/443`、开启 HTTPS 引导）；容器状态显示通俗中文标签并突出应用商店入口；单节点时自动精简顶栏节点切换器。**极客模式**保留完整监控曲线、进程表与全部高级运维模块。
- **左侧菜单放大 + 自定义排序/显隐**：桌面端侧边栏加宽（`w-52`）、图标放大至 `18px`、字号提升至 `14px` 且点击热区更舒适；底部新增「自定义菜单」，支持拖拽或 ↑/↓ 按钮排序及按需显示/隐藏菜单项（锁定「首页」「设置」防误隐藏），小白模式与极客模式的菜单布局独立保存。
- **AI 运维助手体验重构（自动只读诊断闭环）**：
  - 精简单行顶栏（移除常驻的三行堆叠栏），历史会话收进浮窗内下拉面板，快捷问题仅在空对话显示；
  - 默认开启 **「自动只读」** 开关：AI 给出的纯只读 `bash` 诊断命令（支持注释行与 `nginx -t` / `ufw status` / `sysctl` 只读查询，严格拒绝 `$(...)`/反引号子 shell）自动执行并回传结果继续分析（最多 5 步，随时可停）；点击只读命令「执行」也自动回传，无需再手动点击二次发送；修改/高危命令仍需批准或输入节点名确认；
  - 执行记录改为对话流内的可折叠终端卡片（告别脱离上下文的黑底框）；
  - 修复嵌套 Markdown `` **`code`** `` 残留反引号的问题，输入区升级为自动增高多行 `<textarea>`（`Enter` 发送 / `Shift+Enter` 换行）与智能滚底。

## v1.0.1 (2026-12-22)

- **版本规范与节点精准升级**：递增版本号至 `v1.0.1` 并全链路注入 7 位 Git `Commit` SHA（`Makefile`、`Dockerfile`、`Jenkinsfile`、`release.yml`）；数据库升级至 **Schema v6**（`nodes.agent_commit`），节点状态墙与「接入与升级」自动标识落后节点并提供 **「仅升级落后节点」** 与单节点一键升级（`POST /api/v1/nodes/upgrade-all` 支持 `only_outdated` / `node_ids`）；补齐 `internal/version` 单元测试实现 Go 全包测试覆盖。
- **AI 悬浮窗 Markdown 渲染与多会话持久化**：引入零 `dangerouslySetInnerHTML` 的纯 React Markdown 渲染器（支持标题、加粗/斜体、行内代码、列表、引用、表格、任意语言代码块一键复制，及 `bash/sh` 风险分级执行）；新增 `localStorage` 多会话历史持久化（支持新建、切换、删除最近 20 个会话）。
- **Tsubasa / Hysteria 2 二维码导入与一键放行端口**：新增 `POST /api/v1/tools/qrcode`，配置弹窗支持一键生成 `tsubasa://` / `hysteria2://` 扫码导入二维码，并自动解析监听端口（含范围端口与 UDP 协议）一键写入主机防火墙放行规则。
- **WebSSH 多标签页终端会话**：升级 `XTermPanel` 与独立 `SshTerminalWorkspace`，支持同时保持多个本机 PTY 与远程 SSH 会话（切换标签不中断连接、状态点实时显示、一键新建/重连/关闭标签）。
- **宿主机 Docker Compose 自动发现与一键纳管**：新增 `GET /api/v1/docker/stacks/discovered` 与 `POST /api/v1/docker/stacks/adopt`，自动扫描带 Compose 标签的外部项目并严格校验 `config_files` 归属后一键纳管读取 `docker-compose.yml` 与同级 `.env`。
- **视图拆分、组件测试与依赖治理**：抽离 `DockerComposeTab`、`SettingsAiTab`、`FirewallTab`、`FileModals` 与 `SshTerminalWorkspace`；新增 React 19 + `jsdom` 组件测试套件（覆盖 `AiDrawer`、`TunnelConfigModal`、`DockerComposeTab` RBAC 与交互）；升级 Docker Actions 至 v4/v6/v7（消除 Node 20 弃用警告）、升级 `@types/react` 至 `19.3.4` 并在 `.github/dependabot.yml` 忽略冲突大版本（`vite 8`、`@xterm/xterm 6`）；同步 `docs/openapi.yaml` 至 `1.0.1`。

## v1.0.0 (2026-12-20)

- **架构与界面**：Go 单二进制（`go:embed` 内置 HeroUI v3 极简黑白前端，支持中英文切换、页面可见性感知轮询、严格 TypeScript `noUnusedLocals`/`noUnusedParameters` 校验与生产强制 HTTPS）。
- **多节点集群与组网**：主控 + 轻量 `panel-agent` 出站 TLS/WSS WebSocket 长连接（支持自签证书 SHA-256 指纹钉扎、`enroll_token` 轮换密钥 `agent.secret` 与 `http_stream` 分块流式代理）；节点墙支持 **IP 自动解析国家并渲染内置矢量国旗**（默认 `ipinfo.io`，可切换 `无` / `ip-api.com` / `geojs.io`，SQLite 持久缓存 7 天）、卡片直接删除/解绑远程节点（自动重置 `wg_networks.hub_node_id` 避免外键阻塞）及本机 `MASTER` 版本显示同步；内置内核态 WireGuard (`wg0`) 自动 Mesh 组网、多节点前置负载均衡与端口转发、批量指令/文件分发。
- **核心运维（容器 / 网站 / 数据库 / 环境 / 文件 / 磁盘）**：
  - **容器**：Docker 生命周期、日志/Exec、命令解析一键 `docker run`、Compose 编排、镜像导出/导入、数据卷/自定义网络与内置应用模板。
  - **网站与证书**：Nginx/OpenResty vhost 自动补全与 `panel-extra/*.extra.conf`、`nginx -t` 回滚、实时日志、Cloudflare/DNSPod/阿里云 DNS 解析、DDNS 动态域名、`lego` ACME 自动签发与续签。
  - **数据库**：PostgreSQL / MySQL / MariaDB / Redis 容器与原生 `systemd` 一键部署及可视化参数配置、SQLite 浏览器与带单遍只读校验的 SQL 控制台（修复容器版 PostgreSQL 建库 `psql -c` 事务块报错并支持幂等建用户；补齐业务库密码查看/复制入口与新建留空生成自动展示，并修正 PostgreSQL 字符集显示为 `UTF8`）。
  - **文件与磁盘**：双栏文件拖拽互传、回收站、快照回滚、4 MiB 尾部只读预览、`chown`/`chmod`；**S.M.A.R.T. 物理磁盘健康检测**（绝对路径兜底查找 `smartctl`、NVMe `-d nvme` 控制器回退、`FAILED` 优先判断与磨损率解析、面板一键安装 `smartmontools`（`--no-install-recommends`））、NFS/SMB/Rclone 远程挂载与 `fstab` 管理。
- **备份、迁移与工具箱**：
  - Local / S3 / WebDAV / 纯 Go SFTP v3 备份支持可选 AES-256-GCM 分块加密，保留策略严格按 `node_id` 隔离；目录恢复禁止 `/` 并采用隔离暂存复制；整机迁移包强制口令加密（`PNLMIG1` + Argon2id + AES-256-GCM `.pmig`），导入与恢复前自动校验 `PRAGMA user_version` 并生成 `backups/pre-restore-<ts>/` 备份。
  - 工具箱支持 `qBittorrent`、`Vertex`、`Emby + 115 (QMediaSync)`、`cloudflared`/`frpc`/`frps`/`realm`/`gost` 隧道托管、`NodeQuality` 与 `iperf3` 测速。
- **安全加固、计划任务与工程化**：
  - 安全入口、Argon2id、TOTP 2FA、登录失败 24h IP 黑名单、API 请求限流、RBAC（`viewer` 禁止访问计划任务且脱敏 `compose_yaml`/容器环境变量；非 `*` 令牌禁止访问用户/密钥/会话/2FA/迁移/卸载接口）、脱敏详细审计日志、全站危险操作 `ConfirmDialog` 二次确认。
  - 安全基线体检、OSV.dev CVE 扫描与安全升级、SSH 三模式认证与 `sshguard` 防爆破（含 Linux Mock 驱动匹配修复）。
  - 异步任务统一支持 `StartAsyncStreamContext` 取消传播与 Unix 进程组 `SIGKILL`；计划任务严格校验 `job_type`、实现 `log_rotate` 日志轮转并修复通知事件规范与别名兼容。
  - `install.sh` / `update.sh` / `uninstall.sh` 集成 SHA-256 校验、SPKI 证书钉扎、更新前关闭 CLI 数据库连接、重装重启服务与 `panel-agent` 自升级 `--version` 预检 + 90s 看门狗 / `ExecStopPost` 自动回滚。
- **P0–P3 完整补齐与增强**：
  - **多节点协同闭环**：主控聚合远程 `async_tasks` 与按节点取消/清理；远程节点备份类 Cron 统一由主控调度，Agent 通过 WS `agent_event` 回传 Cron 失败、SSH 防爆破封禁与月流量配额告警；支持远程 `HTTP-01` ACME 验证与断线重连 `syncNodeCerts` 自动补偿同步；容器异常退出告警覆盖在线远程节点并持久化 `alert_events`。
  - **核心功能扩展**：网站结构化编辑 `PUT /api/v1/websites/{id}` 与主 `.conf` 手改检测/防覆盖保护；Compose 实时聚合日志流 `GET /ws/v1/docker/stacks/{id}/logs`；内置 12 个锁版本应用模板（补齐 `env_schema_json`）与远程 JSON 源导入 `POST /api/v1/apps/templates/sync`；DNS 服务商扩展至 7 家（新增腾讯云 API 3.0 / 华为云 / Porkbun / AWS Route 53）；通知渠道扩展至 10 家（新增企微 / 钉钉 / 飞书 / Server酱 / PushPlus / ntfy）并内置双向 Telegram Bot 运维控制；支持多节点指定 Uptime 拨测及 Prometheus `/api/v1/metrics/prometheus` 指标导出。
  - **安全、轻量与跨发行版**：`proxyhttp.SafeClient` 建连前校验 IP 防 DNS Rebinding 与云 Metadata SSRF（可选 `block_private_outbound`）；`.gitignore` 忽略 `/scratch/`、`*.tgz`、`*.tar`；支持 `--web-port=0` 与 `-tags agent_lite` 纯受控轻量 Agent 构建（体积缩减约 28%）；Web 引擎卸载/重载、`unzip` 及 CVE 修复全面兼容 `apt`/`dnf`/`yum`/`apk`。
  - **模块化与开源配套**：将后端 `handlers_net_sec.go`、`handlers_ops.go` 拆分为 12 个子域文件，抽离前端 5 个超大视图的子组件；同步 `docs/ARCHITECTURE.md`、`README.md`（含黑白双主题预览图），新增 `SECURITY.md`、`Makefile`、`Dockerfile`、`docker-compose.yml` 及 GitHub Issue/PR 模板。
- **产品化与工程质量全面升级**：
  - **版本化迁移、可观测性与测试**：升级为事务化版本迁移（`v1→v2→v3`，升级前自动 WAL checkpoint 备份，失败自动回滚）；支持可配置监控保留天数（`monitor_retention_days`）与资产到期提醒天数（`alert_node_expire_days`）；新增 `internal/logging` `slog` 结构化日志；补齐 10+ 核心 Go 包单元测试并将 6 个批次测试按领域重命名。
  - **节点资产管理与跨节点汇总视图**：节点支持商家、分组、到期时间、计费周期、续费价格、币种、月流量配额与重置日、备注；Agent 心跳上报月流量快照；支持节点到期提醒与跨节点流量预警（80%/95%）；新增「跨节点汇总」视图（聚合容器/网站/证书/告警与按分组批量 Compose 下发）。
  - **远程应用商店（26 个模板）**：新增 `appstore/` 社区 PR 模板仓库与 `builtin_index.json` 离线兜底；支持多源远程同步、表单化参数校验与服务端随机密钥生成、本机端口冲突检测、一键升级（自动升级前备份与失败回滚）、一键备份至备份中心及卸载可选保留数据。
  - **可执行 AI 运维闭环**：告警触发后异步 AI 根因分析（脱敏、去重与每小时 12 次限流）并在监控事件区可展开展示；容器/journal/网站/计划任务/失败任务一键「AI 分析」；AI 给出的 `bash` 命令经服务端风险分级（只读/修改/高危）与确认后执行并记录审计（远端复用 `POST /api/v1/host/exec` 统一策略）。
  - **细粒度 RBAC 与 Git 部署流水线**：预置 `admin`/`operator`/`viewer` 与自定义角色权限矩阵，支持按节点与单节点容器白名单授权并附带全路由覆盖测试；新增 Node/Python/Go/静态 Git 部署流水线（Ed25519 部署密钥、GitHub/Gitea/GitLab 验签 Webhook、原子 `current` 软链切换、健康检查失败自动回滚、历史版本回滚与一键绑定站点）。
  - **体验、前端工程化与发布加固**：6 组可折叠任务导航（单一数据源 `navMeta.ts` 与 `docs/GLOSSARY.md`）、首次登录 6 步自动检测引导清单、移动端告警卡片与 PWA `manifest`/图标；接入 ESLint、Vitest、Playwright 冒烟测试、错误码国际化（`ERROR_CODE_EN`）、`.golangci.yml`、Dependabot、`shellcheck`、`govulncheck`、`go test -race`、`attest-build-provenance`、`docs/openapi.yaml`、`CONTRIBUTING.md` 及产品化 `README.md`（明确轻量化静态/反代站点与 WordPress Docker 模板定位）。
  - **端口配置、ACME 与在线/离线更新增强**：支持安装脚本交互/参数自定义 Web 与 Hub 端口（`--web-port`/`--api-port`/`-y`/`PANEL_NON_INTERACTIVE=1`）、启动端口解析与同步、ACME 路径与续期单元规范化、系统容器/服务自检与 ELF 架构校验以及在线/离线更新脚本回滚加固。
  - **CI/Release 修复与生态增强**：限制 `detectSelfServiceName` 仅识别 `panel*` 服务并新增 `.gitattributes` 统一 LF 换行；清零 14 条 ESLint 警告并锁定 `--max-warnings=0`、升级 GitHub Actions 至 v6/v7/v9/v4 并接入 Playwright E2E job；应用商店扩充至 32 个模板（新增 Nextcloud/Paperless-ngx/Beszel/Immich/NPM/pgvector），支持安装时一键创建反向代理与 HTTP-01 自动申请 HTTPS 证书以及 CasaOS/1Panel/Compose 模板导入；新增 Schema v4 `node_ping_points` 多节点延迟/丢包曲线、自定义/实时汇率、续费日历与 CSV 账单导出、节点流量配额自动同步；新增 AI 定期自动巡检简报与 `PANEL_DEMO_MODE=1` 公开只读 Demo 模式（含 `docs/DEMO.md` 与截图脚本）；补齐剩余 4 个 Go 包单元测试实现核心包 100% 单测覆盖。
  - **演示沙箱加固与体验打磨**：公开演示模式强制 `demo` 只读账号登录、屏蔽敏感读取端点、禁用 `init_admin.txt` 并默认将 Hub 监听 `127.0.0.1`；重构柔和炭灰暗色主题（`#13151a` / `#1a1d24`）；优化工具箱 8 卡片结构化骨架屏与双栏文件管理器布局；移除首屏新手引导横幅、精简侧边栏菜单命名并消除滚动条；全部 32 个内置应用商店模板替换为真实官方品牌 SVG 图标（含暗色高对比衬底）；修复 AI 抽屉与设置页的接入源同步（`panel:ai-providers-updated`）及后端失效 ID 自动回退；修复演示/受限权限下首页与容器页静默请求避免弹出红色 403 Toast。
  - **仓库迁移与容器镜像流水线**：主仓库迁移至 `lqqai/Panel`；升级依赖并同步至 Node 24 原生 Actions；新增 `.dockerignore`、跨架构原生交叉编译 `Dockerfile` 与 `release.yml` 自动发布多架构 GHCR 镜像（`ghcr.io/lqqai/panel`，`linux/amd64` + `linux/arm64`）；`docker-compose.yml` 默认改为免编译直接拉取官方镜像；新增 `Jenkinsfile` 仅用于构建并推送 Docker Hub 镜像 `lqqai/panel`（含 Bark 通知）。
  - **公开多节点探针状态页与容器镜像更新检测**：数据库升级至 Schema v5（`status_pages` 新增 `show_nodes` 与 `node_ids_json`），将 `/status/{slug}` 升级为现代化多节点探针状态墙（展示脱敏后的 CPU/内存/磁盘/实时网速/月流量条与最近 24 次拨测历史条，严格隐藏 IP、价格与凭据，支持深浅色切换）；新增容器镜像更新检测（`POST /api/v1/docker/containers/check-updates`，兼容 Docker Hub / GHCR / 私有仓库 Bearer 鉴权及多架构 manifest list 比对防误报）与一键拉新重建（`POST /api/v1/docker/containers/{id}/upgrade`）。
  - **流量无限配额修复与 Tsubasa / Hysteria 2 工具**：未配置月流量配额时默认不限并显示 `∞`（主控忽略旧版未显式启用配额的远程默认 `1000 GiB` 心跳）；工具箱新增 **Tsubasa 协议**（`AFK-in-RL/tsubasa`，一键拉取全套 4 个官方二进制、按配置自动切换 `tsubasa-tun`/`server`/`middle`、支持 Exit/QUIC 伪装/UDP 隧道/中继模板及一键复制 `tsubasa://` 分享链接与 `yamabiko.toml`）和 **Hysteria 2 (hy2)**（自动生成 10 年期 ECDSA 自签 TLS 证书、支持 ACME 与 Salamander 混淆模板及一键复制 `hysteria2://` 链接）。
  - **Cloudflare Workers AI 免费源默认接入**：设置页与 AI 抽屉默认预置 Cloudflare Workers AI（每日 10,000 Neurons 免费额度），默认模型 **`@cf/openai/gpt-oss-20b`**，内置 10 个常用免费开源模型下拉自由切换（含 `gpt-oss-120b`、`llama-3.3-70b`、`qwen2.5-coder-32b`、`deepseek-r1` 等）；支持编辑接入源、未保存草稿直接拉取 Cloudflare `/ai/models/search`、推理模型 `reasoning_content` 兜底及通过 `PANEL_CF_ACCOUNT_ID` / `PANEL_CF_API_TOKEN` 环境变量自动预置。
  - **AI 悬浮窗口与容器状态禁缓存即时刷新**：AI 运维助手改造为不遮挡背景的悬浮窗口（默认 `620×740`，支持拖拽移动、边角自由缩放、位置尺寸记忆、一键最大化/还原与清空对话，代码块横向滚动对齐更易读）；API 响应与前端请求统一禁用缓存（`Cache-Control: no-store` / `cache: 'no-store'`），容器编辑/启停/重启/更新后自动在 `1s / 3s / 6s` 触发即时跟进刷新并持续自适应轮询（`2s / 5s`），附带手动刷新按钮。
  - **容器支持 Compose YAML 双向编辑**：创建 / 编辑 / 复用容器弹窗新增 **「表单配置」↔「Compose YAML」** 切换（记忆编辑偏好），支持标准 `docker-compose.yml` 双向无损转换（含端口、挂载、网络静态 IP/MAC、环境变量、标签、资源限制、`cap_add`/`devices`、`deploy.resources.limits` 等）、一键格式化/复制以及多服务 YAML 一键「转到 Compose 编排页」。
  - **CVE 过滤与审计日志清空**：前后端统一隐藏无可用补丁的 CVE 通告（仅保留可升级或已有修复版本的条目，兼容历史缓存与旧版远程节点）；操作审计日志新增 `DELETE /api/v1/audits` 与「清空日志」按钮（需 `security:write` 权限与二次确认，支持按当前筛选类别或全部清空，清空成功不残留自身记录）。
