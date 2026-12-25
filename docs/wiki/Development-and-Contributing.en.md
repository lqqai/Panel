[中文](Development-and-Contributing) | **English**

# Development and Contributing

Code, documentation and App Store template contributions are welcome. The authoritative rules are in [CONTRIBUTING.md](https://github.com/lqqai/Panel/blob/main/CONTRIBUTING.md); this page is a guided tour of it.

## Tech stack and repository layout

- Backend: Go (`go.mod` and CI use Go 1.26), `CGO_ENABLED=0`, pure-Go SQLite via `modernc.org/sqlite`.
- Front end: React 19 + TypeScript + Vite + Tailwind CSS v4 + HeroUI v3; CI uses Node 22 and pnpm 10. The build output is embedded into `internal/embedfs/dist` through `go:embed`.

```text
cmd/panel-server/      master entry point (embeds the front end, rescue CLI)
cmd/panel-agent/       managed-node agent (`-tags agent_lite` gives a front-end-free lite build)
internal/              auth, store, vault, server/api, nodehub, acme, storage, alerts, notify, agentcore …
frontend/              React front end (views/, components/, tests)
appstore/              App Store templates and index.json
scripts/               install.sh / update.sh / uninstall.sh / i18n-audit.mjs / publish-wiki.sh
docs/                  ARCHITECTURE.md, openapi.yaml, GLOSSARY.md, DEMO.md, wiki/
```

For architecture details (NodeHub, the `agentcore` execution abstraction, Vault, database schema) see [docs/ARCHITECTURE.md](https://github.com/lqqai/Panel/blob/main/docs/ARCHITECTURE.md); the REST / WebSocket contract is in `docs/openapi.yaml`; the single source of truth for navigation and terminology is `docs/GLOSSARY.md` plus `frontend/src/lib/navMeta.ts`.

## Local development

Linux / macOS:

```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build
cd ..
go vet ./...
go test -race -count=1 ./...
PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server
```

Windows (PowerShell 5.1):

```powershell
cd frontend; pnpm install --frozen-lockfile; pnpm run lint; pnpm test; pnpm run typecheck; pnpm build
cd ..
go vet ./...
go test -count=1 ./...
$env:PANEL_ALLOW_HTTP="1"; go run ./cmd/panel-server
```

Cross-compile a Linux binary: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/panel-server-linux-amd64 ./cmd/panel-server`.

Useful `make` targets: `make frontend`, `make lint`, `make test`, `make test-race`, `make build`, `make build-linux`, `make build-agent-lite`, `make dev-server`, `make dev-frontend`, `make vet`, `make docker`. The version, 7-character commit and build time are injected into `internal/version` through `-ldflags`.

## Quality gates before opening a PR

- Front end: `pnpm run lint` (`--max-warnings=0`), `pnpm test`, `pnpm run typecheck` and `pnpm build` must all pass. If you changed front-end sources, also commit the regenerated `internal/embedfs/dist` (CI verifies it is in sync). For copy and translations you can run `pnpm run i18n:audit`.
- Back end: `go vet ./...`, `GOOS=linux GOARCH=amd64 go vet ./...` and `go test -count=1 ./...` must pass; CI additionally runs `go test -race`, `golangci-lint` and `govulncheck`.
- **New routes** must add a `(module, action)` permission mapping in `internal/auth/rbac.go`; `TestAllRegisteredRoutesHaveRBACMapping` checks this automatically.
- **Database changes** go into a new version transaction in `internal/store/migrations.go`; **never** modify the migration steps of an already released version.
- For App Store templates see [App Store](App-Store.en).
- The install / update / uninstall scripts must pass `shellcheck -S warning`.

## CI and releases

- `.github/workflows/ci.yml`: triggered by pushes to `main` / `feat/*` and by every PR. The `verify` job runs front-end checks and build, the embedded-dist sync check, ShellCheck, Go vet / race tests with amd64 / arm64 cross-builds, golangci-lint and govulncheck; the `e2e` job runs Playwright smoke tests.
- `.github/workflows/release.yml`: on a pushed `v*` tag it builds `panel-server` / `panel-agent` / `panel-agent-lite` (amd64 + arm64), the install / update / uninstall scripts and `checksums.txt`, creates build-provenance attestations and a Release, and publishes multi-arch images to GHCR (`ghcr.io/lqqai/panel`).
- Syncing this Wiki: `.github/workflows/wiki-sync.yml` (see below).

## Contributing documentation and the Wiki

The GitHub Wiki is a separate repository and cannot go through pull requests, so its sources live in `docs/wiki/` of this repository:

- Two files per page: `<Page>.md` (Chinese) and `<Page>.en.md` (English); in-page links have no `.md` suffix (Chinese `[文本](Page)`, English `[text](Page.en)`).
- Keep the "Sources" footer and update it whenever the feature changes.
- After a merge to `main`, the `wiki-sync` workflow runs `scripts/publish-wiki.sh` to mirror `docs/wiki/*.md` to `<repo>.wiki.git`; locally you can preview with `bash scripts/publish-wiki.sh --dry-run`. **Before the first publish, a repository admin must enable the Wiki in Settings and create a first page manually**, because the wiki repository does not exist until then.

## Reporting vulnerabilities

See [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md) and never disclose unfixed vulnerabilities in public issues.

---

**Sources**: `CONTRIBUTING.md`, `Makefile` (targets and `LDFLAGS`), `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `Dockerfile`, `frontend/package.json` (scripts), `appstore/README.md`, `docs/ARCHITECTURE.md`, `scripts/publish-wiki.sh`, `.github/workflows/wiki-sync.yml`.
