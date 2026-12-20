#!/usr/bin/env bash
set -euo pipefail

# Panel One-Click Updater with Target/Service Detection, SHA-256 Verification, WAL-Safe Backup & Rollback
if [ "${EUID:-$(id -u)}" -ne 0 ]; then
  echo "[Panel] Please run as root"
  exit 1
fi

ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *) echo "[Panel] Unsupported arch: $ARCH"; exit 1 ;;
esac

INSTALL_DIR="${PANEL_INSTALL_DIR:-/opt/panel}"
UPDATE_URL="${PANEL_UPDATE_URL:-}"
GH_REPO="${PANEL_GITHUB_REPO:-hugqq/Panel}"
LOCAL_FILE=""
SKIP_CHECKSUM="${PANEL_SKIP_CHECKSUM:-0}"
TARGET="${PANEL_TARGET:-}"
TARGET_EXPLICIT=0
[ -n "$TARGET" ] && TARGET_EXPLICIT=1
SERVICE_NAME="${PANEL_SERVICE_NAME:-}"
SERVICE_EXPLICIT=0
[ -n "$SERVICE_NAME" ] && SERVICE_EXPLICIT=1
BIN_PATH_OVERRIDE="${PANEL_BIN_PATH:-}"
ENV_DATA_DIR="${PANEL_DATA_DIR:-}"
ENV_WEB_PORT="${PANEL_WEB_PORT:-}"
ENV_API_PORT="${PANEL_API_PORT:-}"
ENV_ALLOW_HTTP="${PANEL_ALLOW_HTTP:-}"
EXPLICIT_PID="${PANEL_PID:-}"

usage() {
  echo "Usage: update.sh [--url <binary_or_gz_url>] [--repo <owner/repo>] [--file <local_path>] [--target <server|agent>] [--agent] [--service <name>] [--skip-checksum]"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --url) UPDATE_URL="${2:-}"; shift 2 ;;
    --repo) GH_REPO="${2:-}"; shift 2 ;;
    --file) LOCAL_FILE="${2:-}"; shift 2 ;;
    --agent) TARGET="agent"; TARGET_EXPLICIT=1; shift ;;
    --target) TARGET="${2:-}"; TARGET_EXPLICIT=1; shift 2 ;;
    --target=*) TARGET="${1#*=}"; TARGET_EXPLICIT=1; shift ;;
    --service) SERVICE_NAME="${2:-}"; SERVICE_EXPLICIT=1; shift 2 ;;
    --service=*) SERVICE_NAME="${1#*=}"; SERVICE_EXPLICIT=1; shift ;;
    --skip-checksum) SKIP_CHECKSUM="1"; shift ;;
    -h|--help)
      usage
      exit 0
      ;;
    *) echo "[Panel] Unknown flag: $1"; exit 1 ;;
  esac
done

if [ "$TARGET_EXPLICIT" -eq 1 ]; then
  case "$TARGET" in
    server|agent) ;;
    *) echo "[Panel] ERROR: invalid target '${TARGET}' (expected server or agent)"; exit 1 ;;
  esac
fi

SERVICE_NAME="${SERVICE_NAME%.service}"
if [ -n "$SERVICE_NAME" ] && ! [[ "$SERVICE_NAME" =~ ^[a-zA-Z0-9._@-]+$ ]]; then
  echo "[Panel] ERROR: invalid service name '${SERVICE_NAME}'"
  exit 1
fi

has_systemd() {
  command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]
}

is_app_container() {
  if has_systemd; then
    return 1
  fi
  if [ -f /.dockerenv ] || [ -f /run/.containerenv ]; then
    return 0
  fi
  if grep -qaE 'docker|containerd|kubepods' /proc/1/cgroup 2>/dev/null; then
    return 0
  fi
  return 1
}

if is_app_container; then
  echo "[Panel] ERROR: Detected containerized (non-systemd) environment. Please update by pulling/rebuilding the Docker image (e.g., docker compose pull && docker compose up -d)."
  exit 1
fi

INIT_SYS="none"
if has_systemd; then
  INIT_SYS="systemd"
elif command -v rc-service >/dev/null 2>&1; then
  INIT_SYS="openrc"
fi

if [ "$INIT_SYS" = "none" ]; then
  echo "[Panel] ERROR: No supported service manager (systemd/openrc) detected."
  exit 1
fi

