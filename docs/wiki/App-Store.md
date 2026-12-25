**中文** | [English](App-Store.en)

# 应用商店

应用商店把常用自托管软件封装成 **Docker Compose 模板**：你只需填写表单，Panel 负责生成 Compose 项目并启动。内置 **32 个模板**，同时支持远程在线同步与离线内置兜底。

## 内置模板（`appstore/index.json`）

`openresty`、`nginx`、`caddy`、`postgres`、`mysql`、`redis`、`minio`、`vaultwarden`、`uptime-kuma`、`gitea`、`memos`、`alist`、`qbittorrent`、`transmission`、`jellyfin`、`navidrome`、`nezha`、`sing-box`、`xray`、`n8n`、`wordpress`、`halo`、`syncthing`、`adguard-home`、`freshrss`、`portainer`、`nextcloud`、`paperless-ngx`、`beszel`、`immich`、`npm`、`pgvector`。

> 想跑 PHP / WordPress？请直接安装 `wordpress` 模板（WordPress + MariaDB）并绑定反向代理——Panel 本身不提供原生 PHP-FPM。

## 安装一个应用

1. 打开「应用」→「应用商店」，选择模板。
2. 按表单填写参数：
   - 标记为随机的密钥（如数据库密码）由**服务端自动生成**；
   - 端口会做**本机端口冲突检测**；
   - 字段可以带中 / 英文帮助说明（`help_zh` / `help_en`）。
3. 可选：安装时**一键绑定域名**——自动创建反向代理站点，并通过 HTTP-01 申请 HTTPS 证书（详见[网站与证书](Websites-and-Certs)）。
4. 安装完成后，页面会显示模板里定义的 `post_install` 提示（默认账号、反代说明等）。应用出现在「我的应用」，提供打开应用、绑域名、升级等入口。

## 管理已安装应用

对应接口位于 `/api/v1/apps/installed/*`：

- **升级**：一键升级，**升级前自动备份、失败自动回滚**；模板升级策略默认 `recreate`。
- **备份**：一键备份到[备份中心](Backup-and-Restore)（模板的 `backup_paths` 给出建议备份路径）。
- **启停 / 重启**：通过 action 接口执行。
- **卸载**：可选择是否保留数据。

## 模板来源与导入

- **远程同步**：`POST /api/v1/apps/templates/sync` 从订阅源拉取 JSON 索引；订阅源可在 `GET/PUT /api/v1/apps/sources` 配置。远程不可用时回退到内置的离线索引。
- **导入**：支持把 **CasaOS / 1Panel / 标准 Compose** 文件导入并转换成表单（`POST /api/v1/apps/templates/import-compose`）。
- **自定义模板**：也可以直接新增 / 删除自己的模板。

## 贡献模板

模板位于仓库 `appstore/apps/<slug>/`：

```text
appstore/
  index.json                    # 聚合索引
  apps/<slug>/
    app.json                    # 元数据与表单字段
    docker-compose.yml          # 变量使用 ${VAR:-default}
```

要点（完整说明见仓库 `appstore/README.md`）：

- `<slug>` 仅限小写字母、数字、连字符。
- 镜像尽量固定版本，不要只写 `latest`；Web 端口默认绑定 `127.0.0.1:${PORT:-xxxx}:yyyy`，数据目录使用相对路径（如 `./data:/data`）以便自动备份与回滚。
- `app.json` 必填 `slug` / `name` / `category` / `description` / `version`；`fields` 支持 `text`、`password`、`number`、`port`、`select`、`bool`、`path`，`"random": true` 表示服务端生成随机值。
- 新增或修改模板后，同步更新 `appstore/index.json` 与 `internal/server/appstore/builtin_index.json`，并运行 `go test -v -count=1 ./internal/server/appstore/`。

---

**依据**：`appstore/index.json`（32 个 slug）、`appstore/README.md`（目录结构、字段、校验命令）、`internal/server/api/handlers_appstore.go`（`/api/v1/apps/*` 路由）、`README.md`（应用商店亮点、WordPress 说明）、`CHANGELOG.md`（v1.0.0 一键升级 / 备份 / 随机密钥 / 端口冲突检测 / 导入）。
