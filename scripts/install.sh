#!/usr/bin/env bash
set -euo pipefail

# Panel One-Click Installer (amd64 / arm64) with SHA-256 verification
usage() {
  cat <<'EOF'
Usage: install.sh [options]

Options:
  -p, --web-port <port>     Panel Web UI / HTTPS port (default: 18888)
      --api-port <port>     Panel Agent Hub / API port (default: 19999)
      --hub-port <port>     Alias for --api-port
      --data-dir <dir>      Panel data directory (default: /opt/panel/data)
      --restore-from-s3 <url>
                            Restore master data from an encrypted PNLMIG1 DR bundle URL
      --s3-ak <key>         S3 access key for --restore-from-s3
      --s3-sk <secret>      S3 secret key for --restore-from-s3
      --s3-region <region>  S3 region for --restore-from-s3 (default: auto)
      --dr-passphrase <pw>  Passphrase to decrypt the DR bundle
  -y, --yes, --non-interactive
                            Skip interactive prompts and use defaults/provided values
  -h, --help                Show this help message and exit

Environment variables:
  PANEL_WEB_PORT            Panel Web UI / HTTPS port
  PANEL_API_PORT            Panel Agent Hub / API port
  PANEL_DATA_DIR            Panel data directory
  PANEL_NON_INTERACTIVE=1   Skip interactive prompts
  PANEL_INIT_PASS           Initial admin password
  PANEL_LOCAL_INSTALL=1     Install local ./panel-server / panel-agent binaries
  PANEL_SKIP_CHECKSUM=1     Skip SHA-256 checksum verification
EOF
}

validate_port() {
  local p="${1:-}"
  [[ "$p" =~ ^[1-9][0-9]{0,4}$ ]] || return 1
  [ "$p" -ge 1 ] && [ "$p" -le 65535 ]
}

WEB_PORT="${PANEL_WEB_PORT:-}"
API_PORT="${PANEL_API_PORT:-}"
DATA_DIR="${PANEL_DATA_DIR:-}"
DR_S3_URL="${PANEL_DR_S3_URL:-}"
DR_S3_AK="${PANEL_DR_S3_AK:-}"
DR_S3_SK="${PANEL_DR_S3_SK:-}"
DR_S3_REGION="${PANEL_DR_S3_REGION:-auto}"
DR_PASSPHRASE="${PANEL_DR_PASSPHRASE:-}"
WEB_PORT_SET=0
API_PORT_SET=0
DATA_DIR_SET=0
[ -n "$WEB_PORT" ] && WEB_PORT_SET=1
[ -n "$API_PORT" ] && API_PORT_SET=1
[ -n "$DATA_DIR" ] && DATA_DIR_SET=1
NON_INTERACTIVE="${PANEL_NON_INTERACTIVE:-0}"