# Collect ancestor PIDs so process scanning never matches update.sh or its caller (e.g. `panel update`).
ANCESTOR_PIDS=" "
build_ancestor_pids() {
  local cur="$$"
  local guard=0
  while [ -n "$cur" ] && [ "$cur" -gt 1 ] 2>/dev/null && [ "$guard" -lt 32 ]; do
    ANCESTOR_PIDS="${ANCESTOR_PIDS}${cur} "
    local next=""
    if [ -r "/proc/${cur}/status" ]; then
      next="$(awk '/^PPid:/ {print $2; exit}' "/proc/${cur}/status" 2>/dev/null || true)"
    fi
    if [ -z "$next" ] || [ "$next" = "$cur" ]; then
      break
    fi
    cur="$next"
    guard=$((guard + 1))
  done
}
build_ancestor_pids

is_ancestor_pid() {
  case "$ANCESTOR_PIDS" in
    *" $1 "*) return 0 ;;
    *) return 1 ;;
  esac
}

validate_port() {
  local p="${1:-}"
  [[ "$p" =~ ^[1-9][0-9]{0,4}$ ]] || return 1
  [ "$p" -ge 1 ] && [ "$p" -le 65535 ]
}

unit_file_on_disk() {
  local svc="${1%.service}"
  local dir
  for dir in /etc/systemd/system /lib/systemd/system /usr/lib/systemd/system; do
    if [ -f "${dir}/${svc}.service" ]; then
      echo "${dir}/${svc}.service"
      return 0
    fi
  done
  return 1
}

unit_exists() {
  local svc="${1%.service}"
  [ -n "$svc" ] || return 1
  if [ "$INIT_SYS" = "openrc" ]; then
    [ -x "/etc/init.d/${svc}" ]
    return $?
  fi
  [ "$INIT_SYS" = "systemd" ] || return 1
  local state=""
  state="$(systemctl show -p LoadState --value "${svc}.service" 2>/dev/null || true)"
  if [ -n "$state" ] && [ "$state" != "not-found" ]; then
    return 0
  fi
  if unit_file_on_disk "$svc" >/dev/null 2>&1; then
    systemctl daemon-reload >/dev/null 2>&1 || true
    state="$(systemctl show -p LoadState --value "${svc}.service" 2>/dev/null || true)"
    if [ -n "$state" ] && [ "$state" != "not-found" ]; then
      return 0
    fi
  fi
  return 1
}

unit_fragment_path() {
  local svc="${1%.service}"
  local fp=""
  if [ "$INIT_SYS" = "systemd" ]; then
    fp="$(systemctl show -p FragmentPath --value "${svc}.service" 2>/dev/null || true)"
    if [ -n "$fp" ] && [ -f "$fp" ]; then
      echo "$fp"
      return 0
    fi
  fi
  if fp="$(unit_file_on_disk "$svc" 2>/dev/null)"; then
    echo "$fp"
    return 0
  fi
  echo "/etc/systemd/system/${svc}.service"
}

proc_exe_basename() {
  local pid="$1"
  local exe=""
  exe="$(readlink "/proc/${pid}/exe" 2>/dev/null || true)"
  [ -n "$exe" ] || return 1
  exe="${exe% (deleted)}"
  basename "$exe"
}

proc_cmdline_argc() {
  local pid="$1"
  [ -r "/proc/${pid}/cmdline" ] || { echo "0"; return 0; }
  awk 'BEGIN{RS="\0"} NF>0 || length($0)>0 {c++} END{print c+0}' "/proc/${pid}/cmdline" 2>/dev/null || echo "0"
}

read_proc_env() {
  local pid="$1"
  local key="$2"
  [ -n "$pid" ] && [ -r "/proc/${pid}/environ" ] || return 0
  tr '\0' '\n' < "/proc/${pid}/environ" 2>/dev/null | grep -E "^${key}=" | head -n1 | cut -d= -f2- || true
}

matches_daemon_pid() {
  local pid="$1"
  local kind="$2"
  [[ "$pid" =~ ^[0-9]+$ ]] || return 1
  [ -d "/proc/${pid}" ] || return 1
  if is_ancestor_pid "$pid"; then
    return 1
  fi
  local base=""
  base="$(proc_exe_basename "$pid" 2>/dev/null || true)"
  [ -n "$base" ] || return 1
  if [ "$kind" = "server" ]; then
    case "$base" in
      panel-server*) ;;
      *) return 1 ;;
    esac
    local argc
    argc="$(proc_cmdline_argc "$pid")"
    [ "$argc" -le 1 ] || return 1
    return 0
  else
    case "$base" in
      panel-agent*) ;;
      *) return 1 ;;
    esac
    if tr '\0' ' ' < "/proc/${pid}/cmdline" 2>/dev/null | grep -q -- '--master'; then
      return 0
    fi
    if [ -n "$(read_proc_env "$pid" PANEL_MASTER_URL)" ]; then
      return 0
    fi
    return 1
  fi
}

