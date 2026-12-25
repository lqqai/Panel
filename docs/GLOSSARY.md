# Panel 中英文术语表 (Glossary)

本文件固化 Panel 全站导航、页面标题、命令面板与文档中使用的统一术语。所有前端标签单一数据源位于 `frontend/src/lib/navMeta.ts`。

## 一级分组

| Key | 中文 | English |
|---|---|---|
| `overview` | 概览 | Overview |
| `services` | 服务 | Services |
| `network` | 网络 | Network |
| `host` | 主机 | Host |
| `ops` | 运维 | Operations |
| `admin` | 安全与设置 | Security & Settings |

## 导航页面

| 路由 Key | 中文 | English | 对应 RBAC 模块 |
|---|---|---|---|
| `dashboard` | 首页 | Overview | `dashboard` |
| `nodes` | 节点与资产 | Nodes & Assets | `nodes` |
| `containers` | 容器与应用 | Containers & Apps | `containers` |
| `websites` | 网站 | Websites | `websites` |
| `databases` | 数据库 | Databases | `databases` |
| `runtimes` | 运行环境与部署 | Runtimes & Deploy | `runtimes` |
| `network` | 网络与转发 | Network & Forwards | `network` |
| `tools` | 工具箱 | Toolbox | `tools` |
| `files` | 文件 | Files | `files` |
| `processes` | 进程与服务 | Processes & Services | `processes` |
| `ssh` | SSH 终端 | SSH Terminal | `terminal` |
| `disks` | 磁盘 | Disks | `disks` |
| `hostsys` | 主机系统 | Host System | `hostsys` |
| `monitors` | 监控与告警 | Monitors & Alerts | `monitors` |
| `backups` | 备份与恢复 | Backups & Restore | `backups` |
| `crons` | 计划任务 | Cron Jobs | `crons` |
| `audits` | 安全与审计 | Security & Audit | `security` |
| `settings` | 系统设置 | Settings | `settings` |

## 关键业务术语

| 中文 | English | 说明 |
|---|---|---|
| 主控端 | Master (`panel-server`) | 集中控制台、数据库与告警中心 |
| 受控节点 | Agent (`panel-agent`) | 通过 WebSocket Hub 接入的远端 VPS |
| 跨节点汇总 | Fleet Overview | 跨所有在线节点聚合容器、网站、证书、告警与批量 Compose |
| 节点授权 | Node Grant | 按用户限制可访问的节点 ID 集合 |
| 容器范围 | Container Scope | 按节点进一步限制可操作/可见的容器白名单 |
| 二次确认头 | `X-Confirm-Action: true` | 高危操作接口强制校验请求头 |
| 隐藏安全入口 | Entrance Code | 防止未授权扫描面板登录页 |


## 前端 UI 术语对照（用于 EN_DICT 与文档）

本章节为前端英文字典 `EN_DICT`（`frontend/src/lib/locales/en.ts`）与英文文档（`README.en.md`、`docs/en/*`）的统一译名依据。约定：

- 「中文」列即 `EN_DICT` 的 key（中文原文，不得改写）；「English」列即 value。
- 侧边栏/导航标签以 `frontend/src/lib/navMeta.ts` 为准（v1.0.9 起为 11 项：Overview / Nodes / Apps / Websites / Databases / Network / Files / Terminal / Host / Ops / Settings），上方「一级分组」「导航页面」两张表为早期路由命名，仅作历史参考。
- 备注列给出同义中文的取舍理由或使用语境。

### 1. 通用动作