while [ $# -gt 0 ]; do
  case "$1" in
    -p|--web-port)
      if [ $# -lt 2 ]; then
        echo "[Panel] ERROR: missing value for $1" >&2
        exit 1
      fi
      WEB_PORT="$2"
      WEB_PORT_SET=1
      shift 2
      ;;
    --web-port=*)
      WEB_PORT="${1#*=}"
      WEB_PORT_SET=1
      shift
      ;;
    --api-port|--hub-port)
      if [ $# -lt 2 ]; then
        echo "[Panel] ERROR: missing value for $1" >&2
        exit 1
      fi
      API_PORT="$2"
      API_PORT_SET=1
      shift 2
      ;;
    --api-port=*|--hub-port=*)
      API_PORT="${1#*=}"
      API_PORT_SET=1
      shift
      ;;
    --data-dir)
      if [ $# -lt 2 ]; then
        echo "[Panel] ERROR: missing value for $1" >&2
        exit 1
      fi
      DATA_DIR="$2"
      DATA_DIR_SET=1
      shift 2
      ;;
    --data-dir=*)
      DATA_DIR="${1#*=}"
      DATA_DIR_SET=1
      shift
      ;;
    --restore-from-s3)
      [ $# -lt 2 ] && { echo "[Panel] ERROR: missing value for $1" >&2; exit 1; }
      DR_S3_URL="$2"
      shift 2
      ;;
    --restore-from-s3=*)
      DR_S3_URL="${1#*=}"
      shift
      ;;
    --s3-ak)
      [ $# -lt 2 ] && { echo "[Panel] ERROR: missing value for $1" >&2; exit 1; }
      DR_S3_AK="$2"
      shift 2
      ;;
    --s3-sk)
      [ $# -lt 2 ] && { echo "[Panel] ERROR: missing value for $1" >&2; exit 1; }
      DR_S3_SK="$2"
      shift 2
      ;;
    --s3-region)
      [ $# -lt 2 ] && { echo "[Panel] ERROR: missing value for $1" >&2; exit 1; }
      DR_S3_REGION="$2"
      shift 2
      ;;
    --dr-passphrase)
      [ $# -lt 2 ] && { echo "[Panel] ERROR: missing value for $1" >&2; exit 1; }
      DR_PASSPHRASE="$2"
      shift 2
      ;;
    -y|--yes|--non-interactive)
      NON_INTERACTIVE="1"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[Panel] ERROR: unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [ "$WEB_PORT_SET" -eq 1 ] && ! validate_port "$WEB_PORT"; then
  echo "[Panel] ERROR: invalid Web port: ${WEB_PORT} (must be 1-65535)" >&2
  exit 1
fi
if [ "$API_PORT_SET" -eq 1 ] && ! validate_port "$API_PORT"; then
  echo "[Panel] ERROR: invalid API/Hub port: ${API_PORT} (must be 1-65535)" >&2
  exit 1
fi
if [ "$WEB_PORT_SET" -eq 1 ] && [ "$API_PORT_SET" -eq 1 ] && [ "$WEB_PORT" = "$API_PORT" ]; then
  echo "[Panel] ERROR: Web port and API/Hub port must be different (both set to ${WEB_PORT})" >&2
  exit 1
fi

if [ "${EUID:-$(id -u)}" -ne 0 ]; then
  echo "[Panel] Please run as root (sudo bash install.sh)"
  exit 1
fi

ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *) echo "[Panel] Unsupported arch: $ARCH"; exit 1 ;;
esac

INSTALL_DIR="/opt/panel"
UNIT_FILE="/etc/systemd/system/panel-server.service"
read_unit_env() {
  local key="$1"
  [ -f "$UNIT_FILE" ] || return 0
  grep -E "^Environment=${key}=" "$UNIT_FILE" 2>/dev/null | head -n1 | sed -E "s/^Environment=${key}=//; s/^[\"']//; s/[\"']\$//" || true
}

if [ "$DATA_DIR_SET" -eq 0 ]; then
  UNIT_DATA_DIR="$(read_unit_env PANEL_DATA_DIR)"
  DATA_DIR="${UNIT_DATA_DIR:-/opt/panel/data}"
fi

UNIT_WEB_PORT="$(read_unit_env PANEL_WEB_PORT)"
UNIT_API_PORT="$(read_unit_env PANEL_API_PORT)"
DEFAULT_WEB_PORT="18888"
DEFAULT_API_PORT="19999"
if validate_port "$UNIT_WEB_PORT"; then
  DEFAULT_WEB_PORT="$UNIT_WEB_PORT"
fi
if validate_port "$UNIT_API_PORT"; then
  DEFAULT_API_PORT="$UNIT_API_PORT"
fi

port_in_use() {
  local port="$1"
  if command -v ss >/dev/null 2>&1; then
    ss -lntp 2>/dev/null | awk -v p=":${port}$" 'NR>1 && $4 ~ p && $0 !~ /panel-server/ { found=1 } END { exit found ? 0 : 1 }'
  elif command -v netstat >/dev/null 2>&1; then
    netstat -lntp 2>/dev/null | awk -v p=":${port}$" '$4 ~ p && $0 !~ /panel-server/ { found=1 } END { exit found ? 0 : 1 }'
  else
    return 1
  fi
}