find_daemon_pid() {
  local kind="$1"
  if [ -n "$EXPLICIT_PID" ] && matches_daemon_pid "$EXPLICIT_PID" "$kind"; then
    echo "$EXPLICIT_PID"
    return 0
  fi
  local pdir pid
  for pdir in /proc/[0-9]*; do
    pid="${pdir#/proc/}"
    if matches_daemon_pid "$pid" "$kind"; then
      echo "$pid"
      return 0
    fi
  done
  return 0
}

detect_unit_for_pid() {
  local pid="$1"
  [ "$INIT_SYS" = "systemd" ] || return 0
  [ -n "$pid" ] && [ -r "/proc/${pid}/cgroup" ] || return 0
  local line unit svc fp
  while IFS= read -r line; do
    case "$line" in
      *docker*|*containerd*|*kubepods*) continue ;;
    esac
    unit="$(printf '%s\n' "$line" | sed -nE 's|.*/([^/]+\.service)$|\1|p' | head -n1)"
    [ -n "$unit" ] || continue
    case "$unit" in
      user@*.service|panel-update-*.service|panel-restart-*.service|panel-uninstall-*.service) continue ;;
    esac
    svc="${unit%.service}"
    fp="$(systemctl show -p FragmentPath --value "${svc}.service" 2>/dev/null || true)"
    if [ -n "$fp" ] && [ -f "$fp" ]; then
      echo "$svc"
      return 0
    fi
  done < "/proc/${pid}/cgroup"
  return 0
}

strip_quotes() {
  local v="${1:-}"
  v="${v#\"}"; v="${v%\"}"
  v="${v#\'}"; v="${v%\'}"
  printf '%s' "$v"
}

read_unit_env() {
  local key="$1"
  [ -n "${UNIT_FILE:-}" ] && [ -f "$UNIT_FILE" ] || return 0
  local val=""
  val="$(grep -E "^Environment=${key}=" "$UNIT_FILE" 2>/dev/null | head -n1 | sed -E "s/^Environment=${key}=//" || true)"
  if [ -n "$val" ]; then
    strip_quotes "$val"
    return 0
  fi
  val="$(grep -E "^Environment=\"${key}=" "$UNIT_FILE" 2>/dev/null | head -n1 | sed -E "s/^Environment=\"${key}=//; s/\"\$//" || true)"
  if [ -n "$val" ]; then
    printf '%s' "$val"
    return 0
  fi
  local ef
  while IFS= read -r ef; do
    ef="$(strip_quotes "${ef#-}")"
    [ -n "$ef" ] && [ -f "$ef" ] || continue
    val="$(grep -E "^${key}=" "$ef" 2>/dev/null | tail -n1 | cut -d= -f2- || true)"
    if [ -n "$val" ]; then
      strip_quotes "$val"
      return 0
    fi
  done < <(grep -E '^EnvironmentFile=' "$UNIT_FILE" 2>/dev/null | sed -E 's/^EnvironmentFile=//' || true)
  return 0
}

read_unit_exec_start() {
  [ -n "${UNIT_FILE:-}" ] && [ -f "$UNIT_FILE" ] || return 0
  grep -E '^ExecStart=' "$UNIT_FILE" 2>/dev/null | head -n1 | sed -E 's/^ExecStart=//' || true
}

read_unit_exec_bin() {
  local line
  line="$(read_unit_exec_start)"
  [ -n "$line" ] || return 0
  line="${line#-}"
  local bin
  bin="$(printf '%s\n' "$line" | awk '{print $1}')"
  strip_quotes "$bin"
}

read_unit_exec_flag() {
  local flag="$1"
  local line
  line="$(read_unit_exec_start)"
  [ -n "$line" ] || return 0
  local val=""
  val="$(printf '%s\n' "$line" | sed -nE "s/.*[[:space:]]${flag}[[:space:]]+([^[:space:]]+).*/\1/p" | head -n1 || true)"
  if [ -z "$val" ]; then
    val="$(printf '%s\n' "$line" | sed -nE "s/.*[[:space:]]${flag}=([^[:space:]]+).*/\1/p" | head -n1 || true)"
  fi
  strip_quotes "$val"
}

