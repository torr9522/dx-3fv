#!/usr/bin/env bash
set -euo pipefail

release_dir=${1:?usage: upgrade-native.sh RELEASE_DIR}
release_dir=$(realpath -- "$release_dir")
test -x "$release_dir/bin/dx-3fv-paneld"
(cd "$release_dir" && sha256sum -c SHA256SUMS)
version=$(sed -n 's/^VERSION=//p' "$release_dir/MANIFEST")
test -n "$version"
target="/opt/dx-3fv/releases/dx-3fv-$version"
test ! -e "$target"
previous=$(readlink -f /opt/dx-3fv/current)
test -n "$previous"
stopped=0
env_changed=0
target_created=0
env_backup=""
db_backup=""

restore_sqlite_backup() {
  local src=$1
  if [[ -f "$src" ]]; then
    rm -f -- /var/lib/dx-3fv/dx-3fv.db-wal /var/lib/dx-3fv/dx-3fv.db-shm
    install -m 0600 -o dx-3fv -g dx-3fv "$src" /var/lib/dx-3fv/dx-3fv.db
  fi
}

restart_previous_on_error() {
  if [[ "$stopped" == 1 ]]; then
    systemctl stop dx-3fv-panel.service >/dev/null 2>&1 || true
    ln -sfn "$previous" /opt/dx-3fv/current
    if [[ -n "$db_backup" ]]; then
      restore_sqlite_backup "$db_backup"
    fi
    if [[ "$env_changed" == 1 && -n "$env_backup" ]]; then
      install -m 0600 -o root -g root "$env_backup" /etc/dx-3fv/panel.env
    fi
    if [[ -f "$previous/deploy/dx-3fv-panel.service" ]]; then
      install -m 0644 "$previous/deploy/dx-3fv-panel.service" /etc/systemd/system/dx-3fv-panel.service
      systemctl daemon-reload
    fi
    if [[ "$target_created" == 1 ]]; then
      rm -rf -- "$target"
    fi
    systemctl start dx-3fv-panel.service || true
  fi
}
trap restart_previous_on_error ERR

backup_dir="/var/lib/dx-3fv/backups/$(date -u +%Y%m%dT%H%M%SZ)"
install -d -m 0750 -o dx-3fv -g dx-3fv "$backup_dir"
env_backup="$backup_dir/panel.env"
install -m 0600 -o root -g root /etc/dx-3fv/panel.env "$env_backup"
systemctl stop dx-3fv-panel.service
stopped=1
if [[ -f /var/lib/dx-3fv/dx-3fv.db ]]; then
  sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup '$backup_dir/dx-3fv.db'"
  chmod 0600 "$backup_dir/dx-3fv.db"
  chown dx-3fv:dx-3fv "$backup_dir/dx-3fv.db"
  db_backup="$backup_dir/dx-3fv.db"
fi
cp -a "$release_dir" "$target"
target_created=1
chown -R root:root "$target"
sed -i "s/^FLUX_VERSION=.*/FLUX_VERSION=$version/" /etc/dx-3fv/panel.env
env_changed=1
install -d -m 0750 -o dx-3fv -g dx-3fv /var/log/dx-3fv
if [[ -f "$target/deploy/dx-3fv-panel.service" ]]; then
  install -m 0644 "$target/deploy/dx-3fv-panel.service" /etc/systemd/system/dx-3fv-panel.service
  systemctl daemon-reload
fi
if [[ -d /etc/logrotate.d && -f "$target/deploy/dx-3fv-panel.logrotate" ]]; then
  install -m 0644 "$target/deploy/dx-3fv-panel.logrotate" /etc/logrotate.d/dx-3fv
fi
if [[ -d /etc/cron.daily && -f "$target/scripts/dx-3fv-log-cleanup.sh" ]]; then
  install -m 0755 "$target/scripts/dx-3fv-log-cleanup.sh" /etc/cron.daily/dx-3fv-log-cleanup
fi
ln -sfn "$target" /opt/dx-3fv/current
systemctl start dx-3fv-panel.service
if ! "$target/scripts/health-check.sh"; then
  systemctl stop dx-3fv-panel.service
  ln -sfn "$previous" /opt/dx-3fv/current
  if [[ -n "$db_backup" ]]; then
    restore_sqlite_backup "$db_backup"
  fi
  install -m 0600 -o root -g root "$env_backup" /etc/dx-3fv/panel.env
  env_changed=0
  if [[ -f "$previous/deploy/dx-3fv-panel.service" ]]; then
    install -m 0644 "$previous/deploy/dx-3fv-panel.service" /etc/systemd/system/dx-3fv-panel.service
    systemctl daemon-reload
  fi
  rm -rf -- "$target"
  target_created=0
  systemctl start dx-3fv-panel.service
  stopped=0
  "$previous/scripts/health-check.sh"
  exit 1
fi
stopped=0
env_changed=0
target_created=0
trap - ERR
printf '%s\n' "$previous" >/var/lib/dx-3fv/previous-release
chown dx-3fv:dx-3fv /var/lib/dx-3fv/previous-release