CAN_PROMPT=0
TTY_IN=""
TTY_OUT=""
if [ "$NON_INTERACTIVE" != "1" ]; then
  if [ -t 0 ] && [ -t 1 ]; then
    CAN_PROMPT=1
    TTY_IN="/dev/stdin"
    TTY_OUT="/dev/tty"
    if ! ( : >/dev/tty ) 2>/dev/null; then
      TTY_OUT="/dev/stderr"
    fi
  elif [ -r /dev/tty ] && [ -w /dev/tty ] && ( : </dev/tty && : >/dev/tty ) 2>/dev/null; then
    CAN_PROMPT=1
    TTY_IN="/dev/tty"
    TTY_OUT="/dev/tty"
  fi
fi

prompt_port() {
  local label="$1"
  local default_val="$2"
  local disallow_val="$3"
  local input=""
  local confirm=""
  while true; do
    printf '[Panel] %s [默认 %s]: ' "$label" "$default_val" >"$TTY_OUT"
    if ! IFS= read -r input <"$TTY_IN"; then
      printf '\n' >"$TTY_OUT"
      echo "$default_val"
      return 0
    fi
    input="$(printf '%s' "$input" | tr -d '[:space:]')"
    if [ -z "$input" ]; then
      input="$default_val"
    fi
    if ! validate_port "$input"; then
      printf '[Panel] 无效端口 "%s"，请输入 1-65535 之间的整数。\n' "$input" >"$TTY_OUT"
      continue
    fi
    if [ -n "$disallow_val" ] && [ "$input" = "$disallow_val" ]; then
      printf '[Panel] 端口不能与另一个服务端口 (%s) 相同，请重新输入。\n' "$disallow_val" >"$TTY_OUT"
      continue
    fi
    if port_in_use "$input"; then
      printf '[Panel] 警告：端口 %s 当前已被其他进程占用，是否仍要使用？[y/N]: ' "$input" >"$TTY_OUT"
      if ! IFS= read -r confirm <"$TTY_IN"; then
        printf '\n' >"$TTY_OUT"
        continue
      fi
      case "$confirm" in
        y|Y|yes|YES) ;;
        *) continue ;;
      esac
    fi
    echo "$input"
    return 0
  done
}

if [ "$WEB_PORT_SET" -eq 0 ]; then
  if [ "$API_PORT_SET" -eq 1 ] && [ "$DEFAULT_WEB_PORT" = "$API_PORT" ]; then
    if [ "$API_PORT" != "18888" ]; then
      DEFAULT_WEB_PORT="18888"
    else
      DEFAULT_WEB_PORT="18889"
    fi
  fi
  if [ "$CAN_PROMPT" -eq 1 ]; then
    WEB_PORT="$(prompt_port "请输入面板 Web UI 端口 (1-65535)" "$DEFAULT_WEB_PORT" "$API_PORT")"
  else
    WEB_PORT="$DEFAULT_WEB_PORT"
  fi
fi

if [ "$API_PORT_SET" -eq 0 ]; then
  if [ "$DEFAULT_API_PORT" = "$WEB_PORT" ]; then
    if [ "$WEB_PORT" != "19999" ]; then
      DEFAULT_API_PORT="19999"
    else
      DEFAULT_API_PORT="19998"
    fi
  fi
  if [ "$CAN_PROMPT" -eq 1 ]; then
    API_PORT="$(prompt_port "请输入 Agent Hub / API 端口 (1-65535)" "$DEFAULT_API_PORT" "$WEB_PORT")"
  else
    API_PORT="$DEFAULT_API_PORT"
  fi
fi

if ! validate_port "$WEB_PORT"; then
  echo "[Panel] ERROR: invalid Web port: ${WEB_PORT} (must be 1-65535)" >&2
  exit 1
fi
if ! validate_port "$API_PORT"; then
  echo "[Panel] ERROR: invalid API/Hub port: ${API_PORT} (must be 1-65535)" >&2
  exit 1