| 中文 | English | 备注 |
|---|---|---|
| 确认 / 确认执行 | Confirm | 按钮，动词原形 |
| 取消 | Cancel | |
| 关闭 | Close | |
| 保存 | Save | |
| 应用 | Apply | 表单/配置「应用」动作；导航「应用」（Apps）为名词，见下文 |
| 刷新 | Refresh | |
| 重试 | Retry | |
| 搜索 | Search | |
| 筛选 | Filter | |
| 新建 / 创建 | Create | 弹窗标题可用 `New {item}` / `Create {item}` |
| 添加 | Add | |
| 编辑 | Edit | |
| 删除 | Delete | 不可恢复的删除；数据库用 Drop Database |
| 移除 | Remove | 仅解除关联、不销毁数据 |
| 卸载 | Uninstall | |
| 安装 | Install | |
| 升级 | Upgrade | 版本升级；「更新」用 Update |
| 更新 | Update | |
| 启动 | Start | |
| 停止 | Stop | |
| 重启 | Restart | |
| 暂停 | Pause | |
| 恢复 | Resume | 暂停后继续；数据恢复用「还原」 |
| 启用 / 停用 | Enable / Disable | |
| 复制 | Copy | |
| 下载 / 上传 | Download / Upload | |
| 导入 / 导出 | Import / Export | |
| 还原 | Restore | 备份还原 |
| 分析 | Analyze | AI 分析按钮 |
| 清理 | Clean | 清理缓存/镜像等 |
| 清空 | Clear | 清空日志/对话 |
| 测试连接 | Test Connection | |
| 设为默认 | Set as Default | |
| 一键…… | One-Click …… | 如「一键升级」One-Click Upgrade；按钮文案可省略 One-Click |
| 前往更新 | Go to Update | |
| 返回 | Back | |
| 上一页 / 下一页 | Prev / Next | |
| 操作 | Actions | 表头 |
| 查看详情 | View Details | |

### 2. 状态

| 中文 | English | 备注 |
|---|---|---|
| 状态 | Status | |
| 运行中 | Running | 容器/服务 |
| 已停止 | Stopped | |
| 在线 / 离线 | Online / Offline | 节点 |
| 正常 | Healthy | 健康检查/总览；监控状态用 Normal 亦可，保持同页一致 |
| 异常 | Abnormal | |
| 告警中 | Alerting | |
| 未知 | Unknown | |
| 已取消 | Cancelled | 英式拼写，与现有 EN_DICT 一致 |
| 部分生效 | Partial | |
| 加载中 | Loading | |
| 请求失败 | Request failed | 句式，首字母大写、无句号 |
| 已启用 / 已停用 | Enabled / Disabled | |
| 已过期 | Expired | |
| 即将到期 | Expiring Soon | |
| 待处理 | Pending | |
| 进行中 | In Progress | |
| 成功 / 失败 | Success / Failed | |
| 暂无数据 | No data | 空状态 |
| 已是最新 | Up to date | |
| 有新版本 | Update available | |
| 落后节点 | Outdated Node | Agent `Commit SHA` 落后于主控 |

### 3. 节点 / Fleet

| 中文 | English | 备注 |
|---|---|---|
| 主控端 | Master | 对应 `panel-server`；不使用 Server / Controller |
| 受控节点 | Agent | 对应 `panel-agent`；泛指机器时可用 Node |
| 节点 | Node | |
| 节点与资产 | Nodes & Assets | |
| 本机 | Local | 主控所在机器（`MASTER`） |
| 跨节点汇总 | Fleet Overview | |
| 跨节点资源 | Fleet Resources | |
| 分组 | Group | 节点分组 |
| 标签 | Tag | |
| 商家 | Provider | 资产字段（VPS 供应商） |
| 到期时间 | Expires | 表头；表单标签用 Expiry Date |
| 计费周期 | Billing Cycle | |
| 续费价格 | Renewal Price | |
| 月流量配额 | Monthly Traffic Quota | 留空或 0 = 无限 `∞`（Unlimited） |
| 重置日 | Reset Day | 流量重置日 |
| 仅升级落后节点 | Upgrade Outdated Only | |
| 一键同步升级 | Sync Upgrade | 顶栏横幅 |
| 节点授权 | Node Grant | |
| 接入令牌 | Enroll Token | `enroll_token` |
| 轮换令牌 | Rotate Token | |
| 证书指纹钉扎 | Certificate Pinning | SHA-256 指纹 |
| 延迟曲线 | Latency Chart | 多节点延迟/丢包 |
| 续费日历 | Renewal Calendar | |
| 账单导出 | Billing Export | CSV |
| 批量指令 | Batch Command | |
| 整机迁移 | Full Migration | `.pmig` 迁移包 |
| 解绑节点 | Unbind Node | |

