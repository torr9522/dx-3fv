#!/usr/bin/env bash
set -euo pipefail

release_dir=${1:?usage: upgrade-native.sh RELEASE_DIR}
release_dir=$(realpath -- "$release_dir")

# Pre-stop validation: abort cleanly with zero Panel downtime on malformed/incompatible packages.
for required in MANIFEST SHA256SUMS bin/dx-3fv-paneld scripts/health-check.sh deploy/dx-3fv-panel.service; do
  if [[ ! -e "$release_dir/$required" ]]; then
    echo "升级失败：发布包结构不完整，缺少 $required" >&2
    exit 1
  fi
done
test -x "$release_dir/bin/dx-3fv-paneld"

manifest_arch=$(sed -n 's/^ARCH=//p' "$release_dir/MANIFEST" | head -n 1 | tr -d '[:space:]')
if [[ -n "$manifest_arch" ]]; then
  host_arch=$(uname -m)
  case "$host_arch" in
    x86_64|amd64) host_norm="amd64" ;;
    aarch64|arm64) host_norm="arm64" ;;
    *) host_norm="$host_arch" ;;
  esac
  if [[ "$manifest_arch" != "$host_norm" ]]; then
    echo "升级失败：发布包架构 ($manifest_arch) 与当前主机架构 ($host_norm/$host_arch) 不匹配" >&2
    exit 1
  fi
fi

(cd "$release_dir" && sha256sum -c SHA256SUMS)
version=$(sed -n 's/^VERSION=//p' "$release_dir/MANIFEST" | head -n 1 | tr -d '[:space:]')
test -n "$version"
target="/opt/dx-3fv/releases/dx-3fv-$version"
if [[ -e "$target" ]]; then
  echo "升级失败：目标版本目录已存在 ($target)" >&2
  exit 1
fi
previous=$(readlink -f /opt/dx-3fv/current)
test -n "$previous"

# Disk space precheck before stopping Panel (configurable via DX3FV_MIN_FREE_MB, default 128MB + 2x DB size).
min_free_mb=${DX3FV_MIN_FREE_MB:-128}
if [[ -f /var/lib/dx-3fv/dx-3fv.db ]]; then
  db_mb=$(( ($(stat -c '%s' /var/lib/dx-3fv/dx-3fv.db 2>/dev/null || echo 0) / 1048576) + 1 ))
  min_free_mb=$(( min_free_mb + db_mb * 2 ))
fi
for check_path in /opt/dx-3fv /var/lib/dx-3fv; do
  avail_mb=$(df -Pm "$check_path" | awk 'NR==2 {print $4}')
  if [[ -n "$avail_mb" && "$avail_mb" -lt "$min_free_mb" ]]; then
    echo "升级失败：$check_path 可用磁盘空间不足 (${avail_mb}MB < ${min_free_mb}MB)" >&2
    exit 1
  fi
done

upsert_flux_version() {
  local env_file=$1
  local new_ver=$2
  if grep -q '^FLUX_VERSION=' "$env_file"; then
    sed -i "s/^FLUX_VERSION=.*/FLUX_VERSION=$new_ver/" "$env_file"
  else
    printf '\nFLUX_VERSION=%s\n' "$new_ver" >>"$env_file"
  fi
}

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
upsert_flux_version /etc/dx-3fv/panel.env "$version"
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
