#!/usr/bin/env bash
set -Eeuo pipefail

PURGE_DATA=false
while [[ $# -gt 0 ]]; do
  case "$1" in
    --purge-data) PURGE_DATA=true; shift ;;
    --help|-h)
      cat <<'EOF'
DX-3FV native uninstaller (strictly scoped to DX-3FV assets)

Usage: bash uninstall-native.sh [--purge-data]
  Default: stops service and removes binaries/config/Caddy site while preserving /var/lib/dx-3fv.
  --purge-data: also removes /var/lib/dx-3fv database directory and /root/.config/dx-3fv/admin.env.
EOF
      exit 0
      ;;
    *) printf '[dx-3fv] ERROR: 未知参数: %s\n' "$1" >&2; exit 1 ;;
  esac
done

[[ $EUID -eq 0 ]] || { printf '[dx-3fv] ERROR: 必须以 root 运行\n' >&2; exit 1; }

printf '[dx-3fv] 停止并禁用 dx-3fv-panel.service\n'
systemctl disable --now dx-3fv-panel.service >/dev/null 2>&1 || true

# Only remove DX-3FV's own Caddy site file; NEVER touch unrelated sites in /etc/caddy/conf.d/
if [[ -f /etc/caddy/conf.d/dx-3fv.caddy ]]; then
  rm -f -- /etc/caddy/conf.d/dx-3fv.caddy
  if command -v caddy >/dev/null 2>&1 && [[ -f /etc/caddy/Caddyfile ]]; then
    if caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1; then
      systemctl reload caddy >/dev/null 2>&1 || systemctl restart caddy >/dev/null 2>&1 || true
    fi
  fi
fi

rm -f -- /etc/systemd/system/dx-3fv-panel.service
rm -f -- /etc/logrotate.d/dx-3fv
rm -f -- /etc/cron.daily/dx-3fv-log-cleanup
rm -f -- /opt/dx-3fv/current
rm -rf -- /opt/dx-3fv /etc/dx-3fv /var/log/dx-3fv
systemctl daemon-reload >/dev/null 2>&1 || true

if $PURGE_DATA; then
  printf '[dx-3fv] 清理 DX-3FV 数据目录 /var/lib/dx-3fv 与管理员凭据文件\n'
  rm -rf -- /var/lib/dx-3fv /root/.config/dx-3fv/admin.env
  rmdir --ignore-fail-on-non-empty /root/.config/dx-3fv >/dev/null 2>&1 || true
else
  printf '[dx-3fv] 已保留数据目录 /var/lib/dx-3fv（如需彻底清理请加 --purge-data）\n'
fi

printf '[dx-3fv] DX-3FV Panel 卸载完成（无关站点与系统服务未受影响）\n'