### 4. 容器 / Compose

| 中文 | English | 备注 |
|---|---|---|
| 容器 | Container | |
| 应用 | Apps | 导航名；英文复数 |
| 应用商店 | App Store | 两词，Title Case |
| 我的应用 | My Apps | |
| 镜像 | Image | |
| 镜像加速 | Registry Mirror | 同步 Docker 镜像加速 = Sync Docker Registry Mirrors |
| 镜像仓库 | Registry | 「编辑仓库」= Edit Registry |
| 数据卷 | Volume | |
| 自定义网络 | Network | Docker network；避免与「网络」导航混淆时写 Docker Network |
| 编排 | Stack | 指 Compose 项目；完整说法 Compose Project |
| 删除编排 | Delete Stack | |
| 表单配置 | Form | 与 Compose YAML 切换 |
| 纳管 | Adopt | 自动发现的外部 Compose 项目 |
| 已发现项目 | Discovered Projects | |
| 拉新重建 | Pull & Recreate | |
| 镜像更新检测 | Image Update Check | |
| 定时更新策略 | Update Schedule | 选项：仅检测通知 Notify Only / 自动升级+回滚 Auto Upgrade + Rollback |
| 回滚 | Rollback | |
| 端口映射 | Port Mapping | |
| 挂载 | Mount | 容器内为 Bind Mount / Volume Mount |
| 环境变量 | Environment Variables | |
| 重启策略 | Restart Policy | |
| 资源限制 | Resource Limits | |
| 命令解析 | Parse Command | `docker run` 命令转表单 |
| 容器范围 | Container Scope | |
| 模板 | Template | 应用商店模板 |
| 导入模板 | Import Template | CasaOS / 1Panel / Compose |
| 绑域名 | Bind Domain | |

### 5. 网站 / 证书

| 中文 | English | 备注 |
|---|---|---|
| 网站 | Website | 导航复数 Websites |
| 站点 | Site | Tab 名 |
| 静态站 | Static Site | |
| 反向代理 | Reverse Proxy | |
| 上游 | Upstream | |
| 域名 | Domain | |
| 泛域名 | Wildcard Domain | |
| 证书 | Certificate | |
| 申请证书 | Request Certificate | |
| 自动续签 | Auto-Renew | |
| 签发 | Issue | ACME 签发 |
| 剩余天数 | Days Left | |
| 一键 HTTPS | One-Click HTTPS | |
| 强制 HTTPS | Force HTTPS | |
| 解析记录 | DNS Record | |
| 解析服务商 | DNS Provider | |
| 动态域名 | DDNS | |
| 站点日志 | Site Logs | |
| 访问日志 / 错误日志 | Access Log / Error Log | |
| 重载配置 | Reload Config | Nginx reload |
| 网站引擎 | Web Engine | OpenResty / Nginx |
| 状态页 | Status Page | 公开探针页 `/status/{slug}` |
| 建站向导 | Site Wizard | |
| 放行端口 | Open Port | 防火墙放行 |

### 6. 数据库

| 中文 | English | 备注 |
|---|---|---|
| 数据库 | Database | |
| 实例 | Instance | |
| 引擎 | Engine | |
| 容器部署 | Container | 部署方式；副标题 Docker |
| 宿主机原生 | Native | 部署方式；systemd |
| 管理员用户 / 密码 | Admin User / Password | |
| 业务库 | App Database | |
| 删除库 | Drop Database | |
| 连接信息 | Connection Info | |
| 复制连接信息 | Copy Connection Info | |
| SQL 控制台 | SQL Console | |
| 字符集 | Charset | |
| 参数配置 | Parameters | |

### 7. 网络

| 中文 | English | 备注 |
|---|---|---|
| 网络 | Network | |
| 端口转发 | Port Forward | |
| 转发规则 | Forward Rule | |
| 隧道 | Tunnel | |
| 防火墙 | Firewall | |
| 放行 / 拦截 | Allow / Block | 防火墙规则 |
| 组网 | Mesh Network | WireGuard 自动 Mesh |
| 负载均衡 | Load Balancing | |
| 测速 | Speed Test | |
| 延迟 / 丢包 | Latency / Packet Loss | |
| 工具箱 | Toolbox | |
| 二维码导入 | QR Import | |
| 混淆 | Obfuscation | Salamander |
| 监听端口 | Listen Port | |
| 安全入口 | Security Entrance | 隐藏登录路径；`Entrance Code` 保留为字段名 |

