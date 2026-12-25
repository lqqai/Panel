**中文** | [English](Websites-and-Certs.en)

# 网站与证书

Panel 的网站模块保持轻量：原生支持 **静态站** 与 **OpenResty / Nginx 反向代理**（数据库里站点类型为 `proxy` / `static` / `custom`）。**不内置 PHP-FPM**；运行 WordPress 等 PHP 应用请使用[应用商店](App-Store)的 WordPress + MariaDB 模板，再用反向代理站点绑定域名。Node.js / Python / Go / 前端静态项目推荐使用「运行环境与部署 → Git 部署」。

## 建站流程

1. **安装 Web 引擎**：Panel 不预装 Nginx / OpenResty。在「网站」里按需选择引擎（`nginx` 或 `openresty`）与版本一键安装，也可卸载；对已有的 Nginx 配置，可「扫描并纳管」（`discovered` / `adopt`）。
2. **新建站点**：填写域名、类型（反向代理 / 静态站 / 自定义配置）、上游地址或根目录、是否启用 WebSocket、HTTP/2 等。Panel 自动生成 vhost 并校验。
3. **解析域名**：小白模式下的 3 步建站向导会读取运行中的容器端口预填上游，生成 Cloudflare / 阿里云 / 腾讯云的 A 记录对照表，并可一键放行 `80/443`。
4. **开启 HTTPS**：站点支持「一键开启 HTTPS」——优先匹配已有的泛域名证书，否则就地签发并绑定。

## 配置安全网

- 修改前自动做配置快照（保留最近 5 版），支持一键回滚；写入后用 `nginx -t` 校验，不通过自动回滚。
- 自定义片段写在 `panel-extra/*.extra.conf` 中；若检测到主 `.conf` 被手工改动，会提示并避免覆盖。
- 反向代理站点会做**上游 502 健康检测**，并提供一键重启容器 / AI 排查。
- **防扫源站**：开启默认 Catch-All 阻断后，未绑定域名的请求直接 `return 444`，TLS 握手使用 `ssl_reject_handshake on`，避免通过直接扫描公网 IP 暴露证书域名。
- 站点访问日志可实时查看、清空；站点级安全选项可在站点详情中配置。

## HTTPS 证书（ACME）

| 项 | 说明 |
|---|---|
| 签发方式 | ACME 自动签发（`/api/v1/certs/issue`），验证方式 **DNS-01**（支持泛域名）或 **HTTP-01**；也可上传已有证书 |
| CA | Let's Encrypt、ZeroSSL（后者可配置 EAB） |
| DNS 服务商 | Cloudflare、DNSPod、阿里云 DNS（`alidns`）、腾讯云（`tencentcloud`）、华为云（`huaweicloud`）、Porkbun、AWS Route 53，共 7 家 |
| 自动续期 | 证书可单独开关自动续期，到期前 7 天自动续签 |
| 多节点 | 远程节点支持远程 HTTP-01 验证；证书可同步分发到选定节点，节点断线重连后自动补偿同步 |
| 展示 | 列表显示到期时间、剩余天数与续期状态 |

证书私钥经凭据保险箱（AES-256-GCM）加密后存储；API 不会回传明文。

## 面板自身的 HTTPS

生产环境的 Linux 上，面板 Web 端口与 Agent Hub 始终使用 TLS：首次启动生成自签名证书。你可以在「设置」中上传证书或为面板域名签发 ACME 证书（`/api/v1/settings/tls/*`）。证书热重载，无需重启。如果证书出了问题，用 [`panel reset-https`](CLI-Rescue) 清除并回到自签名。

> Agent 以公网 IP 直连时会固定自签名证书的指纹；域名 + ACME 证书则按 SNI 返回域名证书。详见[多节点接入](Multi-Node-Agent)。

## DDNS 与 DNS 记录

Panel 复用同样的 DNS 服务商账号提供 **DDNS 动态域名**调度（`/api/v1/ddns`），可检测当前公网 IP 并定时更新记录。

---

**依据**：`README.md`（网站定位、PHP / WordPress 说明）、`docs/ARCHITECTURE.md`（站点类型、`default-block`、配置快照、证书与 ACME 账户 schema、DNS 服务商）、`internal/server/api/server_routes.go`（`/api/v1/websites/*`、`/api/v1/certs/*`、`/api/v1/ddns*`、`/api/v1/settings/tls*`）、`internal/server/acme/acme.go`（DNS 服务商 `case` 列表）、`CHANGELOG.md`（v1.0.0 `panel-extra`、`nginx -t` 回滚、远程 HTTP-01；v1.0.7 一键 HTTPS、7 天自动续签、502 检测；v1.0.3 建站向导）、`cmd/panel-server/main.go`（TLS 热重载与自签名证书）。