fi
if [ "$WEB_PORT" = "$API_PORT" ]; then
  echo "[Panel] ERROR: Web port and API/Hub port must be different (both set to ${WEB_PORT})" >&2
  exit 1
fi

echo "[Panel] Config: Web Port=${WEB_PORT}, Hub Port=${API_PORT}, Data Dir=${DATA_DIR}"

BASE_URL="${PANEL_RELEASE_URL:-}"
GH_REPO="${PANEL_GITHUB_REPO:-lqqai/Panel}"
SKIP_CHECKSUM="${PANEL_SKIP_CHECKSUM:-0}"

if [ -z "$BASE_URL" ] && [ -n "$GH_REPO" ]; then
  BASE_URL="https://github.com/${GH_REPO}/releases/latest/download"
fi

mkdir -p "$INSTALL_DIR" "$DATA_DIR"
chmod 0700 "$DATA_DIR" || true

CHECKSUMS_FILE=""
INIT_PASS_FILE="${DATA_DIR}/.init_pass"
cleanup() {
  [ -n "$CHECKSUMS_FILE" ] && rm -f "$CHECKSUMS_FILE" || true
  rm -f "$INIT_PASS_FILE" || true
}
trap cleanup EXIT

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
  local asset_name="$2"
  if [ "$SKIP_CHECKSUM" = "1" ]; then
    echo "[Panel] WARNING: skipping SHA-256 check for ${asset_name} (PANEL_SKIP_CHECKSUM=1)"
    return 0
  fi
  if [ -z "$CHECKSUMS_FILE" ] || [ ! -f "$CHECKSUMS_FILE" ]; then
    echo "[Panel] ERROR: checksums.txt missing; cannot verify ${asset_name} (set PANEL_SKIP_CHECKSUM=1 to bypass)"
    return 1
  fi
  local expected
  expected=$(awk -v name="$asset_name" '{
    f=$2; sub(/^\.\//, "", f);
    if (f == name) { print $1; exit }
  }' "$CHECKSUMS_FILE")
  if [ -z "$expected" ]; then
    echo "[Panel] ERROR: no checksum entry for ${asset_name} in checksums.txt"
    return 1
  fi
  local actual
  actual=$(sha256_file "$file_path")
  if [ -z "$actual" ]; then
    echo "[Panel] ERROR: neither sha256sum nor shasum found on host"
    return 1
  fi
  if [ "$actual" != "$expected" ]; then
    echo "[Panel] ERROR: SHA-256 mismatch for ${asset_name} (expected=${expected}, got=${actual})"
    return 1
  fi
  return 0
}

SCRIPT_DIR=""
if [ -n "${BASH_SOURCE[0]:-}" ]; then
  SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

copy_local_agents() {
  local src_dir="$1"
  for a in amd64 arm64; do
    if [ -f "${src_dir}/panel-agent-linux-${a}" ]; then
      cp -f "${src_dir}/panel-agent-linux-${a}" "${INSTALL_DIR}/panel-agent-linux-${a}.new"
      mv -f "${INSTALL_DIR}/panel-agent-linux-${a}.new" "${INSTALL_DIR}/panel-agent-linux-${a}"
      chmod 0755 "${INSTALL_DIR}/panel-agent-linux-${a}"
    fi
  done
  if [ -f "${src_dir}/panel-agent" ] && [ ! -f "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" ]; then
    cp -f "${src_dir}/panel-agent" "${INSTALL_DIR}/panel-agent-linux-${GOARCH}.new"
    mv -f "${INSTALL_DIR}/panel-agent-linux-${GOARCH}.new" "${INSTALL_DIR}/panel-agent-linux-${GOARCH}"
    chmod 0755 "${INSTALL_DIR}/panel-agent-linux-${GOARCH}"
  fi
  if [ -f "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" ]; then
    ln -sf "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" "${INSTALL_DIR}/panel-agent"
  fi
}