### 8. 主机 / 磁盘 / 进程

| 中文 | English | 备注 |
|---|---|---|
| 主机 | Host | |
| 进程 | Process | |
| 服务 | Service | systemd 服务 |
| 进程与服务 | Procs & Services | 与 EN_DICT 一致 |
| 磁盘 | Disk | 导航复数 Disks |
| 挂载点 | Mount Point | |
| 磁盘与挂载 | Disks & Mounts | |
| 磁盘测速 | Disk Benchmark | |
| 顺序读写 | Sequential Read/Write | |
| 随机读写 | Random Read/Write | 4K |
| 磁盘健康 | Disk Health | S.M.A.R.T. 保留原文 |
| 内核调优 | Kernel Tuning | |
| 主机名 | Hostname | |
| 时间同步 | Time Sync | NTP |
| 终端 | Terminal | |
| 文件 | Files | 文件管理器 File Manager |
| 回收站 | Trash | |
| 快照 | Snapshot | |
| 权限 | Permissions | `chmod`；RBAC 用 Permission（见 §11） |
| 修改所有者 | Change Owner | |
| 计划任务 | Cron Jobs | 导航 Crons |
| 日志轮转 | Log Rotation | |

### 9. 监控 / 告警

| 中文 | English | 备注 |
|---|---|---|
| 监控 | Monitor | 导航复数 Monitors |
| 告警 | Alert | |
| 告警规则 | Alert Rule | |
| 告警事件 | Alert Event | |
| 告警预设 | Alert Presets | |
| 维护静默 | Maintenance Silence | 维护窗口内不发告警 |
| 免打扰 | Do Not Disturb | |
| 拨测 | Probe | 泛指；强调可用性用 Uptime Check |
| 省市三网拨测 | Province/City ISP Probe | |
| 通知渠道 | Notification Channel | |
| 通知 | Notification | |
| 推送 | Push | |
| 阈值 | Threshold | |
| 持续时间 | Duration | |
| 巡检 | Inspection | AI 自动巡检 = AI Auto Inspection |
| 根因分析 | Root Cause Analysis | |
| 简报 | Brief | |
| 指标 | Metrics | |
| 资源占用 | Resource Usage | |
| 实时网速 | Live Bandwidth | |
| 月流量 | Monthly Traffic | |
| 历史记录 | History | |

### 10. 备份

| 中文 | English | 备注 |
|---|---|---|
| 备份 | Backup | 导航复数 Backups |
| 备份与恢复 | Backups & Restore | |
| 备份目标 | Backup Target | Local / S3 / WebDAV / SFTP |
| 立即备份 | Back Up Now | |
| 保留策略 | Retention Policy | |
| 加密 | Encryption | AES-256-GCM |
| 快照时间线 | Snapshot Timeline | 「时光机备份」= Time Machine Backup |
| 还原 | Restore | |
| 整机迁移 | Full Migration | 迁移包 `.pmig` |
| 迁移包 | Migration Package | |
| 恢复前备份 | Pre-Restore Backup | |
| 备份中心 | Backup Center | |

### 11. 安全 / 认证 / RBAC

