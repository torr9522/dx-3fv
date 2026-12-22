#!/usr/bin/env bash
set -Eeuo pipefail

REPOSITORY="torr9522/dx-3fv"
VERSION="${VERSION:-v2.0.0-rc.1}"
PROXY_ENABLED="${PROXY_ENABLED:-false}"
PROXY_URL="${PROXY_URL:-}"
INSTANCE="${DX3FV_AGENT_INSTANCE:-dx-3fv-agent}"
PANEL_ADDR=""
SECRET=""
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
  VERSION=v2.0.0-rc.1 bash install.sh -a <panel-host[:port]> -s <node-secret>
  bash install.sh --uninstall
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -a|--addr) [[ $# -ge 2 ]] || fail "-a 缺少面板地址"; PANEL_ADDR="$2"; shift 2 ;;
    -s|--secret) [[ $# -ge 2 ]] || fail "-s 缺少节点密钥"; SECRET="$2"; shift 2 ;;
    -v|--version) [[ $# -ge 2 ]] || fail "--version 缺少版本号"; VERSION="$2"; shift 2 ;;
    --instance) [[ $# -ge 2 ]] || fail "--instance 缺少实例名"; INSTANCE="$2"; shift 2 ;;
    --uninstall) UNINSTALL=true; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "未知参数: $1" ;;
  esac
done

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

if ! command -v curl >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update && apt-get install -y --no-install-recommends ca-certificates curl tar gzip
fi

ca_bundle="${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}"
[[ -s "$ca_bundle" ]] || fail "缺少系统 CA 证书包: $ca_bundle"

# Strip scheme if caller passed https://host
clean_addr="${PANEL_ADDR#https://}"
clean_addr="${clean_addr#http://}"
clean_addr="${clean_addr%/}"

WORK_DIR=$(mktemp -d /var/tmp/dx-3fv-agent-install.XXXXXX)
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
[[ -x "${release_dir}/bin/dx-3fv-agent" ]] || fail "发布包缺少 dx-3fv-agent 可执行文件"

cfg_tmp="${WORK_DIR}/config.json"
(
  umask 077
  printf '{"addr":"%s","secret":"%s","http":0,"tls":0,"socks":0,"version":"%s"}\n' "$clean_addr" "$SECRET" "$VERSION" >"$cfg_tmp"
)

if [[ "$INSTANCE" == "dx-3fv-agent" ]]; then
  DX3FV_ALLOW_REINSTALL=1 "${release_dir}/scripts/install-agent-native.sh" "$release_dir" "$cfg_tmp"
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
