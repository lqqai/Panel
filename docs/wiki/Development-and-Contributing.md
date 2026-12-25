**中文** | [English](Development-and-Contributing.en)

# 开发与贡献

欢迎贡献代码、文档或应用商店模板。权威的贡献规则见仓库 [CONTRIBUTING.md](https://github.com/lqqai/Panel/blob/main/CONTRIBUTING.md)，本页是它的导览。

## 技术栈与仓库结构

- 后端：Go（`go.mod` 与 CI 使用 Go 1.26），`CGO_ENABLED=0`，SQLite 使用纯 Go 驱动 `modernc.org/sqlite`。
- 前端：React 19 + TypeScript + Vite + Tailwind CSS v4 + HeroUI v3；CI 使用 Node 22 与 pnpm 10。前端构建产物通过 `go:embed` 嵌入 `internal/embedfs/dist`。

```text
cmd/panel-server/      主控入口（内置前端、救援 CLI）
cmd/panel-agent/       被控节点 Agent（`-tags agent_lite` 为无前端轻量版）
internal/              auth、store、vault、server/api、nodehub、acme、storage、alerts、notify、agentcore …
frontend/              React 前端（views/、components/、测试）
appstore/              应用商店模板与 index.json
scripts/               install.sh / update.sh / uninstall.sh / i18n-audit.mjs / publish-wiki.sh
docs/                  ARCHITECTURE.md、openapi.yaml、GLOSSARY.md、DEMO.md、wiki/
```

架构细节（NodeHub、`agentcore` 执行抽象、Vault、数据库 schema）见 [docs/ARCHITECTURE.md](https://github.com/lqqai/Panel/blob/main/docs/ARCHITECTURE.md)，REST / WebSocket 契约见 `docs/openapi.yaml`，导航与术语的唯一数据源见 `docs/GLOSSARY.md` 与 `frontend/src/lib/navMeta.ts`。

## 本地开发

Linux / macOS：

```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build
cd ..
go vet ./...
go test -race -count=1 ./...
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

Windows（PowerShell 5.1）：

```powershell
cd frontend; pnpm install --frozen-lockfile; pnpm run lint; pnpm test; pnpm run typecheck; pnpm build
cd ..
go vet ./...
go test -count=1 ./...
$env:PANEL_ALLOW_HTTP="1"; go run ./cmd/panel-server
```

交叉编译 Linux 二进制：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/panel-server-linux-amd64 ./cmd/panel-server`。

常用 `make` 目标：`make frontend`、`make lint`、`make test`、`make test-race`、`make build`、`make build-linux`、`make build-agent-lite`、`make dev-server`、`make dev-frontend`、`make vet`、`make docker`。版本号、7 位 Commit 与构建时间通过 `-ldflags` 注入 `internal/version`。

## 提交 PR 前的质量门禁

- 前端：`pnpm run lint`（`--max-warnings=0`）、`pnpm test`、`pnpm run typecheck`、`pnpm build` 全部通过；改了前端源码请一并提交重新生成的 `internal/embedfs/dist`（CI 会校验它与源码同步）。文案与翻译可运行 `pnpm run i18n:audit` 检查。
- 后端：`go vet ./...`、`GOOS=linux GOARCH=amd64 go vet ./...`、`go test -count=1 ./...` 全部通过；CI 还会跑 `go test -race`、`golangci-lint` 与 `govulncheck`。
- **新增路由**必须在 `internal/auth/rbac.go` 补充 `(module, action)` 权限映射，`TestAllRegisteredRoutesHaveRBACMapping` 会自动校验。
- **数据库变更**写入 `internal/store/migrations.go` 的新版本事务迁移，**不要**修改已发布版本的迁移步骤。
- 应用商店模板的要求见[应用商店](App-Store)。
- 安装 / 更新 / 卸载脚本须通过 `shellcheck -S warning`。

## CI 与发布

- `.github/workflows/ci.yml`：`push` 到 `main` / `feat/*` 与所有 PR 触发。`verify` 任务执行前端检查与构建、嵌入产物同步校验、ShellCheck、Go vet / race 测试与 amd64 / arm64 交叉编译、golangci-lint、govulncheck；`e2e` 任务运行 Playwright 冒烟测试。
- `.github/workflows/release.yml`：推送 `v*` 标签时构建 `panel-server` / `panel-agent` / `panel-agent-lite`（amd64 + arm64）、安装 / 更新 / 卸载脚本与 `checksums.txt`，生成构建来源证明并创建 Release，同时发布多架构镜像到 GHCR（`ghcr.io/lqqai/panel`）。
- 本 Wiki 的同步：`.github/workflows/wiki-sync.yml`（见下）。

## 贡献文档与 Wiki

GitHub Wiki 是独立仓库，无法走 PR。因此本 Wiki 的源文件放在仓库的 `docs/wiki/`：

- 每页两份文件：`<Page>.md`（中文）与 `<Page>.en.md`（英文）；页面内链接不带 `.md` 后缀（中文 `[文本](Page)`，英文 `[text](Page.en)`）。
- 页尾保留“依据 / Sources”，修改功能时同步更新。
- 合并到 `main` 后，`wiki-sync` 工作流会调用 `scripts/publish-wiki.sh` 把 `docs/wiki/*.md` 同步到 `<repo>.wiki.git`；本地可用 `bash scripts/publish-wiki.sh --dry-run` 预览。**首次发布前，仓库管理员需要在 Settings 里启用 Wiki，并手动创建一个首页**，否则 Wiki 仓库尚不存在。

## 报告安全漏洞

请参阅 [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md)，不要在公开 Issue 中披露未修复的漏洞。

---

**依据**：`CONTRIBUTING.md`、`Makefile`（目标与 `LDFLAGS`）、`.github/workflows/ci.yml`、`.github/workflows/release.yml`、`Dockerfile`、`frontend/package.json`（脚本）、`appstore/README.md`、`docs/ARCHITECTURE.md`、`scripts/publish-wiki.sh`、`.github/workflows/wiki-sync.yml`。
