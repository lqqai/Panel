**中文** | [English](CLI-Rescue.en)

# CLI 救援命令

安装脚本会创建软链 `/usr/local/bin/panel` → `/opt/panel/panel-server`。给 `panel-server` 二进制传入子命令时，它**不会启动服务**，而是直接读写面板数据库完成救援操作，所以即使无法登录网页也可以使用。

> 以 **root** 在服务器上执行。命令通过环境变量 `PANEL_DATA_DIR` 定位数据目录：root 默认 `/opt/panel/data`，非 root 默认当前目录下的 `./data`。如果安装时用了自定义 `--data-dir`，你的 shell 里并没有 systemd 单元中的环境变量，需要手动带上：
> ```bash
> PANEL_DATA_DIR=/your/data/dir panel info
> ```

## 命令一览

| 命令 | 作用 |
|---|---|
| `panel info` | 显示版本与构建时间、数据目录、Web / Agent Hub 端口、安全入口、网络区域、IP 白名单与当前生效的 IP 黑名单数量 |
| `panel version` | 仅显示版本、系统 / 架构与构建时间 |
| `panel reset-password [新密码]` | 重置 `admin` 的密码；省略参数时生成随机密码并打印。同时**清空 IP 黑名单、清除失败计数 / 锁定，并注销所有会话** |
| `panel reset-2fa` | 紧急关闭 `admin` 的两步验证（清除 TOTP 密钥） |
| `panel reset-entrance [code]` | 把隐藏安全入口设为 `code`；不带参数则**清除**安全入口 |
| `panel reset-whitelist` | 清空 IP 白名单（把 `ip_whitelist` 设为 `[]`） |
| `panel reset-blacklist [ip]`（别名 `panel unban [ip]`） | 带 IP：只解封该 IP；不带参数：清空整个黑名单并重置所有用户的失败计数与锁定 |
| `panel reset-https` | 清除自定义 HTTPS 证书设置，并删除 `panel-tls.*` 与 `panel-acme.*` 文件；**重启 `panel-server` 后重新生成自签名证书**（生产环境的 Linux 始终强制 HTTPS） |
| `panel update [--url <地址>] [--repo <owner/repo>] [--file <本地文件>]` | 更新到新版本，详见[安装与端口](Install-and-Ports) |
| `panel uninstall [--yes\|-y] [--keep-data]` | 卸载，详见[安装与端口](Install-and-Ports) |

输入未知子命令时，会打印可用命令的用法提示。

## 常见场景

**忘记密码，或被 24 小时黑名单拦住**

```bash
panel reset-password            # 随机新密码，会打印在终端
# 或指定：
panel reset-password 'N3w-Str0ng-Pass'
```

指定密码会留在 shell 历史里，用完请修改密码并清理历史。仅被 IP 封禁、密码没忘：`panel reset-blacklist <你的IP>`。

**2FA 设备丢了，也没有备用恢复码**

```bash
panel reset-2fa
```

之后用密码登录，重新开启 2FA。

**忘了安全入口 / 想关掉**

```bash
panel info                # 看 “Entrance” 一行
panel reset-entrance      # 清除
panel reset-entrance my-secret-path   # 重设
```

**白名单配错把自己锁在外面**

```bash
panel reset-whitelist
```

**HTTPS 证书损坏或域名证书失效导致浏览器 / Agent 无法连接**

```bash
panel reset-https
systemctl restart panel-server
```

## Docker 部署

```bash
docker exec -it panel-server panel info
docker exec -it panel-server panel reset-password
```

容器镜像里同样提供 `/usr/local/bin/panel`，数据目录由环境变量 `PANEL_DATA_DIR=/opt/panel/data` 指定。

## 远程节点上的 `panel-agent`

远程节点上的 `panel-agent` 提供相同的救援子命令：`info`、`update`、`reset-password`、`reset-2fa`、`reset-whitelist`、`reset-blacklist`（`unban`）、`reset-entrance`、`reset-https` 与 `version`。它们作用于**该节点 Agent 自己的数据目录**（root 默认 `/opt/panel/agent-data`）；`reset-password` 还会启用 `local_auth_override`，让 Agent 自带的 Web UI 使用本地密码。

---

**依据**：`cmd/panel-server/main.go` 中的 `runRescueCLI`（每个子命令的 `case` 与行为：`reset-password` 清黑名单与会话、`reset-blacklist` / `unban`、`reset-entrance`、`reset-https` 删除的文件、`info` 输出字段、`defaultDataDir`）、`cmd/panel-agent/main.go` 中的 `runAgentRescueCLI`、`scripts/install.sh`（`/usr/local/bin/panel` 软链）、`Dockerfile`、`README.md`（“更新、卸载与救援命令”）。以上命令均已在源码中核实存在。
