**中文** | [English](Troubleshooting.en)

# 故障排查

先收集三样信息，大多数问题就能定位：

```bash
systemctl status panel-server                 # 服务是否在运行
journalctl -u panel-server -n 200 --no-pager  # 最近日志
panel info                                    # 端口、安全入口、白名单、黑名单数量
```

面板自带健康检查接口：`curl -k https://127.0.0.1:18888/api/v1/health`（把端口换成你实际的 Web 端口）。日志级别与格式可用环境变量 `PANEL_LOG_LEVEL`、`PANEL_LOG_FORMAT=text|json` 调整（通过 `systemctl edit panel-server` 添加 `Environment=`，再重启服务）。

## 打不开网页

| 现象 | 可能原因与处理 |
|---|---|
| 连接超时 | 云厂商安全组 / 服务器防火墙没放行 Web 端口（默认 `18888/tcp`）。安装脚本只会在 `ufw` / `firewalld` 启用时自动放行 |
| 连接被拒绝 | `panel-server` 没在运行，或端口不对：看 `systemctl status panel-server` 与 `panel info` |
| 服务反复重启，日志有 `web listen …` / `api listen …` 错误 | 端口被其它进程占用。用 `ss -lntp` 找出占用者，或用 `--web-port` / `--api-port` 重新安装改端口 |
| 空白 404 页 | 已启用**隐藏安全入口**。请访问 `https://<IP>:<端口>/<入口码>`（或 `/entrance/<入口码>`）；忘了入口码用 `panel info` 查看 |
| 浏览器提示证书不受信任 | 默认是自签名证书，属预期；为面板绑定域名与 ACME 证书即可消除。使用 `https://` 而不是 `http://` 访问 |
| `403 IP not in whitelist` | 当前 IP 不在 IP 白名单内：`panel reset-whitelist` |
| `403`，提示 IP 被封 24 小时 | 登录 / 入口 / 2FA 累计失败 5 次触发：`panel reset-blacklist <IP>`；见 [CLI 救援命令](CLI-Rescue) |

## 登录问题

- 忘记密码：`panel reset-password`。
- 2FA 无法通过：确认手机时间准确；设备丢失用 `panel reset-2fa`。
- 登录后立即掉线：服务端会话默认 7 天，可被吊销；如果刚执行过 `panel reset-password`，所有会话都会被注销，重新登录即可。

## 安装 / 更新失败

| 现象 | 处理 |
|---|---|
| `Please run as root` | 用 root 或 `sudo bash` 运行 |
| `Unsupported arch` | 仅支持 `x86_64` / `aarch64` |
| `SHA-256 mismatch` / 下载 `checksums.txt` 失败 | 网络被劫持或镜像不完整，重试；仅在自建内网镜像时才用 `PANEL_SKIP_CHECKSUM=1` |
| 更新后起不来 | `update.sh` 会在新版本启动失败时自动回滚二进制与数据库。手动恢复所用的备份：`<数据目录>/backups/pre-update-<ts>.db` 与 `/opt/panel/panel-server.bak` |
| 数据库升级失败 | 每次 schema 升级前自动备份到 `backups/pre-migrate-vN-<ts>.db`，失败已自动回滚；可停止服务后把该备份复制回 `panel.db` |

## Agent / 多节点

**节点一直显示离线或无法接入**

1. 在节点上：`systemctl status panel-agent`、`journalctl -u panel-agent -f`，看连接错误。
2. 确认节点能访问主控的 Hub 端口（默认 `19999/tcp`）：`curl -vk https://<主控>:19999/` 能建立 TLS 即可；云安全组需放行。
3. **证书指纹不匹配**：通过 IP 接入时，Agent 的 `--tls-sha256` 固定了主控自签名证书指纹。如果你执行过 `panel reset-https`（会重新生成自签名证书）或换了证书，需要用新的安装命令重新安装 Agent。
4. 通过域名 + ACME 证书接入的 Agent 不会固定指纹；主控更换为域名证书后，IP 直连的 Agent 仍然应该得到稳定的自签名证书（v1.0.2 已修复此问题，请确认主控与 Agent 都升级到较新版本）。
5. 改过 Hub 端口 / 域名：Agent 单元里的 `--master` 是安装时写入的，需要重新安装或修改单元后重启。

**升级节点后掉线**：Agent 带 90 秒看门狗与 `ExecStopPost` 自动回滚（恢复 `panel-agent.bak`），稍等片刻；仍不恢复时登录节点查看 `journalctl -u panel-agent`。

## 容器与网站

- 反向代理站点 502：先确认上游容器在运行、端口映射正确；Panel 提供上游 502 检测与一键重启容器。
- 保存站点配置失败：Panel 在写入后会执行 `nginx -t`，不通过会自动回滚；日志里能看到具体的语法错误。
- 证书申请失败：HTTP-01 要求域名已解析到该服务器且 `80` 端口可从公网访问；DNS-01 要求选择了正确的 DNS 服务商账号。详见[网站与证书](Websites-and-Certs)。
- Docker 方式部署的面板看不到宿主机的容器：需要挂载 `/var/run/docker.sock`，见[安装与端口](Install-and-Ports)。

## 通知

- Telegram 报 409：同一个 Bot Token 被其它程序轮询或设置了 Webhook，见[告警与通知](Alerts-and-Notifications)。
- 收不到通知：先在渠道页点击「测试」；再检查该渠道是否订阅了对应事件类别（`alert` / `cert` / `backup` / …），以及是否处于维护静默窗口。

## 仍然无法解决？

带上 `panel info` 的输出（注意隐去安全入口）与相关日志，到仓库提交 Issue；安全相关问题请按 [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md) 私下报告。

---

**依据**：`cmd/panel-server/main.go`（监听错误信息、`NewTLSOrRedirectListener`、救援命令）、`internal/auth/auth.go`（失败计数与封禁）、`internal/auth/middleware.go` / `internal/server/api/handlers_auth.go`（`IP not in whitelist`）、`scripts/install.sh`、`scripts/update.sh`（`pre-update-*.db`、`.bak` 回滚）、`internal/store/store.go`（`pre-migrate`）、`internal/server/api/handlers_nodes.go`（Agent 单元、`--tls-sha256`、`ExecStopPost`）、`CHANGELOG.md`（v1.0.2 Hub 证书修复、v1.0.0 Agent 升级看门狗）、`internal/logging`（`PANEL_LOG_LEVEL` / `PANEL_LOG_FORMAT`）、`Dockerfile`（健康检查）。
