**中文** | [English](Backup-and-Restore.en)

# 备份与恢复

「运维 → 备份」（备份中心）负责把面板数据、数据库、网站与任意目录备份到本地或异地存储，并支持定时执行、保留策略、加密与一键恢复；「设置 → 迁移」用于整机迁移。

## 存储目标

| 类型 | 说明 |
|---|---|
| Local | 默认目标，文件保存在 `<数据目录>/backups/`（默认 `/opt/panel/data/backups/`） |
| S3 | S3 兼容对象存储（Endpoint / Bucket / AK / SK / 路径） |
| WebDAV | WebDAV 服务 |
| SFTP | 纯 Go SFTP v3 |

存储凭据由凭据保险箱（AES-256-GCM）加密保存；创建后可「测试连接」（`POST /api/v1/storages/{id}/test`）。

## 可备份的内容（category）

- **面板自身**（`panel`）：默认源 `panel.db`；
- **数据库**：PostgreSQL / MySQL / MariaDB / Redis 实例（需要选定数据库服务），导出为 `.sql.gz`；
- **网站**：按站点备份；
- **目录**：任意目录（需要填写源路径）。

应用商店里的应用也可以「一键备份到备份中心」，见[应用商店](App-Store)。

## 执行、加密与保留

- 备份以异步任务执行，可在任务抽屉里查看日志与取消；每条记录包含大小、SHA-256、是否加密与状态。
- **可选加密**：勾选后以 AES-256-GCM 分块加密，对象名以 `.enc` 结尾。
- **保留策略**：按份数保留，默认 `7`；清理严格按 `node_id` 隔离，不同节点互不影响。
- **远程节点**：备份类计划任务由主控统一调度，Agent 打包后传回主控再写入存储；失败由 Agent 通过事件回传并触发告警。
- 定时备份请在「计划任务」中创建，任务类型包括 `shell`、`db_backup`、`site_backup`、`dir_backup`、`url_check`、`disk_clean`、`log_rotate`，失败可通知（见[告警与通知](Alerts-and-Notifications)）。

## 恢复

在备份列表选择记录执行恢复（`POST /api/v1/backups/{id}/restore`），也可下载备份文件。安全措施：

- 目录恢复**禁止**目标为 `/`，并先复制到隔离暂存目录再落盘；
- 恢复面板数据前，会校验备份的 `PRAGMA user_version`（schema 版本），并自动生成 `backups/pre-restore-<时间戳>/` 备份；
- 恢复数据库、网站等高风险操作需要相应的 RBAC 权限。

## 整机迁移包

设置页可导出 / 导入迁移包（`POST /api/v1/settings/migration/export|import`）：

- 迁移包为 `.pmig`，**强制使用口令加密**（`PNLMIG1` 格式 + Argon2id 派生密钥 + AES-256-GCM）；
- 导入前校验 schema 版本并自动备份当前数据；
- 适用于换机、重装系统。迁移后请检查端口、证书与节点连接。

## 其它自动备份

- 数据库 schema 升级前：`backups/pre-migrate-vN-<时间戳>.db`；
- 通过 `panel update` 更新前：`backups/pre-update-<时间戳>.db`（保留最近 10 份）。

> 请遵循 3-2-1 原则：至少保留一份异地、且最好是加密的备份，并定期演练恢复。

---

**依据**：`internal/server/api/handlers_backups.go`（`category` 分支、默认 `panel.db`、保留默认 7、`.enc` 后缀、`backups/` 目录）、`internal/server/api/server_routes.go`（`/api/v1/storages*`、`/api/v1/backups*`、`/api/v1/settings/migration/*`、`/api/v1/crons*`）、`docs/ARCHITECTURE.md`（`storage_targets` 类型、`backup_records`、`cron_jobs.job_type`）、`CHANGELOG.md`（v1.0.0 备份加密 / 保留策略 / 迁移包 `PNLMIG1` / `pre-restore`、远程节点备份调度）、`scripts/update.sh`、`internal/store/store.go`。