if [ "${PANEL_LOCAL_INSTALL:-0}" = "1" ] && [ -n "$SCRIPT_DIR" ] && [ -f "${SCRIPT_DIR}/panel-server" ]; then
  cp -f "${SCRIPT_DIR}/panel-server" "${INSTALL_DIR}/panel-server.new"
  mv -f "${INSTALL_DIR}/panel-server.new" "${INSTALL_DIR}/panel-server"
  copy_local_agents "$SCRIPT_DIR"
elif [ "${PANEL_LOCAL_INSTALL:-0}" = "1" ] && [ -f "./panel-server" ]; then
  cp -f "./panel-server" "${INSTALL_DIR}/panel-server.new"
  mv -f "${INSTALL_DIR}/panel-server.new" "${INSTALL_DIR}/panel-server"
  copy_local_agents "."
elif [ -n "$BASE_URL" ]; then
  if [ "$SKIP_CHECKSUM" != "1" ]; then
    CHECKSUMS_FILE="$(mktemp)"
    echo "[Panel] Fetching checksums from ${BASE_URL}/checksums.txt..."
    if ! curl -fsSL --connect-timeout 15 --max-time 60 "${BASE_URL}/checksums.txt" -o "$CHECKSUMS_FILE"; then
      echo "[Panel] ERROR: failed to download checksums.txt (set PANEL_SKIP_CHECKSUM=1 to bypass)"
      exit 1
    fi
  fi

  echo "[Panel] Downloading panel-server (linux/${GOARCH}) from ${BASE_URL}..."
  curl -fsSL --connect-timeout 15 --max-time 300 "${BASE_URL}/panel-server-linux-${GOARCH}" -o "${INSTALL_DIR}/panel-server.new"
  verify_sha256 "${INSTALL_DIR}/panel-server.new" "panel-server-linux-${GOARCH}"
  mv -f "${INSTALL_DIR}/panel-server.new" "${INSTALL_DIR}/panel-server"

  for a in amd64 arm64; do
    if curl -fsSL --connect-timeout 15 --max-time 300 "${BASE_URL}/panel-agent-linux-${a}" -o "${INSTALL_DIR}/panel-agent-linux-${a}.new" 2>/dev/null; then
      if verify_sha256 "${INSTALL_DIR}/panel-agent-linux-${a}.new" "panel-agent-linux-${a}"; then
        mv -f "${INSTALL_DIR}/panel-agent-linux-${a}.new" "${INSTALL_DIR}/panel-agent-linux-${a}"
        chmod 0755 "${INSTALL_DIR}/panel-agent-linux-${a}"
      else
        rm -f "${INSTALL_DIR}/panel-agent-linux-${a}.new"
        [ "$a" = "$GOARCH" ] && exit 1 || echo "[Panel] WARNING: panel-agent-linux-${a} checksum verification failed; skipped"
      fi
    else
      rm -f "${INSTALL_DIR}/panel-agent-linux-${a}.new"
      if [ "$a" != "$GOARCH" ]; then
        echo "[Panel] WARNING: failed to fetch cross-arch panel-agent-linux-${a} (optional)"
      fi
    fi
  done
  if [ -f "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" ]; then
    ln -sf "${INSTALL_DIR}/panel-agent-linux-${GOARCH}" "${INSTALL_DIR}/panel-agent"
  fi

  for sc in update.sh uninstall.sh; do
    if curl -fsSL --connect-timeout 15 --max-time 60 "${BASE_URL}/${sc}" -o "${INSTALL_DIR}/${sc}.new" 2>/dev/null; then
      if [ "$SKIP_CHECKSUM" = "1" ] || verify_sha256 "${INSTALL_DIR}/${sc}.new" "${sc}"; then
        mv -f "${INSTALL_DIR}/${sc}.new" "${INSTALL_DIR}/${sc}"
      else
        rm -f "${INSTALL_DIR}/${sc}.new"
        exit 1
      fi
    else
      rm -f "${INSTALL_DIR}/${sc}.new"
    fi
  done
else
  echo "[Panel] Set PANEL_RELEASE_URL / PANEL_GITHUB_REPO, or place panel-server next to install.sh"
  exit 1
fi

