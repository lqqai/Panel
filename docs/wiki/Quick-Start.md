**中文** | [English](Quick-Start.en)

# 快速开始

本页带你在一台全新的 Linux 服务器上安装 Panel 主控并完成首次登录。

## 前置条件

- Linux，CPU 架构为 `amd64` 或 `arm64`（安装脚本遇到其它架构会直接退出）。
- 以 **root** 运行安装脚本（脚本会检查 `EUID`），系统使用 `systemd`。
- 能访问 GitHub Releases（脚本默认从 `https://github.com/lqqai/Panel/releases/latest/download` 下载并校验 SHA-256）。
- 不需要预先安装 Docker、Nginx、数据库——这些组件按需在面板中安装。

## 1. 一键安装

```bash
# 默认安装：交互终端下会询问 Web / Hub 端口，直接回车使用默认的 18888 / 19999
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash

# 非交互并自定义端口
curl -fsSL https://raw.githubusercontent.com/lqqai/Panel/main/scripts/install.sh | sudo bash -s -- --web-port 28888 --api-port 29999 -y
```

安装脚本会：下载并校验 `panel-server` 与 `panel-agent`、写入 `/etc/systemd/system/panel-server.service` 并启动、创建命令 `/usr/local/bin/panel`，并在 `ufw` 或 `firewalld` 处于启用状态时自动放行两个端口。更多选项见 [安装与端口](Install-and-Ports)。

## 2. 获取登录地址与初始密码

安装结束时会打印类似下面的信息（实际内容以脚本输出为准）：

```text
 PANEL installed successfully
 URL      : https://<服务器 IP>:18888<安全入口路径>
 Hub Port : 19999
```

- 初始管理员口令：未设置 `PANEL_INIT_PASS` 时，系统自动生成 128 位随机密码，写入数据目录下的 `init_admin.txt`（权限 `0600`，默认 `/opt/panel/data/init_admin.txt`），安装脚本结束时会把它打印出来。
- 想起忘了？随时执行 `panel info` 查看版本、端口与安全入口；忘记密码见 [CLI 救援命令](CLI-Rescue)。

## 3. 首次登录

1. 用浏览器打开上面的 URL。生产环境的 Linux 默认**强制 HTTPS**，首次使用自签名证书，浏览器会提示证书不受信任，属预期现象；稍后可以在设置里为面板绑定域名证书。
2. 使用管理员账号 `admin` 和初始口令登录，立即修改密码。
3. 如果云厂商有安全组 / 外部防火墙，请放行 `18888/tcp`（Web UI）；若要接入远程节点，还需放行 `19999/tcp`（Agent Hub）。

## 4. 建议的首批设置

| 步骤 | 说明 | 详见 |
|---|---|---|
| 开启 2FA | TOTP + 一次性备用恢复码 | [安全加固](Security-Hardening) |
| 设置隐藏安全入口 | 未带入口 Cookie 的请求直接返回空 404 | [安全加固](Security-Hardening) |
| 配置备份目标 | Local / S3 / WebDAV / SFTP | [备份与恢复](Backup-and-Restore) |
| 添加通知渠道 | 让告警能真正送达 | [告警与通知](Alerts-and-Notifications) |
| 接入第二台服务器 | 一行命令安装 Agent | [多节点接入](Multi-Node-Agent) |

## 小白模式与极客模式

界面默认是**小白模式**：聚焦网站、容器、数据库、工具，并隐藏 Load / Swap 等晦涩指标；在顶栏一键切换到**极客模式**后可看到完整监控曲线、进程表与多节点高级工具。左侧菜单可以按模式分别拖拽排序与显隐。

## 本地开发运行（可选）

非 Linux 系统或设置 `PANEL_ALLOW_HTTP=1` 时，面板以纯 HTTP 运行，便于开发：

```bash
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

详见 [开发与贡献](Development-and-Contributing)。

---

**依据**：`README.md`（一键安装、环境变量）、`scripts/install.sh`（root/架构检查、systemd 单元、`/usr/local/bin/panel`、防火墙放行、结束时打印 URL 与 `init_admin.txt`）、`cmd/panel-server/main.go`（`isLocalDev` / `useHTTPS` 逻辑、`panel info`）、`docs/ARCHITECTURE.md`（初始口令、安全入口）、`CHANGELOG.md`（v1.0.2 小白 / 极客模式）。
