# 贡献指南 (Contributing)

感谢你为 Panel 贡献代码、文档或应用商店模板！

## 本地开发环境

### 1. Linux / macOS

```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build
cd ..
go vet ./...
go test -race -count=1 ./...
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

### 2. Windows (PowerShell 5.1)

```powershell
cd frontend; pnpm install --frozen-lockfile; pnpm run lint; pnpm test; pnpm run typecheck; pnpm build
cd ..
go vet ./...
go test -count=1 ./...
$env:PANEL_ALLOW_HTTP="1"; go run ./cmd/panel-server
```

> 交叉编译 Linux 二进制：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/panel-server-linux-amd64 ./cmd/panel-server`

## 质量门禁

提交 PR 前请确认：
- 前端：`pnpm run lint`、`pnpm test`、`pnpm run typecheck`、`pnpm build` 全部通过（若改了前端源码，请一并提交重新生成的 `internal/embedfs/dist`）。
- 后端：`go vet ./...`、`GOOS=linux GOARCH=amd64 go vet ./...`、`go test -count=1 ./...` 全部通过。
- 新增路由必须在 `internal/auth/rbac.go` 中补充 `(module, action)` 权限映射，`TestAllRegisteredRoutesHaveRBACMapping` 会自动校验。
- 数据库变更请写入 `internal/store/migrations.go` 的新版本号事务迁移中，**不要**修改已发布版本的迁移步骤。
- 新增或修改应用商店模板请参阅 [appstore/README.md](appstore/README.md)。

## 报告安全漏洞

请参阅 [SECURITY.md](SECURITY.md)，请勿在公开 Issue 中直接披露未修复的安全漏洞。
