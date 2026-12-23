#!/usr/bin/env bash
set -Eeuo pipefail

REPOSITORY="torr9522/dx-3fv"
VERSION="${VERSION:-v2.0.3}"
PROXY_ENABLED="${PROXY_ENABLED:-false}"
PROXY_URL="${PROXY_URL:-}"
INSTANCE="${DX3FV_AGENT_INSTANCE:-dx-3fv-agent}"
PANEL_ADDR=""
SECRET=""
LOCAL_PACKAGE=""
LOCAL_SHA256=""
UNINSTALL=false
WORK_DIR=""

log() { printf '[dx-3fv-agent] %s\n' "$*"; }
fail() { printf '[dx-3fv-agent] ERROR: %s\n' "$*" >&2; exit 1; }

cleanup() {
  if [[ -n "$WORK_DIR" && "$WORK_DIR" == /var/tmp/dx-3fv-agent-install.* ]]; then
    rm -rf -- "$WORK_DIR"
  fi
}
trap cleanup EXIT

usage() {
  cat <<'EOF'
DX-3FV native Agent installer (Debian/Linux amd64)

Usage:
  VERSION=v2.0.3 bash install.sh -a <panel-host[:port]> -s <node-secret>
  bash install.sh --package /path/to/dx-3fv-v2.0.3.tar.gz -a <panel-host[:port]> -s <node-secret>
  bash install.sh --uninstall
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -a|--addr) [[ $# -ge 2 ]] || fail "-a 缺少面板地址"; PANEL_ADDR="$2"; shift 2 ;;
    -s|--secret) [[ $# -ge 2 ]] || fail "-s 缺少节点密钥"; SECRET="$2"; shift 2 ;;
    -v|--version) [[ $# -ge 2 ]] || fail "--version 缺少版本号"; VERSION="$2"; shift 2 ;;
    --instance) [[ $# -ge 2 ]] || fail "--instance 缺少实例名"; INSTANCE="$2"; shift 2 ;;
    --package) [[ $# -ge 2 ]] || fail "--package 缺少本地安装包路径"; LOCAL_PACKAGE="$2"; shift 2 ;;
    --sha256) [[ $# -ge 2 ]] || fail "--sha256 缺少校验文件路径"; LOCAL_SHA256="$2"; shift 2 ;;
    --uninstall) UNINSTALL=true; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "未知参数: $1" ;;
  esac
done

# Strip trailing CR from copy-pasted arguments
PANEL_ADDR="${PANEL_ADDR%$'\r'}"
SECRET="${SECRET%$'\r'}"
VERSION="${VERSION%$'\r'}"
INSTANCE="${INSTANCE%$'\r'}"

[[ $EUID -eq 0 ]] || fail "必须以 root 运行"
[[ "$INSTANCE" =~ ^[a-z0-9][a-z0-9_-]{1,31}$ ]] || fail "无效实例名: $INSTANCE"

OPT_DIR="/opt/${INSTANCE}"
LOG_DIR="/var/log/${INSTANCE}"
UNIT_FILE="/etc/systemd/system/${INSTANCE}.service"

if $UNINSTALL; then
  log "卸载 ${INSTANCE}"
  systemctl disable --now "${INSTANCE}.service" >/dev/null 2>&1 || true
  rm -f -- "$UNIT_FILE" "/etc/logrotate.d/${INSTANCE}"
  rm -rf -- "$OPT_DIR" "$LOG_DIR"
  systemctl daemon-reload >/dev/null 2>&1 || true
  log "${INSTANCE} 卸载完成"
  exit 0
fi

[[ -n "$PANEL_ADDR" ]] || fail "必须通过 -a 提供面板地址"
[[ -n "$SECRET" ]] || fail "必须通过 -s 提供节点密钥"
[[ "$(uname -m)" == "x86_64" ]] || fail "当前只支持 x86_64/amd64"
[[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.]+)?$ ]] || fail "无效版本号: $VERSION"

if [[ -z "$LOCAL_PACKAGE" ]]; then
  if ! command -v curl >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update && apt-get install -y --no-install-recommends ca-certificates curl tar gzip
  fi
else
  command -v tar >/dev/null 2>&1 || fail "离线安装需要系统已安装 tar"
  command -v sha256sum >/dev/null 2>&1 || fail "离线安装需要系统已安装 sha256sum"
fi

ca_bundle="${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}"
[[ -s "$ca_bundle" ]] || fail "缺少系统 CA 证书包: $ca_bundle"

# Strip scheme if caller passed https://host
clean_addr="${PANEL_ADDR#https://}"
clean_addr="${clean_addr#http://}"
clean_addr="${clean_addr%/}"

WORK_DIR=$(mktemp -d /var/tmp/dx-3fv-agent-install.XXXXXX)

if [[ -n "$LOCAL_PACKAGE" ]]; then
  [[ -f "$LOCAL_PACKAGE" ]] || fail "本地安装包不存在: $LOCAL_PACKAGE"
  local_pkg_abs=$(realpath -- "$LOCAL_PACKAGE")
  sha_file="$LOCAL_SHA256"
  if [[ -z "$sha_file" && -f "${local_pkg_abs}.sha256" ]]; then
    sha_file="${local_pkg_abs}.sha256"
  fi
  if [[ -n "$sha_file" ]]; then
    [[ -f "$sha_file" ]] || fail "校验文件不存在: $sha_file"
    expected_sha=$(awk 'NR==1 {print $1}' "$sha_file")
    [[ "$expected_sha" =~ ^[0-9a-fA-F]{64}$ ]] || fail "校验文件格式无效: $sha_file"
    printf '%s  %s\n' "$expected_sha" "$local_pkg_abs" | sha256sum -c - || fail "离线安装包 SHA256 校验失败，拒绝安装"
  fi
  log "使用本地离线安装包安装（不访问 GitHub）: ${local_pkg_abs}"
  tar -xzf "$local_pkg_abs" -C "$WORK_DIR"
  release_dir=$(find "$WORK_DIR" -mindepth 1 -maxdepth 1 -type d -name 'dx-3fv-*' | head -n 1)
  [[ -n "$release_dir" && -f "${release_dir}/MANIFEST" ]] || fail "离线安装包目录结构无效"
  VERSION=$(sed -n 's/^VERSION=//p' "${release_dir}/MANIFEST")
  [[ -n "$VERSION" ]] || fail "离线安装包 MANIFEST 缺少 VERSION"
else
  tar_name="dx-3fv-${VERSION}.tar.gz"
  sha_name="${tar_name}.sha256"
  base_url="https://github.com/${REPOSITORY}/releases/download/${VERSION}"
  if [[ "${PROXY_ENABLED,,}" == "true" && -n "$PROXY_URL" ]]; then
    base_url="${PROXY_URL%/}/${base_url}"
  fi

  log "从 GitHub Release 下载 ${VERSION} (${tar_name})"
  curl -fL --retry 3 --connect-timeout 15 --proto '=https' --tlsv1.2 "${base_url}/${sha_name}" -o "${WORK_DIR}/${sha_name}" || fail "无法下载校验文件 ${sha_name}"
  curl -fL --retry 3 --connect-timeout 15 --proto '=https' --tlsv1.2 "${base_url}/${tar_name}" -o "${WORK_DIR}/${tar_name}" || fail "无法下载发布包 ${tar_name}"

  expected_sha=$(awk 'NR==1 {print $1}' "${WORK_DIR}/${sha_name}")
  [[ "$expected_sha" =~ ^[0-9a-fA-F]{64}$ ]] || fail "校验文件格式无效: ${sha_name}"
  printf '%s  %s\n' "$expected_sha" "${WORK_DIR}/${tar_name}" | sha256sum -c - || fail "发布包 SHA256 校验失败，拒绝安装"

  tar -xzf "${WORK_DIR}/${tar_name}" -C "$WORK_DIR"
  release_dir="${WORK_DIR}/dx-3fv-${VERSION}"
fi
[[ -x "${release_dir}/bin/dx-3fv-agent" ]] || fail "发布包缺少 dx-3fv-agent 可执行文件"

# Round 20 safety guard: prevent accidentally overwriting an existing normal forwarding Agent with landing mode
if [[ "${AGENT_MODE:-normal}" == "landing" && "${ALLOW_MODE_SWITCH:-0}" != "1" ]]; then
  existing_cfg="${OPT_DIR}/current/config.json"
  existing_marker="${OPT_DIR}/current/.agent-mode"
  if [[ -f "$existing_cfg" ]] && ! grep -q '"mode"[[:space:]]*:[[:space:]]*"landing"' "$existing_cfg" 2>/dev/null; then
    if [[ ! -f "$existing_marker" ]] || [[ "$(tr -d '[:space:]' < "$existing_marker" 2>/dev/null)" != "landing" ]]; then
      fail "检测到 ${OPT_DIR} 已存在完整转发模式（normal）的 Agent 配置，拒绝覆盖为落地模式（landing），避免中断既有转发业务。如确需切换，请显式设置 ALLOW_MODE_SWITCH=1。"
    fi
  fi
fi

cfg_tmp="${WORK_DIR}/config.json"
(
  umask 077
  AGENT_MODE="${AGENT_MODE:-normal}"
  case "$AGENT_MODE" in
    normal|"")
      printf '{"addr":"%s","secret":"%s","http":0,"tls":0,"socks":0,"mode":"normal","version":"%s"}\n' "$clean_addr" "$SECRET" "$VERSION" >"$cfg_tmp"
      ;;
    landing)
      printf '{"addr":"%s","secret":"%s","http":0,"tls":0,"socks":0,"mode":"landing","metric_interval_sec":%s,"version":"%s"}\n' "$clean_addr" "$SECRET" "${METRIC_INTERVAL_SEC:-15}" "$VERSION" >"$cfg_tmp"
      ;;
    *)
      fail "无效的 AGENT_MODE=${AGENT_MODE}（仅支持 normal 或 landing）"
      ;;
  esac
)

if [[ "$INSTANCE" == "dx-3fv-agent" ]]; then
  DX3FV_ALLOW_REINSTALL=1 "${release_dir}/scripts/install-agent-native.sh" "$release_dir" "$cfg_tmp"
  if [[ "${AGENT_MODE:-normal}" == "landing" ]]; then
    printf 'landing\n' > "${OPT_DIR}/current/.agent-mode"
    chmod 600 "${OPT_DIR}/current/.agent-mode"
    mkdir -p "/etc/systemd/system/${INSTANCE}.service.d"
    printf '[Service]\nEnvironment=DX3FV_AGENT_MODE=landing\n' > "/etc/systemd/system/${INSTANCE}.service.d/10-agent-mode.conf"
    systemctl daemon-reload
    systemctl restart "${INSTANCE}.service"
  fi
else
  # Isolated named instance installation (never touches default dx-3fv-agent)
  install -d -m 0755 "${OPT_DIR}/releases"
  install -d -m 0750 "$LOG_DIR"
  target="${OPT_DIR}/releases/${INSTANCE}-${VERSION}"
  systemctl stop "${INSTANCE}.service" >/dev/null 2>&1 || true
  rm -rf -- "$target"
  install -d -m 0755 "$target"
  install -m 0755 "${release_dir}/bin/dx-3fv-agent" "${target}/dx-3fv-agent"
  install -m 0600 "$cfg_tmp" "${target}/config.json"
  if [[ "${AGENT_MODE:-normal}" == "landing" ]]; then
    printf 'landing\n' > "${target}/.agent-mode"
    chmod 600 "${target}/.agent-mode"
  fi
  install -m 0600 "${release_dir}/deploy/agent-gost.json" "${target}/gost.json"
  cat >"$UNIT_FILE" <<EOF
[Unit]
Description=DX-3FV forwarding agent (${INSTANCE})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=${OPT_DIR}/current
UMask=0027
ExecStartPre=/bin/mkdir -p -m 0750 ${LOG_DIR}
$(if [[ "${AGENT_MODE:-normal}" == "landing" ]]; then echo "Environment=DX3FV_AGENT_MODE=landing"; fi)
ExecStart=${OPT_DIR}/current/dx-3fv-agent
StandardOutput=append:${LOG_DIR}/agent.log
StandardError=append:${LOG_DIR}/agent.log
Restart=always
RestartSec=5s
LimitNOFILE=1048576
RestrictAddressFamilies=AF_UNIX AF_INET

[Install]
WantedBy=multi-user.target
EOF
  chmod 0644 "$UNIT_FILE"
  ln -sfn "$target" "${OPT_DIR}/current"
  systemctl daemon-reload
  systemctl enable --now "${INSTANCE}.service"
  sleep 2
  systemctl is-active --quiet "${INSTANCE}.service" || fail "${INSTANCE}.service 未能正常启动"
fi

log "安装成功: instance=${INSTANCE} version=${VERSION} panel=${clean_addr}"
