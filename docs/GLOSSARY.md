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
