**中文** | [English](Multi-Node-Agent.en)

# 多节点接入

Panel 采用「主控 + 轻量 Agent」架构：被控节点上运行 `panel-agent`，由 Agent **主动出站**连接主控的 Agent Hub（默认 `:19999`，TLS / WSS）。因此被控节点不需要对公网开放任何面板业务端口，位于 NAT / 内网后的机器也能接入。

```text
浏览器 ──HTTPS──> 主控 panel-server (:18888)
                      │ X-Node-ID: local  → 进程内直接执行
                      │ X-Node-ID: <节点> → 经 Agent Hub 转发
                      ▼
           Agent Hub (:19999, wss://…/ws/agent)  <── 出站 WSS ──  panel-agent（各 VPS）
```

## 接入一台新节点

1. 在主控 UI 的「节点」页添加节点，系统会创建一个待接入节点，并生成**一次性注册 Token**与**单行安装命令**（对应接口 `POST /api/v1/nodes`）。
2. 在目标 VPS 上以 root 执行该命令。命令实际请求的是主控动态生成的脚本 `GET /api/v1/agent/install.sh?token=…&node_id=…`，可选参数 `web_port`（Agent 自带 Web UI 端口，`0` / `off` 表示关闭）。
3. 脚本会：
   - 识别架构（`amd64` / `arm64`），从主控 `GET /api/v1/agent/binary` 下载 Agent（请求头携带 `X-Enroll-Token`），并在主控能提供校验值时核对 SHA-256；
   - 若使用自签名证书或 IP 直连，则对主控证书做 SPKI 公钥钉扎，并向 Agent 传入 `--tls-sha256` 指纹；
   - 写入 `/etc/panel-agent/env`（`PANEL_ENROLL_TOKEN`、`PANEL_WEB_PORT`，权限 `0600`）与 `/etc/systemd/system/panel-agent.service`，然后 `systemctl enable` 并重启 `panel-agent`；
   - 在 `ufw` / `firewalld` 启用时放行 Agent 的 Web 端口。
4. 约几秒后节点在「节点」页变为在线。

生成的 systemd 服务的启动命令形如：

```text
/opt/panel/panel-agent --master wss://<主控>:19999/ws/agent --node-id <节点ID> --data /opt/panel/agent-data [--tls-sha256 <指纹>]
```

> 脚本使用的主控地址来自你访问面板时的 `Host`。通过域名 + ACME 证书访问时不会附带 `--tls-sha256`；通过 IP 访问或使用自签名证书时会固定证书指纹。请用你希望 Agent 长期使用的地址打开面板再复制安装命令。

## Agent 命令行参数

| 参数 | 环境变量 | 说明 |
|---|---|---|
| `--master` | `PANEL_MASTER_URL` | 主控 WebSocket 地址，如 `wss://198.51.100.10:19999/ws/agent` |
| `--token` | `PANEL_ENROLL_TOKEN` | 节点注册 Token |
| `--node-id` | `PANEL_NODE_ID` | 分配到的节点 ID |
| `--data` | — | Agent 状态目录（root 默认 `/opt/panel/agent-data`） |
| `--web-port` | `PANEL_WEB_PORT` | Agent 独立 Web UI 端口（默认 `18888`；`0` 或 `off` 关闭） |
| `--tls-sha256` | `PANEL_TLS_SHA256` | 固定主控 TLS 叶子证书的 SHA-256 指纹 |
| `--version` | — | 打印版本并退出 |

轻量版 Agent（构建标签 `agent_lite`，不含前端，体积更小）在 Release 中以 `panel-agent-lite-linux-<arch>` 提供，适合「纯受控」场景。

## 管理节点

- **资产信息**：为每个节点记录商家、分组、到期时间、计费周期、续费价格、币种、月流量配额与重置日、备注；留空或 `0` 的流量配额表示无限（`∞`）。到期与流量配额（80% / 95%）会触发提醒，参见[告警与通知](Alerts-and-Notifications)。
- **跨节点汇总**：一屏查看所有在线节点的容器、网站、证书与告警。
- **升级 Agent**：主控会对比节点的 `Commit SHA`，标出落后节点；可单节点升级，也可「仅升级落后节点」（`POST /api/v1/nodes/upgrade-all`，支持 `only_outdated` / `node_ids`）。Agent 升级带 `--version` 预检与看门狗：新版本启动失败时，`ExecStopPost` 会自动把 `panel-agent.bak` 换回。
- **批量操作**：按分组批量下发指令（`POST /api/v1/nodes/batch-exec`）、文件分发（`batch-file`）与 Compose。
- **令牌轮换 / 删除**：`POST /api/v1/nodes/{id}/rotate-token` 轮换接入令牌；删除节点需要 `X-Confirm-Action: true` 的二次确认。
- **自带 Web UI**：Agent 默认还会在自身 `:18888` 提供一个独立 Web UI，账号与安全入口与主控同步；不需要时用 `--web-port 0` 关闭。
- **WireGuard 组网**：可选的内核态 WireGuard（`wg0`）自动 Mesh，默认网段 `10.66.0.0/24`、UDP `51820`；公网节点点对点直连，NAT 节点通过主控中继（`PersistentKeepalive=25`）。端口转发的目标填写另一节点的 `wg0` 地址时，流量自动走加密隧道。

## 常见问题

- 节点一直离线：先在节点上看 `journalctl -u panel-agent -f`，再确认主控的 `19999/tcp` 对该节点可达、云安全组已放行。更多见[故障排查](Troubleshooting)。
- 主控换了证书 / 域名后节点掉线：参见故障排查中的「Agent 无法连接」。

---

**依据**：`internal/server/api/handlers_nodes.go`（`handleAgentInstallScript` 生成的脚本内容：路径、`env` 文件、systemd 单元、`--tls-sha256`、`ExecStopPost` 回滚）、`internal/server/api/server_routes.go`（`/ws/agent`、`/api/v1/agent/install.sh`、`/api/v1/agent/binary`、`/api/v1/nodes/*`）、`cmd/panel-agent/main.go`（flag 与环境变量）、`.github/workflows/release.yml`（`panel-agent-lite-linux-*`）、`docs/ARCHITECTURE.md`（拓扑、WireGuard、`X-Node-ID`）、`CHANGELOG.md`（v1.0.0 节点资产 / `only_outdated`、v1.0.2 Hub 证书逻辑）。
