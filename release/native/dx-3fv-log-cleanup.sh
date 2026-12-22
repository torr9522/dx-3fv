#!/usr/bin/env bash
set -euo pipefail

# DX-3FV independent 7-day log retention helper.
# Strictly scoped to /var/log/dx-3fv and /var/log/dx-3fv-agent only.
# Never modifies shared systemd-journald configuration or other projects.

RETENTION_DAYS=${DX3FV_LOG_RETENTION_DAYS:-7}

for cfg in /etc/logrotate.d/dx-3fv /etc/logrotate.d/dx-3fv-agent; do
  if [[ -f "$cfg" ]] && command -v logrotate >/dev/null 2>&1; then
    logrotate -s /var/lib/logrotate/dx-3fv.status "$cfg" >/dev/null 2>&1 || true
  fi
done

for dir in /var/log/dx-3fv /var/log/dx-3fv-agent; do
  if [[ -d "$dir" ]]; then
    find "$dir" -maxdepth 1 -type f \( -name '*.log.*' -o -name '*.log-*.gz' -o -name '*.old.log' \) -mtime +"$RETENTION_DAYS" -delete
  fi
done
