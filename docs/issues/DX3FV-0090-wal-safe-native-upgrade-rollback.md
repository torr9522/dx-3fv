# DX3FV-0090：原生升级与回滚恢复 SQLite 时必须清理残留 WAL/SHM 并保持 0600 权限

## 根因

Panel 运行在 SQLite WAL 模式。实机观测到 `/var/lib/dx-3fv/dx-3fv.db` 主库 4KB 而
`dx-3fv.db-wal` 高达 1.7MB。原 `upgrade-native.sh` 和 `rollback-native.sh` 覆盖恢复
`dx-3fv.db` 前未清理 `dx-3fv.db-wal` / `dx-3fv.db-shm`，可能导致重启后旧主库重放错配
WAL 帧造成数据库损坏；同时恢复权限为 `0640`、`upgrade-native.sh` 失败回退未清理失败目录、
`rollback-native.sh` 缺少 `ERR` trap。

## 修复

- 在停服覆盖恢复 `dx-3fv.db` 前统一删除残留 `-wal` / `-shm`，并以 `0600` 属主 `dx-3fv:dx-3fv` 恢复。
- 升级失败自动清理未生效的 `$target` 目录，确保可重新尝试同一版本升级。
- 为 `rollback-native.sh` 补齐 `ERR` trap 与 `previous-release` 属主修正，并通过 ShellCheck 校验。
