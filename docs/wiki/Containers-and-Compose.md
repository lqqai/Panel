**中文** | [English](Containers-and-Compose.en)

# 容器与 Compose

Panel 通过 Docker Engine 的 Unix Socket（`/var/run/docker.sock`）和 `docker compose` 管理容器。Docker 不是预装的：在「应用 / 容器」页可以一键安装 Docker（`POST /api/v1/docker/install`），也可纳管已有环境。

## 容器

- **生命周期**：创建、启动、停止、重启、暂停 / 恢复、删除（删除需 `X-Confirm-Action: true` 二次确认，可选同时删除数据卷）。
- **三种创建方式**：结构化表单；粘贴 `docker run ...` 命令一键解析成表单；直接编写 Compose YAML。
- **表单 ↔ Compose YAML 双向切换**：创建、编辑、复用容器时可以在「表单配置」和「Compose YAML」之间无损切换（涵盖端口、挂载、网络静态 IP / MAC、环境变量、标签、资源限制、`cap_add`、`devices`、`deploy.resources.limits` 等），并支持格式化、复制；多服务 YAML 可一键转到 Compose 编排页。
- **日志与终端**：实时日志（`/ws/v1/docker/containers/{id}/logs`）与交互式 Exec 终端（`/bin/sh` 或 `/bin/bash`）。
- **状态即时刷新**：容器操作后会在约 1 秒 / 3 秒 / 6 秒自动跟进刷新，并带手动刷新按钮。
- **域名联动**：容器列表会反向显示绑定的网站域名；修改端口时会提醒同步更新网站上游。

## 镜像更新检测与升级

- **检测**：`POST /api/v1/docker/containers/check-updates` 比对 Docker Hub / GHCR / 私有仓库（Bearer 鉴权，多架构 manifest list 比对以避免误报）。
- **一键升级**：拉取新镜像并重建容器（`POST /api/v1/docker/containers/{id}/upgrade`）；升级前自动打回滚标签，可一键**回滚**（`.../rollback`）。
- **定时策略**：`/api/v1/docker/watch-policies` 可按容器设置「仅检测通知」或「自动升级 + 失败回滚」。

## Compose 编排

- **栈管理**：新建 / 编辑 Compose 栈（YAML + 加密保存的 `.env`），并执行 `up` / `down` / `restart` / `pull` 等动作；删除需二次确认。
- **聚合日志**：`/ws/v1/docker/stacks/{id}/logs` 实时查看整个栈的日志。
- **自动发现并纳管**：`GET /api/v1/docker/stacks/discovered` 扫描宿主机上带 Compose 标签的外部项目，`POST /api/v1/docker/stacks/adopt` 一键纳管；纳管时严格校验 `config_files` 的归属，并读取 `docker-compose.yml` 与同级 `.env`。
- **多节点**：可以按分组批量下发 Compose 到多台节点（见[多节点接入](Multi-Node-Agent)）。
- Compose 环境变量属于敏感信息，经凭据保险箱加密落盘；`viewer` 角色看到的 `compose_yaml` 与容器环境变量是脱敏的。

## 镜像、数据卷、网络与仓库

镜像（拉取、删除、导入 / 导出）、数据卷、自定义网络（bridge / macvlan）、一键清理（`docker prune`：悬空镜像、未使用网络与构建缓存），以及**镜像加速源与私有仓库凭据**管理（加速源写入 `daemon.json`；仓库密码加密保存）都在同一页面中。选择「国内」网络区域时，Docker 安装与镜像源会自动改用国内镜像。

## 权限

RBAC 可以按节点、甚至按**单个容器**授权，例如把某台机器或某个容器分享给朋友 / 合租伙伴。参见[安全加固](Security-Hardening)。

## 限制

Docker Compose 方式部署的 Panel 主控处于容器内，要管理宿主机上的容器需挂载 `/var/run/docker.sock`，详见[安装与端口](Install-and-Ports)。

> 「容器编排」类的进一步能力正在开发中，参见[规划与新功能](Roadmap-and-New-Features)（以 CHANGELOG 为准）。

---

**依据**：`internal/server/api/server_routes.go`（`/api/v1/docker/*` 路由全表）、`docs/ARCHITECTURE.md`（`ContainerCreateSpec`、`docker run` 解析、Compose 栈、WebSocket 日志 / Exec、区域镜像策略）、`CHANGELOG.md`（v1.0.0 Compose 双向编辑 / 镜像更新检测；v1.0.1 自动发现与纳管；v1.0.7 定时更新策略 / 回滚 / 域名联动；v1.0.0 禁缓存与即时刷新）、`README.md`、`docker-compose.yml`（`docker.sock` 说明）。