for s in install.sh update.sh uninstall.sh; do
  if [ -n "$SCRIPT_DIR" ] && [ -f "${SCRIPT_DIR}/${s}" ] && [ "${SCRIPT_DIR}/${s}" != "${INSTALL_DIR}/${s}" ]; then
    cp -f "${SCRIPT_DIR}/${s}" "${INSTALL_DIR}/${s}"
  fi
  [ -f "${INSTALL_DIR}/${s}" ] && chmod 0755 "${INSTALL_DIR}/${s}" || true
done

chmod 0755 "${INSTALL_DIR}/panel-server"
[ -f "${INSTALL_DIR}/panel-agent" ] && chmod 0755 "${INSTALL_DIR}/panel-agent" || true
ln -sf "${INSTALL_DIR}/panel-server" /usr/local/bin/panel

if [ -n "$DR_S3_URL" ]; then
  if [ -z "$DR_PASSPHRASE" ]; then
    echo "[Panel] ERROR: --restore-from-s3 requires --dr-passphrase (or PANEL_DR_PASSPHRASE)" >&2
    exit 1
  fi
  echo "[Panel] Restoring master disaster recovery bundle from ${DR_S3_URL}..."
  PANEL_DATA_DIR="${DATA_DIR}" PANEL_DR_PASSPHRASE="${DR_PASSPHRASE}" \
    PANEL_DR_S3_AK="${DR_S3_AK}" PANEL_DR_S3_SK="${DR_S3_SK}" PANEL_DR_S3_REGION="${DR_S3_REGION}" \
    /usr/local/bin/panel restore-dr --s3-url "${DR_S3_URL}"
fi

if [ -n "${PANEL_INIT_PASS:-}" ]; then
  (umask 077 && printf '%s\n' "${PANEL_INIT_PASS}" > "$INIT_PASS_FILE")
fi

cat >/etc/systemd/system/panel-server.service <<EOF
[Unit]
Description=Panel Minimalist Server Ops Master
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${INSTALL_DIR}
Environment=HOME=/root
Environment=PANEL_DATA_DIR=${DATA_DIR}
Environment=PANEL_WEB_PORT=${WEB_PORT}
Environment=PANEL_API_PORT=${API_PORT}
ExecStart=${INSTALL_DIR}/panel-server
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable panel-server
systemctl restart panel-server

if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow "${WEB_PORT}/tcp" >/dev/null 2>&1 || true
  ufw allow "${API_PORT}/tcp" >/dev/null 2>&1 || true
elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --permanent --add-port="${WEB_PORT}/tcp" --add-port="${API_PORT}/tcp" >/dev/null 2>&1 || true
  firewall-cmd --reload >/dev/null 2>&1 || true
fi

for _ in $(seq 1 15); do
  if curl -fsSk "https://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1 || curl -fsS "http://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
rm -f "$INIT_PASS_FILE" || true

systemctl is-active panel-server >/dev/null
SCHEME="http"
if curl -fsSk "https://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1; then
  SCHEME="https"
fi
IP=$(curl -fsS --max-time 3 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')
ENT_PATH=$(/usr/local/bin/panel info 2>/dev/null | awk '/^Entrance/{print $3}' || true)
if [ "$ENT_PATH" = "(disabled)" ]; then
  ENT_PATH=""
elif [ -z "$ENT_PATH" ]; then
  ENT_PATH="/panel"
fi

DISPLAY_HOST="$IP"
if [[ "$DISPLAY_HOST" == *:* ]]; then
  DISPLAY_HOST="[${DISPLAY_HOST}]"
fi
echo "=============================================="
echo " PANEL installed successfully"
echo " Version  : $(/usr/local/bin/panel version 2>/dev/null || echo unknown)"
echo " URL      : ${SCHEME}://${DISPLAY_HOST}:${WEB_PORT}${ENT_PATH}"
echo " Hub Port : ${API_PORT}"
[ -f "${DATA_DIR}/init_admin.txt" ] && cat "${DATA_DIR}/init_admin.txt"
echo " CLI      : panel info | panel update | panel uninstall"
echo "=============================================="
