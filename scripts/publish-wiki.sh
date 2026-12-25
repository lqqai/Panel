#!/usr/bin/env bash
set -euo pipefail

# Publish docs/wiki/*.md to the GitHub Wiki repository (<repo>.wiki.git).
#
# GitHub Wikis are separate git repositories, so the wiki sources live in this
# repository under docs/wiki/ and are mirrored to the wiki by this script
# (locally, or from .github/workflows/wiki-sync.yml).
#
# Prerequisites (one-time, done by a repository admin in the GitHub UI):
#   1. Settings -> Features -> enable "Wikis".
#   2. Open the Wiki tab and create the first page (any content, e.g. "Home").
#      Until that first page exists, <repo>.wiki.git does not exist yet and
#      `git clone` fails. Later runs of this script overwrite that page.
#   Note: GITHUB_TOKEN (Actions) can push to the wiki only when the Wiki is
#   enabled for the repository and the token has `contents: write`.
#
# Sync semantics:
#   - Every top-level docs/wiki/*.md (except README.md) is copied to the wiki root.
#   - "--delete" semantics apply to *.md files only: wiki .md files that no longer
#     exist in docs/wiki are removed. Non-markdown attachments in the wiki
#     (e.g. images/) are never touched.
#   - A commit/push only happens when something actually changed.
#
# Usage:
#   scripts/publish-wiki.sh [--dry-run] [--remote <git-url>] [--branch <name>]
#
# Environment variables:
#   WIKI_REMOTE   Wiki git URL. Default: derived from `git remote get-url origin`
#                 (strip trailing ".git", append ".wiki.git").
#   WIKI_BRANCH   Wiki branch to push to. Default: master (GitHub's wiki default).
#   GITHUB_TOKEN  Optional. When set and the remote is https://github.com/...,
#                 it is injected as https://x-access-token:<token>@github.com/...
#                 and redacted from all script output.

usage() {
  cat <<'EOF'
Usage: publish-wiki.sh [options]

Options:
  -n, --dry-run          List files that would be synced and show the diff; do not commit or push
      --remote <url>     Wiki git URL (overrides WIKI_REMOTE)
      --branch <name>    Wiki branch (overrides WIKI_BRANCH, default: master)
  -h, --help             Show this help message and exit

Environment variables:
  WIKI_REMOTE            Wiki git URL (default: <origin>.wiki.git)
  WIKI_BRANCH            Wiki branch (default: master)
  GITHUB_TOKEN           Optional token used for https://github.com/... remotes
EOF
}

log() { printf '[wiki] %s\n' "$*"; }
err() { printf '[wiki] ERROR: %s\n' "$*" >&2; }

DRY_RUN=0
CLI_REMOTE=""
CLI_BRANCH=""
while [ $# -gt 0 ]; do
  case "$1" in
    -n|--dry-run) DRY_RUN=1; shift ;;
    --remote)
      [ $# -ge 2 ] || { err "missing value for $1"; exit 1; }
      CLI_REMOTE="$2"; shift 2 ;;
    --remote=*) CLI_REMOTE="${1#*=}"; shift ;;
    --branch)
      [ $# -ge 2 ] || { err "missing value for $1"; exit 1; }
      CLI_BRANCH="$2"; shift 2 ;;
    --branch=*) CLI_BRANCH="${1#*=}"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) err "unknown option: $1"; usage >&2; exit 1 ;;
  esac
done

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC_DIR="${REPO_ROOT}/docs/wiki"
WIKI_BRANCH="${CLI_BRANCH:-${WIKI_BRANCH:-master}}"
WIKI_REMOTE="${CLI_REMOTE:-${WIKI_REMOTE:-}}"
TOKEN="${GITHUB_TOKEN:-}"

# Replace the token (if any) with *** in whatever flows through stdin.
redact() {
  if [ -z "$TOKEN" ]; then
    cat
    return 0
  fi
  local line
  while IFS= read -r line || [ -n "$line" ]; do
    printf '%s\n' "${line//"$TOKEN"/***}"
  done
}

# Strip any user:password@ part from a URL for display purposes.
strip_userinfo() {
  printf '%s' "$1" | sed -E 's#^([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@]*@#\1#'
}

if [ ! -d "$SRC_DIR" ]; then
  err "source directory not found: ${SRC_DIR}"
  exit 1
fi

# --- Resolve wiki remote -------------------------------------------------------
if [ -z "$WIKI_REMOTE" ]; then
  ORIGIN_URL="$(git -C "$REPO_ROOT" remote get-url origin 2>/dev/null || true)"
  if [ -z "$ORIGIN_URL" ]; then
    err "cannot determine wiki remote: no 'origin' remote found. Set WIKI_REMOTE or pass --remote."
    exit 1
  fi
  ORIGIN_URL="$(strip_userinfo "$ORIGIN_URL")"
  ORIGIN_URL="${ORIGIN_URL%/}"
  ORIGIN_URL="${ORIGIN_URL%.git}"
  WIKI_REMOTE="${ORIGIN_URL}.wiki.git"
