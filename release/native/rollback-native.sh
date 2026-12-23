#!/usr/bin/env bash
set -euo pipefail

target=${1:-}
database_backup=${2:-}
if [[ -z "$target" && -f /var/lib/dx-3fv/previous-release ]]; then
  target=$(cat /var/lib/dx-3fv/previous-release)
fi
test -n "$target"
target=$(realpath -- "$target")
test -x "$target/bin/dx-3fv-paneld"
target_version=$(sed -n 's/^VERSION=//p' "$target/MANIFEST")
test -n "$target_version"
current=$(readlink -f /opt/dx-3fv/current)
rollback_safety_db=""
rollback_safety_env=""
stopped=0

restore_sqlite_backup() {
  local src=$1
  if [[ -f "$src" ]]; then
    rm -f -- /var/lib/dx-3fv/dx-3fv.db-wal /var/lib/dx-3fv/dx-3fv.db-shm
    install -m 0600 -o dx-3fv -g dx-3fv "$src" /var/lib/dx-3fv/dx-3fv.db
  fi
}

cleanup_safety_files() {
  if [[ -n "$rollback_safety_db" ]]; then
    rm -f -- "$rollback_safety_db"
  fi
  if [[ -n "$rollback_safety_env" ]]; then
    rm -f -- "$rollback_safety_env"
  fi
}

restore_current_on_error() {
  if [[ "$stopped" == 1 ]]; then
    systemctl stop dx-3fv-panel.service >/dev/null 2>&1 || true
    ln -sfn "$current" /opt/dx-3fv/current
    if [[ -n "$rollback_safety_db" && -f "$rollback_safety_db" ]]; then
      restore_sqlite_backup "$rollback_safety_db"
    fi
    if [[ -n "$rollback_safety_env" && -f "$rollback_safety_env" ]]; then
      install -m 0600 -o root -g root "$rollback_safety_env" /etc/dx-3fv/panel.env
    fi
    systemctl start dx-3fv-panel.service || true
  fi
  cleanup_safety_files
}
trap restore_current_on_error ERR

systemctl stop dx-3fv-panel.service
stopped=1
rollback_safety_env=$(mktemp /etc/dx-3fv/panel.env.rollback.XXXXXX)
install -m 0600 -o root -g root /etc/dx-3fv/panel.env "$rollback_safety_env"
if [[ -n "$database_backup" ]]; then
  database_backup=$(realpath -- "$database_backup")
  test -f "$database_backup"
  if [[ -f /var/lib/dx-3fv/dx-3fv.db ]]; then
    rollback_safety_db=$(mktemp /var/lib/dx-3fv/rollback-safety.XXXXXX.db)
    sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup '$rollback_safety_db'"
    chmod 0600 "$rollback_safety_db"
    chown dx-3fv:dx-3fv "$rollback_safety_db"
  fi
  restore_sqlite_backup "$database_backup"
fi
if grep -q '^FLUX_VERSION=' /etc/dx-3fv/panel.env; then
  sed -i "s/^FLUX_VERSION=.*/FLUX_VERSION=$target_version/" /etc/dx-3fv/panel.env
else
  printf '\nFLUX_VERSION=%s\n' "$target_version" >>/etc/dx-3fv/panel.env
fi
ln -sfn "$target" /opt/dx-3fv/current
systemctl start dx-3fv-panel.service
if ! "$target/scripts/health-check.sh"; then
  systemctl stop dx-3fv-panel.service
  ln -sfn "$current" /opt/dx-3fv/current
  if [[ -n "$rollback_safety_db" ]]; then
    restore_sqlite_backup "$rollback_safety_db"
  fi
  install -m 0600 -o root -g root "$rollback_safety_env" /etc/dx-3fv/panel.env
  systemctl start dx-3fv-panel.service
  stopped=0
  cleanup_safety_files
  exit 1
fi
stopped=0
trap - ERR
cleanup_safety_files
printf '%s\n' "$current" >/var/lib/dx-3fv/previous-release
chown dx-3fv:dx-3fv /var/lib/dx-3fv/previous-release
