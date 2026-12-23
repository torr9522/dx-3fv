# DX3FV-0279：原生升级与回退脚本停服前预检加固

- **状态**：已修复并随 `v2.0.2` 正式发布
- **修复提交**：`75c89c1`（Tag `fix/DX3FV-0279`）
- **影响组件**：`release/native/upgrade-native.sh`、`release/native/rollback-native.sh`

## 根因与改进

审计 `release/native/upgrade-native.sh` 时发现：
1. 缺少停服前架构校验（`MANIFEST` `ARCH=` 与 `uname -m` 比对）、完整包关键文件检查与 `/opt/dx-3fv`、`/var/lib/dx-3fv` 可用磁盘空间预检（含数据库 2 倍备份余量，支持 `DX3FV_MIN_FREE_MB` 覆盖）。
2. 当 `/etc/dx-3fv/panel.env` 缺少 `FLUX_VERSION=` 行时，原 `sed -i` 会静默不写入版本号。

修复后所有校验均在 `systemctl stop dx-3fv-panel.service` **之前**执行，遇到坏包、错误架构或空间不足直接零停机中止；同时在升级与回退脚本中统一使用安全 `FLUX_VERSION=` upsert 逻辑。

## 验证结果

在隔离 Debian 12 测试环境实测 6 类失败场景（坏 SHA256、截断包、缺关键文件、错误 `arm64` 架构、模拟低磁盘空间、新进程启动失败自动回滚）及 `v2.0.1 -> dev -> v2.0.1` 手工回退全部通过。