fi

REMOTE_URL="$WIKI_REMOTE"
if [ -n "$TOKEN" ]; then
  case "$WIKI_REMOTE" in
    https://github.com/*)
      REMOTE_URL="https://x-access-token:${TOKEN}@${WIKI_REMOTE#https://}"
      ;;
    *)
      log "GITHUB_TOKEN is set but the remote is not https://github.com/...; the token is not used."
      ;;
  esac
fi

# --- Collect source files -------------------------------------------------------
SRC_FILES=()
while IFS= read -r f; do
  SRC_FILES+=("$(basename "$f")")
done < <(find "$SRC_DIR" -maxdepth 1 -type f -name '*.md' ! -name 'README.md' | LC_ALL=C sort)

if [ "${#SRC_FILES[@]}" -eq 0 ]; then
  err "no *.md files found in ${SRC_DIR}"
  exit 1
fi

log "source : docs/wiki (${#SRC_FILES[@]} markdown files)"
log "remote : $(strip_userinfo "$WIKI_REMOTE")"
log "branch : ${WIKI_BRANCH}"
if [ "$DRY_RUN" -eq 1 ]; then
  log "mode   : DRY RUN (nothing will be committed or pushed)"
fi

# --- Clone wiki -------------------------------------------------------------------
TMP_DIR="$(mktemp -d)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

WIKI_DIR="${TMP_DIR}/wiki"
export GIT_TERMINAL_PROMPT=0

clone_hint() {
  cat >&2 <<EOF
[wiki] Could not clone the wiki repository: $(strip_userinfo "$WIKI_REMOTE") (branch: ${WIKI_BRANCH})
[wiki]
[wiki] Common causes:
[wiki]   1. The Wiki is not enabled or not initialized yet. In GitHub go to
[wiki]      Settings -> Features -> enable "Wikis", then open the Wiki tab and
[wiki]      create a first page manually. <repo>.wiki.git only exists after that.
[wiki]   2. The wiki default branch is not "${WIKI_BRANCH}". Set WIKI_BRANCH (or --branch), e.g. WIKI_BRANCH=main.
[wiki]   3. Missing permission: set GITHUB_TOKEN (needs write access; in Actions use
[wiki]      permissions: contents: write) or configure git credentials / SSH for the remote.
EOF
}

log "cloning wiki repository ..."
if ! git clone --quiet --branch "$WIKI_BRANCH" --single-branch "$REMOTE_URL" "$WIKI_DIR" 2>&1 | redact; then
  clone_hint
  if [ "$DRY_RUN" -eq 1 ]; then
    log "WARNING: dry run cannot compute a diff without the wiki clone. Files that would be synced:"
    for f in "${SRC_FILES[@]}"; do
      printf '  + %s\n' "$f"
    done
    exit 0
  fi
  exit 1
fi

# --- Mirror docs/wiki/*.md into the clone -----------------------------------------
# 1) remove wiki-side *.md files that are no longer present in docs/wiki
while IFS= read -r wf; do
  name="$(basename "$wf")"
  keep=0
  for f in "${SRC_FILES[@]}"; do
    if [ "$f" = "$name" ]; then keep=1; break; fi
  done
  if [ "$keep" -eq 0 ]; then
    rm -f -- "$wf"
  fi
done < <(find "$WIKI_DIR" -maxdepth 1 -type f -name '*.md')

# 2) copy (add/overwrite) every source file
for f in "${SRC_FILES[@]}"; do
  cp -f -- "${SRC_DIR}/${f}" "${WIKI_DIR}/${f}"
done

# --- Detect changes -----------------------------------------------------------------
git -C "$WIKI_DIR" add -A
if [ -z "$(git -C "$WIKI_DIR" status --porcelain)" ]; then
  log "wiki is already up to date; nothing to publish."
  exit 0
fi

log "changes to publish:"
git -C "$WIKI_DIR" status --short | sed 's/^/  /'
git -C "$WIKI_DIR" diff --cached --stat | sed 's/^/  /'

if [ "$DRY_RUN" -eq 1 ]; then
  log "dry run finished; nothing was committed or pushed."
  exit 0
fi

# --- Commit & push --------------------------------------------------------------------
SRC_SHA="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
git -C "$WIKI_DIR" \
  -c user.name="github-actions[bot]" \
  -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
  commit --quiet -m "docs(wiki): sync from docs/wiki (${SRC_SHA})"

log "pushing to ${WIKI_BRANCH} ..."
if ! git -C "$WIKI_DIR" push --quiet origin "HEAD:${WIKI_BRANCH}" 2>&1 | redact; then
  err "push failed. Check that the Wiki is enabled and the token/credentials have write access."
  exit 1
fi
log "wiki published."
