**中文** | [English](Install-and-Ports.en)

# 安装与端口

## 默认端口

| 端口 | 协议 | 用途 | 配置项 |
|---|---|---|---|
| `18888` | TCP（HTTPS，生产环境强制） | Web UI 与同源 API / WebSocket | `--web-port` / `PANEL_WEB_PORT` |
| `19999` | TCP（TLS / WSS） | Agent Hub：远程 `panel-agent` 注册、心跳与 RPC 通道 | `--api-port`（别名 `--hub-port`）/ `PANEL_API_PORT` |
| `51820` | UDP | WireGuard（`wg0`）默认监听端口，仅在使用组网功能时 | 组网设置（`wg_networks.listen_port` 默认值） |

要点：
- 两个端口必须不同；有效范围 `1–65535`。安装脚本会检测端口是否已被其它进程占用，交互模式下会二次确认。
- 端口会写入数据库设置（`web_port` / `api_port`），并通过环境变量 `PANEL_WEB_PORT` / `PANEL_API_PORT` 覆盖；`panel info` 会显示当前生效的值。
- 监听地址可用 `PANEL_WEB_HOST`、`PANEL_API_HOST` 限定（例如只监听 `127.0.0.1`）。

## 安装脚本选项

```text
install.sh [options]
  -p, --web-port <port>     Web UI / HTTPS 端口（默认 18888）
      --api-port <port>     Agent Hub / API 端口（默认 19999，别名 --hub-port）
      --data-dir <dir>      数据目录（默认 /opt/panel/data）
  -y, --yes, --non-interactive   跳过交互提示
  -h, --help
```

环境变量：

| 变量 | 作用 |
|---|---|
| `PANEL_WEB_PORT` / `PANEL_API_PORT` / `PANEL_DATA_DIR` | 同上述选项 |
| `PANEL_NON_INTERACTIVE=1` | 跳过交互提示 |
| `PANEL_INIT_PASS` | 初始管理员密码；未设置时自动生成并写入 `init_admin.txt` |
| `PANEL_LOCAL_INSTALL=1` | 安装当前目录的本地 `./panel-server` / `panel-agent` 二进制 |
| `PANEL_SKIP_CHECKSUM=1` | 跳过 SHA-256 校验（默认强制校验，仅建议内网自建镜像使用） |
| `PANEL_RELEASE_URL` / `PANEL_GITHUB_REPO` | 自定义下载源 / 仓库（默认 `lqqai/Panel`） |
| `PANEL_LOG_LEVEL`、`PANEL_LOG_FORMAT=text\|json` | 结构化日志级别与格式 |

## 安装后的文件布局

| 路径 | 说明 |
|---|---|
| `/opt/panel/panel-server` | 主控二进制 |
| `/opt/panel/panel-agent-linux-{amd64,arm64}`、`/opt/panel/panel-agent` | Agent 二进制（供节点安装 / 升级下发）与指向当前架构的软链 |
| `/opt/panel/update.sh`、`/opt/panel/uninstall.sh` | 更新 / 卸载脚本 |
| `/usr/local/bin/panel` | 指向 `panel-server` 的软链，同时是[救援 CLI](CLI-Rescue) |
| `/opt/panel/data`（可改） | 数据目录：`panel.db`（SQLite）、`master.key`（凭据保险箱主密钥，`0600`）、`init_admin.txt`、`backups/`、`panel-tls.crt/.key`、`panel-acme.crt/.key` |
| `/etc/systemd/system/panel-server.service` | systemd 服务名 `panel-server`，`Restart=always` |

常用命令：

```bash
systemctl status panel-server
journalctl -u panel-server -f
curl -k https://127.0.0.1:18888/api/v1/health   # 健康检查
```

## Docker Compose 部署

仓库自带 `docker-compose.yml`，默认直接拉取官方多架构镜像（`linux/amd64`、`linux/arm64`）：

```bash
docker compose up -d
```

- 镜像：`ghcr.io/lqqai/panel:latest`，也可改用 Docker Hub 的 `lqqai/panel:latest`。
- 暴露端口 `18888`、`19999`；数据卷 `./data:/opt/panel/data`；环境变量 `PANEL_DATA_DIR`、`PANEL_WEB_PORT`、`PANEL_API_PORT`，可选 `PANEL_INIT_PASS`、`PANEL_ALLOW_HTTP`。
- 想让容器里的主控管理宿主机上的容器，需按 compose 文件注释挂载 `/var/run/docker.sock`。
- **限制**：容器内的 `panel-server` 处于独立网络与命名空间，无法直接管理宿主机的 `systemd` 服务、防火墙（ufw / iptables）、物理磁盘 S.M.A.R.T. 与 `/etc/fstab`。生产环境推荐使用一键脚本部署为宿主机服务。
- 在容器里使用救援命令：`docker exec -it panel-server panel info`（容器名见 compose 文件中的 `container_name`）。

## 更新

```bash
panel update                     # 从 GitHub Release 更新（校验 SHA-256）
panel update --repo owner/repo   # 指定仓库
panel update --url <二进制或 .gz 地址>
panel update --file <本地文件>
```

`update.sh` 的行为：更新前对 `panel.db` 做 WAL checkpoint 并备份到 `<数据目录>/backups/pre-update-<时间戳>.db`（保留最近 10 份）、保留旧二进制为 `.bak`；新版本启动失败时自动回滚二进制与数据库。可用参数：`--target <server|agent>`、`--agent`、`--service <name>`、`--skip-checksum`。此外，设置页与顶栏的更新横幅可以在界面中完成同样的升级；主控每 30 分钟自动检测新版本。

数据库 schema 升级是事务化的：升级前自动备份到 `backups/pre-migrate-vN-<时间戳>.db`，失败自动回滚。

## 卸载

```bash
panel uninstall                # 交互确认，需输入 yes
panel uninstall --yes          # 免确认
panel uninstall --keep-data    # 保留数据，仅删除程序
```

卸载会停止并移除 `panel-server`、`panel-agent`、`panel-iperf3`、`panel-acme-renew` 等 systemd 单元与 `panel-tunnel-*` 单元，清理 `panel_fw` nftables 表和 `/usr/local/bin/panel`；**Docker 容器与网站配置不会被删除**。

---

**依据**：`scripts/install.sh`（选项、环境变量、文件布局、systemd 单元）、`scripts/update.sh`（参数、`pre-update-*.db`、`.bak` 回滚）、`scripts/uninstall.sh`（被移除的单元与文件）、`cmd/panel-server/main.go`（端口解析、`PANEL_WEB_HOST` / `PANEL_API_HOST`、`panel update|uninstall`）、`docker-compose.yml`、`Dockerfile`（`ENV`、`EXPOSE`、符号链接 `/usr/local/bin/panel`）、`internal/store/store.go`（`panel.db`、`pre-migrate-vN`）、`README.md`、`docs/ARCHITECTURE.md`（WireGuard 默认端口）、`CHANGELOG.md`（v1.0.8 自动检测新版本）。
