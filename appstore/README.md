# Panel 应用商店模板仓库

本目录用于托管 Panel 官方及社区贡献的 Docker Compose 应用模板，支持远程在线同步与离线内置兜底。

## 目录结构

```text
appstore/
  README.md
  index.json                    # 聚合索引（远程订阅地址直接指向此文件）
  apps/
    <slug>/
      app.json                  # 应用元数据与表单字段定义
      docker-compose.yml        # Compose 编排模板（变量使用 ${VAR:-default}）
```

> 修改或新增模板后，请同步更新 `appstore/index.json` 与 `internal/server/appstore/builtin_index.json`（后者用于 `//go:embed` 离线内置），并运行 `go test -count=1 ./internal/server/appstore/` 进行校验。

## 提交新应用模板（Community PR 指南）

1. 在 `appstore/apps/<slug>/` 创建目录，`<slug>` 仅允许小写字母、数字和连字符（如 `my-app`）。
2. 编写 `docker-compose.yml`：
   - 尽量固定镜像版本（避免仅写 `latest`）。
   - 需要配合反向代理访问的 Web 端口默认绑定 `127.0.0.1:${PORT:-xxxx}:yyyy`。
   - 数据目录统一使用相对路径（如 `./data:/data`），便于 Panel 自动备份与升级回滚。
3. 编写 `app.json`，字段说明：
   - `slug` / `name` / `category` / `description` / `version`（必填）
   - `icon`（Emoji 或 HTTPS 图标 URL）、`homepage`、`tags`
   - `fields`: 安装表单项数组，支持 `type`: `text` | `password` | `number` | `port` | `select` | `bool` | `path`；设置 `"random": true` 可由服务端自动生成随机密钥；支持 `required`、`options`、`pattern`、`help_zh`、`help_en`
   - `post_install`: 安装成功后的提示（默认账号、反向代理说明等）
   - `backup_paths`: 建议备份的数据路径列表
   - `upgrade_strategy`: `recreate`（默认）
4. 重新生成 `index.json` 并运行校验测试：

```bash
go test -v -count=1 ./internal/server/appstore/
```