| 中文 | English | 备注 |
|---|---|---|
| 安全 | Security | |
| 安全与审计 | Security & Audit | |
| 审计日志 | Audit Log | |
| 清空日志 | Clear Logs | |
| 登录 | Sign In | 按钮用 Sign In；名词（页面/标题）用 Login |
| 退出登录 | Sign Out | |
| 当前密码 / 新密码 | Current Password / New Password | |
| 双因素认证 | Two-Factor Authentication (2FA) | |
| 备用恢复码 | Recovery Codes | |
| 拉黑 | Blacklist | 动词；状态「已拉黑」= Blacklisted |
| 黑名单 | Blacklist | 登录失败 24h IP 黑名单 |
| 白名单 | Allowlist | 文档用 Allowlist；`panel info` 输出按原样 |
| 防爆破 | Brute-Force Protection | sshguard |
| 入侵防护 | Intrusion Protection | |
| 安全基线 | Security Baseline | |
| 漏洞扫描 | Vulnerability Scan | CVE |
| 角色 | Role | `admin` / `operator` / `viewer` |
| 用户 | User | |
| 权限矩阵 | Permission Matrix | |
| 节点授权 | Node Grant | |
| 容器范围 | Container Scope | |
| API 令牌 | API Token | |
| 会话 | Session | |
| 二次确认 | Confirmation | 高危操作确认；请求头 `X-Confirm-Action: true` |
| 高危 | High-Risk | |
| 只读 | Read-Only | |
| 脱敏 | Masked | 敏感信息遮蔽 |
| 无权限 | Access denied | |

### 12. 设置

| 中文 | English | 备注 |
|---|---|---|
| 设置 | Settings | |
| 系统设置 | System Settings | |
| 账号安全 | Account Security | |
| 面板 HTTPS | Panel HTTPS | |
| 面板端口 | Panel Port | |
| 语言 | Language | |
| 主题 | Theme | 浅色 Light / 深色 Dark |
| 小白模式 | Simple Mode | |
| 极客模式 | Geek Mode | |
| 自定义菜单 | Customize Menu | |
| AI 助手 | AI Assistant | |
| 模型源 | Model Provider | 「我的 AI 模型源」= My AI Providers |
| 自动只读 | Auto Read-Only | AI 自动执行只读诊断命令 |
| 高级选项 | Advanced Options | |
| 版本更新 | Version Update | |
| 当前版本 | Current Version | |
| 检查更新 | Check for Updates | |
| 暂时忽略 | Dismiss | |
| 数据目录 | Data Directory | |
| 数据保留天数 | Data Retention (Days) | |
| API 令牌 | API Token | |
| 演示模式 | Demo Mode | `PANEL_DEMO_MODE=1` |

### 13. 翻译风格约定

1. **按钮用动词原形**：`Save`、`Delete`、`Restart`，不加 `Please` / `You can`，不写成名词（~~Deletion~~）或进行时。
2. **Title Case 规则**：按钮、标签页、表头、弹窗标题、导航使用 Title Case（`Backups & Restore`）；冠词、连词、≤3 字母介词（a/an/the/and/or/of/in/on/to/for）保持小写（首词除外）。**句子**（提示、错误、空状态、描述）使用 Sentence case，末尾不加句号（多句提示除外）。
3. **避免「您」直译**：不译为 `You/Your` 开头的客套话；用祈使句或中性陈述（「请先保存」→ `Save first`，「您的服务器桌面还是空的」→ `No services yet`）。必要时用 `your` 但不要堆叠。
4. **占位符必须保持一致**：`{var}`、`{0}`、`%s` 等占位符原样保留，名称与数量与中文 key 完全一致，不得翻译或增删；顺序可按英文语序调整（`已选择 {n} 项` → `{n} selected`）。
5. **保留 key=中文原文**：`EN_DICT` 的 key 必须与界面中文文案逐字相同（含标点、空格、全半角），不得"顺手润色"；中文文案变更时 key 与词典同步修改。
6. **术语一致**：同一中文词全站只用一种英文译名，以本表为准；新词先补本表再补 `EN_DICT`。
7. **代码样式文本不译**：命令、路径、端口、环境变量、API 路径、HTTP 头、产品名（Docker / Compose / Nginx / OpenResty / WireGuard / Telegram / Cloudflare 等）、`S.M.A.R.T.`、`2FA` 等保持原样。
8. **单复数**：导航与表头用复数名词（`Websites`、`Backups`），单项操作用单数（`Delete Website`）。
9. **数字与单位**：保留原单位与大小写（`GiB`、`MB/s`、`IOPS`）；英文数字使用千分位逗号。
10. **长度控制**：按钮与 Tab 尽量 ≤ 2 个单词；表头可使用缩写（`Mem`、`Procs`），tooltip / 描述处给出全称。
