# docs/wiki

This directory is the **source of the GitHub Wiki** (the Wiki itself is a separate git repository, `<repo>.wiki.git`, and cannot be edited through normal pull requests).

本目录是 **GitHub Wiki 的源文件**（Wiki 是独立的 git 仓库 `<repo>.wiki.git`，无法走常规 PR 流程）。

## Conventions / 约定

- 每个页面有两份文件：`<Page>.md`（中文）与 `<Page>.en.md`（英文）。Each page ships as `<Page>.md` (Chinese) and `<Page>.en.md` (English).
- 文件名使用连字符页名（如 `Quick-Start`）。Wiki 内部链接**不带** `.md` 后缀：中文页链接 `[文本](Quick-Start)`，英文页链接 `[text](Quick-Start.en)`。
- `_Sidebar.md` / `_Footer.md` 是 GitHub Wiki 实际渲染的侧边栏与页脚；其 `.en` 版本保留为英文优先的对照版本。GitHub Wiki 只渲染 `_Sidebar.md` 与 `_Footer.md`，所以这两个文件同时列出中英文链接。
- 每页末尾的“依据 / Sources”列出该页内容所依据的仓库文件，修改功能时请同步更新对应页面。
- 本 `README.md` **不会**被同步到 Wiki。

## Publishing / 发布

```bash
bash scripts/publish-wiki.sh --dry-run   # 仅预览差异 / preview only
GITHUB_TOKEN=... bash scripts/publish-wiki.sh
```

CI 工作流 `.github/workflows/wiki-sync.yml` 会在 `main` 上 `docs/wiki/**` 变更时自动发布。首次发布前，需在仓库 Settings 启用 Wiki 并手动创建一个首页。
