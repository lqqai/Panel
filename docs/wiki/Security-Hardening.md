**中文** | [English](Security-Hardening.en)

# 安全加固

本页列出 Panel 已实现的安全机制，以及建议的加固清单。漏洞披露流程见仓库 [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md)：请通过 GitHub Security Advisories 私下报告，不要在公开 Issue 中披露。

## 传输与入口

- **强制 HTTPS**：生产环境的 Linux 上，Web 端口 `:18888` 与 Agent Hub `:19999` 都使用 TLS；首次启动生成自签名证书，可替换为 ACME / 上传的证书并热重载。Agent 支持 SHA-256 指纹 / SPKI 钉扎。
- **隐藏安全入口**：设置入口码后，访问 `/entrance/<code>` 才会种下入口 Cookie；未携带入口 Cookie 的请求（除合法 API / Agent 路由外）直接返回**空 404**，不暴露跳转页或 Server 指纹。用 `panel info` 查看、`panel reset-entrance [code]` 重设或清除。
- **IP 白名单**：面板设置（`ip_whitelist`）支持 IP 白名单；不在名单内的来源在入口、登录与 2FA 校验时会得到 `403`。配错把自己锁在门外时，用 `panel reset-whitelist` 清空。
- **跨站防护**：跨源的写请求会被 CSRF 校验拒绝；会话 Cookie 为 `HttpOnly + SameSite=Strict`。

## 账号、2FA 与会话

- **密码**：Argon2id 存储。初始密码为 128 位随机值（`init_admin.txt`，`0600`）。
- **登录防爆破**：按 IP 记录失败次数——错误的安全入口、错误的用户名 / 密码、无效的 2FA 票据都会计数，**累计失败 5 次，该 IP 被加入黑名单 24 小时**，并写入安全审计（`ip_banned_24h`）。黑名单可在界面（安全页）查看、手动封禁 / 解封 / 清空，也可用 `panel reset-blacklist [ip]` 处理。登录接口另有按 IP 的请求限流。
- **TOTP 2FA**：密码通过后签发 3 分钟有效、绑定来源 IP 的一次性票据，再校验 6 位动态码（带防重放）或**一次性备用恢复码**。设置页的二维码由后端离线生成。丢失设备用 `panel reset-2fa`。
- **会话**：服务端会话默认有效期 7 天，可查看全部在线设备并单条吊销。
- **API Token**：支持作用域（scope）、IP 限制与过期时间，适合 CI/CD 与 Prometheus。

## 权限（RBAC）

- 预置 `admin` / `operator` / `viewer` 三种角色，也可创建**自定义角色**并配置 `(module, action)` 权限矩阵。
- 可按**节点**授权，甚至按节点上的**单个容器**授权——适合把某台机器或某个容器分享给朋友 / 合租伙伴。
- `viewer` 无法访问计划任务，并且看到的 `compose_yaml`、容器环境变量是脱敏的；非 `*` 作用域的令牌不能访问用户、密钥、会话、2FA、迁移与卸载接口。
- 开发者提示：新增路由必须在 `internal/auth/rbac.go` 中补充权限映射，未映射的路由对非管理员默认拒绝。

## 高危操作护栏

- 删除数据库 / 站点 / 容器 / Compose、强杀进程、清空回收站、令牌轮换、整机升级等接口强制校验请求头 `X-Confirm-Action: true`，前端对应有二次确认弹窗。
- **SSH 防锁死**：关闭密码登录前，强制确认当前用户 `~/.ssh/authorized_keys` 里至少有一条有效公钥；修改 `sshd` 端口时联动防火墙放行新端口。SSH 防爆破（`sshguard`）自动封禁，远程主机使用 TOFU `known_hosts`。
- **防火墙自动回退**：修改 `nftables` / `ufw` 规则后，15 秒内未收到前端确认会自动回退旧规则，避免把自己关在外面。
- **配置快照**：Nginx / sshd 等配置修改自动留存最近 5 版，可一键回滚。
- **文件回收站**：删除默认移入节点的隐藏目录 `.panel_trash`，可恢复或彻底清除。
- **防扫源站**：网站模块可开启 Catch-All 阻断（见[网站与证书](Websites-and-Certs)）。

## 数据与出站安全

- **凭据保险箱**：TOTP 密钥、DNS API Token、SSH 私钥、数据库密码、远程存储配置、通知 Token 等敏感数据使用 AES-256-GCM 加密落盘，主密钥为 `<数据目录>/master.key`（`0600`，也可由 `PANEL_MASTER_KEY` 注入）。请把它与数据库一起妥善备份。
- **SSRF 防护**：出站 HTTP 在**建立连接时**校验解析后的 IP，拒绝云 Metadata（`169.254.169.254` 等）、链路本地、未指定与组播地址；设置 `block_private_outbound=true` 后还可拒绝内网与回环地址。
- **审计日志**：变更类请求与安全事件都会记录，敏感字段脱敏；清空审计需要 `security:write` 权限并二次确认。
- **安全基线与 CVE**：内置安全基线体检（`/api/v1/security/baseline`）以及基于 OSV.dev 的 CVE 扫描与升级（仅展示有可用修复版本的条目）。

## 建议的加固清单

1. 安装后立刻修改初始密码，并开启 2FA，保存好备用恢复码。
2. 设置一个难以猜测的安全入口。
3. 为面板绑定域名并使用受信任的 ACME 证书。
4. 日常使用 `operator` / `viewer` 或自定义角色，减少直接使用 `admin`。
5. 云安全组只放行必要端口：`18888`（如有需要可用 IP 白名单限制）；没有远程节点时 `19999` 可不对外开放。
6. 配置[备份](Backup-and-Restore)并备份 `master.key`；配置[通知渠道](Alerts-and-Notifications)以便收到安全事件。
7. 定期运行安全基线体检与 CVE 扫描，并及时[更新](Install-and-Ports)。

---

**依据**：`SECURITY.md`（纵深防御清单）、`internal/auth/auth.go`（`MaxFailedAttempts = 5`、`LockDuration = 24h`、`SessionTTL = 7d`、3 分钟 MFA 票据）、`internal/auth/middleware.go`（IP 黑名单拒绝、CSRF `40305`）、`internal/auth/rbac.go`（内置角色、未映射路由默认拒绝）、`cmd/panel-server/main.go`（`reset-*` 子命令）、`internal/server/api/server_routes.go`（`/api/v1/auth/*`、`/api/v1/security/ip-blacklist`、`/api/v1/firewall/*`、`/api/v1/ssh/*`）、`docs/ARCHITECTURE.md`（§3 安全体系）、`CHANGELOG.md`（v1.0.0 RBAC 脱敏、审计清空、SSRF、SSH 三模式认证）、`CONTRIBUTING.md`（RBAC 映射规则）。