resolve_abs_path() {
  local p="$1"
  local base_cwd="$2"
  case "$p" in
    /*) printf '%s' "$p" ;;
    *)
      if [ -n "$base_cwd" ]; then
        printf '%s/%s' "${base_cwd%/}" "${p#./}"
      else
        printf '%s' "$p"
      fi
      ;;
  esac
}

# Target auto-detection (handles v1.0.0 hosts running panel-agent when panel-server.service is absent).
if [ "$TARGET_EXPLICIT" -eq 0 ]; then
  if unit_exists "panel-server" || [ -n "$(find_daemon_pid server)" ]; then
    TARGET="server"
  elif unit_exists "panel-agent" || [ -n "$(find_daemon_pid agent)" ]; then
    TARGET="agent"
    echo "[Panel] panel-server.service not found; detected panel-agent — switching to panel-agent update mode"
  elif [ "$INIT_SYS" = "openrc" ] && [ -x /etc/init.d/panel-agent ] && [ ! -x /etc/init.d/panel-server ]; then
    TARGET="agent"
    echo "[Panel] panel-server service not found; detected panel-agent — switching to panel-agent update mode"
  else
    TARGET="server"
  fi
fi

# Inspect running daemon and unit BEFORE stopping it.
DETECTED_PID="$(find_daemon_pid "$TARGET")"
PROC_CWD=""
PROC_EXE=""
if [ -n "$DETECTED_PID" ]; then
  PROC_CWD="$(readlink -f "/proc/${DETECTED_PID}/cwd" 2>/dev/null || true)"
  PROC_EXE="$(readlink "/proc/${DETECTED_PID}/exe" 2>/dev/null || true)"
  PROC_EXE="${PROC_EXE% (deleted)}"
fi

if [ "$SERVICE_EXPLICIT" -eq 0 ]; then
  CG_SVC="$(detect_unit_for_pid "$DETECTED_PID")"
  if [ -n "$CG_SVC" ]; then
    SERVICE_NAME="$CG_SVC"
  else
    SERVICE_NAME="panel-${TARGET}"
  fi
fi

UNIT_EXISTS=0
UNIT_FILE=""
if unit_exists "$SERVICE_NAME"; then
  UNIT_EXISTS=1
fi
if [ "$INIT_SYS" = "systemd" ]; then
  UNIT_FILE="$(unit_fragment_path "$SERVICE_NAME")"
fi

NEED_CREATE_UNIT=0
if [ "$INIT_SYS" = "systemd" ] && [ "$UNIT_EXISTS" -eq 0 ]; then
  if [ "$TARGET" = "server" ]; then
    NEED_CREATE_UNIT=1
    UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
  else
    echo "[Panel] ERROR: Unit ${SERVICE_NAME}.service not found. Reinstall agent from Master or restore /etc/systemd/system/panel-agent.service."
    exit 1
  fi
elif [ "$INIT_SYS" = "openrc" ] && [ ! -x "/etc/init.d/${SERVICE_NAME}" ]; then
  echo "[Panel] ERROR: OpenRC service /etc/init.d/${SERVICE_NAME} not found."
  exit 1
fi

# Resolve binary path.
UNIT_BIN="$(read_unit_exec_bin)"
BIN_PATH="$BIN_PATH_OVERRIDE"
if [ -z "$BIN_PATH" ] && [ -n "$UNIT_BIN" ]; then
  BIN_PATH="$UNIT_BIN"
fi
if [ -z "$BIN_PATH" ] && [ -n "$PROC_EXE" ]; then
  BIN_PATH="$PROC_EXE"
fi
if [ -z "$BIN_PATH" ]; then
  BIN_PATH="${INSTALL_DIR}/panel-${TARGET}"
fi
BIN_DIR="$(dirname "$BIN_PATH")"
if [ "$BIN_DIR" = "/" ] || [ "$BIN_DIR" = "." ]; then
  BIN_DIR="$INSTALL_DIR"
fi

# Resolve data directory & ports.
UNIT_DATA_DIR="$(read_unit_env PANEL_DATA_DIR)"
if [ -z "$UNIT_DATA_DIR" ] && [ "$TARGET" = "agent" ]; then
  UNIT_DATA_DIR="$(read_unit_exec_flag --data)"
fi
PROC_DATA_DIR="$(read_proc_env "$DETECTED_PID" PANEL_DATA_DIR)"
if [ "$TARGET" = "agent" ]; then
  DEFAULT_DATA_DIR="${INSTALL_DIR}/agent-data"
else
  DEFAULT_DATA_DIR="${INSTALL_DIR}/data"
fi
DATA_DIR="${ENV_DATA_DIR:-${UNIT_DATA_DIR:-${PROC_DATA_DIR:-$DEFAULT_DATA_DIR}}}"
DATA_DIR="$(resolve_abs_path "$DATA_DIR" "$PROC_CWD")"

UNIT_WEB_PORT="$(read_unit_env PANEL_WEB_PORT)"
if [ -z "$UNIT_WEB_PORT" ] && [ "$TARGET" = "agent" ]; then
  UNIT_WEB_PORT="$(read_unit_exec_flag --web-port)"
fi
PROC_WEB_PORT="$(read_proc_env "$DETECTED_PID" PANEL_WEB_PORT)"
if [ "$TARGET" = "agent" ]; then
  WEB_PORT="${ENV_WEB_PORT:-${UNIT_WEB_PORT:-${PROC_WEB_PORT:-}}}"
else
  WEB_PORT="${ENV_WEB_PORT:-${UNIT_WEB_PORT:-${PROC_WEB_PORT:-18888}}}"
fi

UNIT_API_PORT="$(read_unit_env PANEL_API_PORT)"
PROC_API_PORT="$(read_proc_env "$DETECTED_PID" PANEL_API_PORT)"
API_PORT="${ENV_API_PORT:-${UNIT_API_PORT:-${PROC_API_PORT:-19999}}}"

UNIT_ALLOW_HTTP="$(read_unit_env PANEL_ALLOW_HTTP)"
PROC_ALLOW_HTTP="$(read_proc_env "$DETECTED_PID" PANEL_ALLOW_HTTP)"
ALLOW_HTTP="${ENV_ALLOW_HTTP:-${UNIT_ALLOW_HTTP:-${PROC_ALLOW_HTTP:-}}}"

RELEASE_BASE=""
ASSET_NAME="panel-${TARGET}-linux-${GOARCH}"
REQUIRE_CHECKSUM=0
if [ -z "$LOCAL_FILE" ] && [ -z "$UPDATE_URL" ] && [ -n "$GH_REPO" ]; then
  RELEASE_BASE="https://github.com/${GH_REPO}/releases/latest/download"
  UPDATE_URL="${RELEASE_BASE}/${ASSET_NAME}"
  REQUIRE_CHECKSUM=1
elif [ -n "$UPDATE_URL" ]; then
  ASSET_NAME="${UPDATE_URL##*/}"
  ASSET_NAME="${ASSET_NAME%%\?*}"
