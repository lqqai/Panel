# WAF & Access Protection / WAF 与访问防护

> 适用于 Panel 节点级 Nginx / OpenResty 访问防护（`internal/agentcore/waf/`、`internal/agentcore/website/waf_apply.go`、`internal/server/api/handlers_waf.go`）。

## 1. 功能组成

1. **站点级限速（Nginx `limit_req` / `limit_conn`）**
   - 每个站点在安全配置（`PUT /api/v1/websites/{id}/security`）中可配置请求速率（`rate` / `unit: s|m`）、突发桶（`burst`）、`nodelay`、并发连接上限（`conn_limit`）与状态码（默认 `429`）。
   - `limit_req_zone` / `limit_conn_zone` 必须位于 Nginx `http {}` 块中，由受管片段 `panel-waf.conf`（`conf.d`）统一声明；站点 vhost 内注入 `# Panel WAF (managed)` 块。
   - 每次写入前保留配置快照，调用 `nginx -t` 校验；校验失败自动回滚 `panel-waf.conf` 与 vhost。

2. **IP 黑白名单（站点级 + 全局级）**
   - 支持 IPv4、IPv6 与 CIDR，统一经 `waf.NormalizeList` 规范化与严格校验（拒绝分号、换行、非合法地址等注入字符）。
   - 全局列表（`PUT /api/v1/waf/global`）对全部受管站点生效，不影响面板管理端口（`:18888`）。

3. **国家 / 地区屏蔽（GeoIP CIDR 方案）**
   - 通用 OpenResty / Nginx 二进制通常未内置 `ngx_http_geoip2_module`，因此采用 **主控/节点拉取国家 CIDR 列表并本地缓存 → 编译为 Nginx `geo` 映射片段** 的可落地方案。
   - 支持 `block`（黑名单）与 `allow`（白名单）两种模式；可通过 `GET /api/v1/waf/geo` 查看缓存状态，`POST /api/v1/waf/geo/refresh` 刷新，后台任务每 6 小时自动更新已缓存的过期国家列表。

4. **fail2ban / CrowdSec / SSH Guard 联动**
   - 自动探测宿主机上的 `fail2ban-client` 与 `cscli`；全部外部命令均使用参数数组执行，严禁拼 shell。
   - 统一聚合以下来源到可视化封禁列表（`GET /api/v1/waf/bans`）：`sshguard`（面板 SSH 防爆破）、`fail2ban`、`crowdsec`、`manual`（面板手动封禁）、`site`（站点 deny 规则）。
   - 支持手动封禁（`POST /api/v1/waf/bans`）、批量解封（`POST /api/v1/waf/bans/unban`），以及导出 CSV/JSON。
   - 统计 Nginx 访问日志中近期 `403` / `429` / `444` 命中 Top IP（`GET /api/v1/waf/hits`）。

5. **Cloudflare WAF 联动**
   - 在「网络 → Cloudflare → WAF 同步」中，内置规则源 `panel_waf` 自动导出全局 `deny` IP 列表与已启用站点的国家屏蔽列表，经差异预览（`POST /api/v1/cloudflare/accounts/{id}/zones/{zid}/waf/diff`）审核后同步至 Cloudflare Rulesets API（`http_request_firewall_custom`）。

## 2. 安全护栏

- **防自锁**：拒绝将当前操作者 IP 加入全局 deny 或手动封禁；远程节点通过主控透传 `X-Panel-Client-IP`（仅信任 `usr_agent` 内部身份）。
- **高危确认与审计**：全局规则变更、手动封禁、批量解封均强制要求 `X-Confirm-Action: true` 并写入 `security` 审计日志。
- **非 Linux 优雅降级**：Windows / 无 Nginx 环境以模拟模式运行，外部引擎返回不可用状态，不产生 500。