fi

if [ -z "$LOCAL_FILE" ] && [ -z "$UPDATE_URL" ]; then
  echo "[Panel] Missing update source: pass --url, --repo, or --file"
  exit 1
fi

TMP_RAW="$(mktemp)"
TMP_BIN="$(mktemp)"
CHECKSUMS_FILE="$(mktemp)"
trap 'rm -f "$TMP_RAW" "$TMP_BIN" "$CHECKSUMS_FILE"' EXIT

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo ""
  fi
}

verify_sha256() {
  local file_path="$1"
  local asset="$2"
  local required="${3:-0}"
  if [ "$SKIP_CHECKSUM" = "1" ] || [ ! -f "$CHECKSUMS_FILE" ]; then
    [ "$required" -eq 1 ] && [ "$SKIP_CHECKSUM" != "1" ] && {
      echo "[Panel] ERROR: checksums.txt missing; aborting update"
      return 1
    }
    return 0
  fi
  local expected
  expected=$(awk -v name="$asset" '{
    f=$2; sub(/^\.\//, "", f);
    if (f == name) { print $1; exit }
  }' "$CHECKSUMS_FILE")
  if [ -z "$expected" ]; then
    if [ "$required" -eq 1 ]; then
      echo "[Panel] ERROR: no SHA-256 entry for ${asset} in checksums.txt"
      return 1
    fi
    return 0
  fi
  local actual
  actual=$(sha256_file "$file_path")
  if [ -z "$actual" ]; then
    echo "[Panel] ERROR: sha256sum/shasum unavailable"
    return 1
  fi
  if [ "$actual" != "$expected" ]; then
    echo "[Panel] ERROR: SHA-256 mismatch for ${asset} (expected=${expected}, got=${actual})"
    return 1
  fi
  return 0
}

if [ -n "$LOCAL_FILE" ]; then
  cp -f "$LOCAL_FILE" "$TMP_RAW"
else
  if [ "$SKIP_CHECKSUM" != "1" ]; then
    if [ -n "$RELEASE_BASE" ]; then
      curl -fsSL --connect-timeout 15 --max-time 60 "${RELEASE_BASE}/checksums.txt" -o "$CHECKSUMS_FILE"
    else
      URL_DIR="${UPDATE_URL%/*}"
      curl -fsSL --connect-timeout 10 --max-time 30 "${URL_DIR}/checksums.txt" -o "$CHECKSUMS_FILE" 2>/dev/null || rm -f "$CHECKSUMS_FILE"
    fi
  fi
  echo "[Panel] Downloading update from ${UPDATE_URL}..."
  curl -fsSL --connect-timeout 15 --max-time 300 "$UPDATE_URL" -o "$TMP_RAW"
  if [ -f "$CHECKSUMS_FILE" ] || [ "$REQUIRE_CHECKSUM" -eq 1 ]; then
    echo "[Panel] Verifying SHA-256 checksum..."
    verify_sha256 "$TMP_RAW" "$ASSET_NAME" "$REQUIRE_CHECKSUM"
  fi
fi

# Support transparent .gz decompression if magic bytes match 1f 8b
MAGIC_HEX=$(od -An -tx1 -N2 "$TMP_RAW" | tr -d ' \n')
if [ "$MAGIC_HEX" = "1f8b" ]; then
  gzip -dc "$TMP_RAW" > "$TMP_BIN"
else
  mv -f "$TMP_RAW" "$TMP_BIN"
fi

# Verify ELF magic (\x7fELF -> 7f454c46) and e_machine architecture
ELF_HEX=$(od -An -tx1 -N4 "$TMP_BIN" | tr -d ' \n')
if [ "$ELF_HEX" != "7f454c46" ]; then
  echo "[Panel] Downloaded file is not a valid Linux ELF binary (magic=${ELF_HEX})"
  exit 1
fi
ELF_MACH=$(od -An -tx1 -j18 -N2 "$TMP_BIN" | tr -d ' \n')
EXPECT_MACH="3e00"
[ "$GOARCH" = "arm64" ] && EXPECT_MACH="b700"
if [ "$ELF_MACH" != "$EXPECT_MACH" ]; then
  echo "[Panel] ELF architecture mismatch (e_machine=${ELF_MACH}, expected=${EXPECT_MACH} for ${GOARCH})"
  exit 1
fi
chmod 0755 "$TMP_BIN"

mkdir -p "${DATA_DIR}/backups" "$BIN_DIR"
echo "[Panel] Stopping ${SERVICE_NAME} & backing up database..."
if [ "$INIT_SYS" = "systemd" ] && [ "$UNIT_EXISTS" -eq 1 ]; then
  systemctl stop "$SERVICE_NAME" 2>/dev/null || true
elif [ "$INIT_SYS" = "openrc" ]; then
  rc-service "$SERVICE_NAME" stop 2>/dev/null || true
fi

if [ -n "$DETECTED_PID" ] && kill -0 "$DETECTED_PID" 2>/dev/null; then
  kill -TERM "$DETECTED_PID" 2>/dev/null || true
  for _ in $(seq 1 10); do
    kill -0 "$DETECTED_PID" 2>/dev/null || break
    sleep 1
  done
  if kill -0 "$DETECTED_PID" 2>/dev/null; then
    kill -KILL "$DETECTED_PID" 2>/dev/null || true
  fi
fi

BAK_DB=""
if [ -f "${DATA_DIR}/panel.db" ]; then
  if command -v sqlite3 >/dev/null 2>&1; then
    sqlite3 "${DATA_DIR}/panel.db" "PRAGMA wal_checkpoint(TRUNCATE);" >/dev/null 2>&1 || true
  fi
  BAK_DB="${DATA_DIR}/backups/pre-update-$(date +%s).db"
  cp -f "${DATA_DIR}/panel.db" "$BAK_DB"
  [ -f "${DATA_DIR}/panel.db-wal" ] && cp -f "${DATA_DIR}/panel.db-wal" "${BAK_DB}-wal" || true
  [ -f "${DATA_DIR}/panel.db-shm" ] && cp -f "${DATA_DIR}/panel.db-shm" "${BAK_DB}-shm" || true
  ls -1t "${DATA_DIR}/backups"/pre-update-*.db 2>/dev/null | tail -n +11 | xargs -r -I{} rm -f "{}" "{}-wal" "{}-shm" || true
fi

BAK_BIN="${BIN_PATH}.bak"
if [ -f "$BIN_PATH" ]; then
  cp -f "$BIN_PATH" "$BAK_BIN"
fi

mv -f "$TMP_BIN" "$BIN_PATH"
chmod 0755 "$BIN_PATH"

if [ "$TARGET" = "server" ]; then
  ln -sf "$BIN_PATH" /usr/local/bin/panel
elif ! unit_exists "panel-server" && [ -z "$(find_daemon_pid server)" ]; then
  ln -sf "$BIN_PATH" /usr/local/bin/panel
fi

if [ "$INIT_SYS" = "systemd" ]; then
  if [ "$NEED_CREATE_UNIT" -eq 1 ]; then
    echo "[Panel] Unit ${SERVICE_NAME}.service not found; creating ${UNIT_FILE}..."
    WORK_DIR="$BIN_DIR"
    ALLOW_HTTP_LINE=""
    if [ -n "$ALLOW_HTTP" ]; then
      ALLOW_HTTP_LINE="Environment=PANEL_ALLOW_HTTP=${ALLOW_HTTP}"
    fi
    cat >"$UNIT_FILE" <<EOF
[Unit]
Description=Panel Minimalist Server Ops Master
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${WORK_DIR}
Environment=HOME=/root
Environment=PANEL_DATA_DIR=${DATA_DIR}
Environment=PANEL_WEB_PORT=${WEB_PORT}
Environment=PANEL_API_PORT=${API_PORT}
${ALLOW_HTTP_LINE}
ExecStart=${BIN_PATH}
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF
    chmod 0644 "$UNIT_FILE"
    systemctl daemon-reload
    systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
  elif [ -f "$UNIT_FILE" ] && ! grep -Eq '^Environment=HOME=' "$UNIT_FILE"; then
    awk '
      /^\[Service\]$/ && !added { print; print "Environment=HOME=/root"; added=1; next }
      { print }
    ' "$UNIT_FILE" > "${UNIT_FILE}.tmp" && mv -f "${UNIT_FILE}.tmp" "$UNIT_FILE"
    chmod 0644 "$UNIT_FILE"
    systemctl daemon-reload
  fi
fi

service_is_active() {
  if [ "$INIT_SYS" = "systemd" ]; then
    systemctl is-active --quiet "$SERVICE_NAME"
  elif [ "$INIT_SYS" = "openrc" ]; then
    rc-service "$SERVICE_NAME" status >/dev/null 2>&1
  else
    return 1
  fi
}

echo "[Panel] Starting updated ${SERVICE_NAME} & running health check..."
START_OK=1
if [ "$INIT_SYS" = "systemd" ]; then
  if ! systemctl start "$SERVICE_NAME"; then
    START_OK=0
  fi
elif [ "$INIT_SYS" = "openrc" ]; then
  if ! rc-service "$SERVICE_NAME" start; then
    START_OK=0
  fi
fi

HEALTH_OK=0
if [ "$START_OK" -eq 1 ]; then
  if [ "$TARGET" = "server" ] || validate_port "$WEB_PORT"; then
    for _ in $(seq 1 12); do
      if service_is_active && { curl -fsSk "https://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1 || curl -fsS "http://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1; }; then
        HEALTH_OK=1
        break
      fi
      sleep 1
    done
  fi
  if [ "$HEALTH_OK" -ne 1 ] && [ "$TARGET" = "agent" ]; then
    if service_is_active; then
      sleep 2
      if service_is_active; then
        HEALTH_OK=1
      fi
    fi
  fi
fi

if [ "$START_OK" -ne 1 ] || [ "$HEALTH_OK" -ne 1 ]; then
  echo "[Panel] Health check failed after restart! Rolling back to previous binary & DB..."
  if [ "$INIT_SYS" = "systemd" ]; then
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
  elif [ "$INIT_SYS" = "openrc" ]; then
    rc-service "$SERVICE_NAME" stop 2>/dev/null || true
  fi
  if [ -f "$BAK_BIN" ]; then
    mv -f "$BAK_BIN" "$BIN_PATH"
  fi
  if [ -n "$BAK_DB" ] && [ -f "$BAK_DB" ]; then
    cp -f "$BAK_DB" "${DATA_DIR}/panel.db"
    if [ -f "${BAK_DB}-wal" ]; then
      cp -f "${BAK_DB}-wal" "${DATA_DIR}/panel.db-wal"
    else
      rm -f "${DATA_DIR}/panel.db-wal"
    fi
    if [ -f "${BAK_DB}-shm" ]; then
      cp -f "${BAK_DB}-shm" "${DATA_DIR}/panel.db-shm"
    else
      rm -f "${DATA_DIR}/panel.db-shm"
    fi
  fi
  if [ "$NEED_CREATE_UNIT" -eq 1 ] && [ "$START_OK" -ne 1 ]; then
    rm -f "$UNIT_FILE"
    systemctl daemon-reload 2>/dev/null || true
  else
    if [ "$INIT_SYS" = "systemd" ]; then
      systemctl start "$SERVICE_NAME" || true
    elif [ "$INIT_SYS" = "openrc" ]; then
      rc-service "$SERVICE_NAME" start || true
    fi
  fi
  exit 1
fi

# Sync helper binaries & scripts when updating from GitHub Release
if [ -n "$RELEASE_BASE" ]; then
  mkdir -p "$INSTALL_DIR"
  if [ "$TARGET" = "server" ]; then
    echo "[Panel] Syncing panel-agent binaries & helper scripts..."
    for a in amd64 arm64; do
      if curl -fsSL --connect-timeout 15 --max-time 300 "${RELEASE_BASE}/panel-agent-linux-${a}" -o "${INSTALL_DIR}/panel-agent-linux-${a}.new" 2>/dev/null; then
        if verify_sha256 "${INSTALL_DIR}/panel-agent-linux-${a}.new" "panel-agent-linux-${a}" 0; then
          mv -f "${INSTALL_DIR}/panel-agent-linux-${a}.new" "${INSTALL_DIR}/panel-agent-linux-${a}"
          chmod 0755 "${INSTALL_DIR}/panel-agent-linux-${a}"
        else
          rm -f "${INSTALL_DIR}/panel-agent-linux-${a}.new"
        fi
      else
        rm -f "${INSTALL_DIR}/panel-agent-linux-${a}.new"
      fi
    done
    if [ -f "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" ]; then
      ln -sf "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" "${INSTALL_DIR}/panel-agent"
    fi
    for sc in update.sh uninstall.sh; do
      if curl -fsSL --connect-timeout 15 --max-time 60 "${RELEASE_BASE}/${sc}" -o "${INSTALL_DIR}/${sc}.new" 2>/dev/null; then
        if verify_sha256 "${INSTALL_DIR}/${sc}.new" "${sc}" 0; then
          mv -f "${INSTALL_DIR}/${sc}.new" "${INSTALL_DIR}/${sc}"
          chmod 0755 "${INSTALL_DIR}/${sc}"
        else
          rm -f "${INSTALL_DIR}/${sc}.new"
        fi
      else
        rm -f "${INSTALL_DIR}/${sc}.new"
      fi
    done
  else
    echo "[Panel] Syncing update helper script..."
    if curl -fsSL --connect-timeout 15 --max-time 60 "${RELEASE_BASE}/update.sh" -o "${INSTALL_DIR}/update.sh.new" 2>/dev/null; then
      if verify_sha256 "${INSTALL_DIR}/update.sh.new" "update.sh" 0; then
        mv -f "${INSTALL_DIR}/update.sh.new" "${INSTALL_DIR}/update.sh"
        chmod 0755 "${INSTALL_DIR}/update.sh"
      else
        rm -f "${INSTALL_DIR}/update.sh.new"
      fi
    else
      rm -f "${INSTALL_DIR}/update.sh.new"
    fi
  fi
fi

if [ "$TARGET" = "agent" ]; then
  echo "[Panel] Updated successfully -> $("$BIN_PATH" --version 2>/dev/null || echo ok)"
else
  echo "[Panel] Updated successfully -> $(/usr/local/bin/panel version 2>/dev/null || echo ok)"
fi
