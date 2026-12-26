# 原生保留数据升级与回退手册

> 当前正式基线为 `v2.0.4`（下文中的 `v2.0.1` / `v2.0.2 -> v2.0.3` 均为保留的历史版本示例）。

DX-3FV 常规维护版本（如 `v2.0.2 -> v2.0.3`）优先采用**保留数据原子升级**，无需重新安装面板、无需重建节点、无需重新录入业务、无需修改客户端订阅。

> 设置页的“检查更新”仅在管理员手动点击时查询 `https://github.com/torr9522/dx-3fv`，不会自动下载或静默变更线上服务。

## 一、升级前准备

1. 从唯一官方仓库 `https://github.com/torr9522/dx-3fv/releases` 下载对应正式包 `dx-3fv-vX.Y.Z.tar.gz` 与 `.sha256` 校验文件。
2. 校验压缩包完整性：
   ```bash
   sha256sum -c dx-3fv-vX.Y.Z.tar.gz.sha256
   ```
3. 记录当前运行基线：
   ```bash
   readlink -f /opt/dx-3fv/current
   systemctl status dx-3fv-panel.service --no-pager -l
   sqlite3 /var/lib/dx-3fv/dx-3fv.db "PRAGMA integrity_check; PRAGMA foreign_key_check;"
   ```
4. 额外保存一份离机一致性备份（数据库 + `/etc/dx-3fv/panel.env` + `/etc/caddy/conf.d/dx-3fv.caddy`）；禁止泄露凭据内容。
5. 检查本次更新是否修改了 `go-gost/`：
   - 若 `go-gost/` 未修改且已验证新版 Panel 兼容旧版 Agent（例如 `Panel v2.0.3 + Agent v2.0.1 / v2.0.2`），**生产环境优先仅升级 Panel**，保持现有 Agent 与转发业务零中断运行。

## 二、执行 Panel 保留数据升级

```bash
tar -xzf dx-3fv-vX.Y.Z.tar.gz
cd dx-3fv-vX.Y.Z
sha256sum -c SHA256SUMS
sudo ./scripts/upgrade-native.sh "$PWD"
```

`upgrade-native.sh` 执行流程（含 `DX3FV-0279` 停服前预检加固）：
1. **停服前零中断预检**：检查关键文件结构、`MANIFEST` 架构与 `uname -m` 匹配、`SHA256SUMS` 全量校验、目标版本目录未重复、`/opt/dx-3fv` 与 `/var/lib/dx-3fv` 磁盘空间充足（默认 ≥ `128MB + 2×DB`）。任何预检失败立即中止，**Panel 不停服**。
2. **原子切换**：备份 `/etc/dx-3fv/panel.env` -> 停止 `dx-3fv-panel.service` -> 执行 SQLite `.backup`（`0600 dx-3fv:dx-3fv`）-> 拷贝新版本目录 -> 安全写入 `FLUX_VERSION` -> 原子切换 `/opt/dx-3fv/current` -> 启动服务并等待 `health-check.sh` 通过。
3. **故障自动回滚**：若启动或健康检查失败，脚本自动切回旧 symlink、恢复升级前 DB 与 `panel.env`、移除失败目录并拉起旧 Panel。
4. **全程不动共享站点**：脚本不会修改 `/etc/caddy/`，同机其他网站零影响。

## 三、手工回退到上一版本

```bash
# 回退到 /var/lib/dx-3fv/previous-release（同 Schema 仅回退程序）
sudo /opt/dx-3fv/current/scripts/rollback-native.sh

# 如跨 Schema 升级需同时恢复升级前数据库备份：
sudo /opt/dx-3fv/current/scripts/rollback-native.sh /opt/dx-3fv/releases/dx-3fv-v2.0.1 /var/lib/dx-3fv/backups/<UTC_TS>/dx-3fv.db
```

> **从 `v2.0.3` 回退至 `v2.0.2` 特别提示**：虽同为 Schema `21` 支持保留最新业务数据执行程序回退，但回退前必须先在面板中隔离并移除所有 `landing` 角色主机（并停止对应落地机 Agent），避免旧版面板无法识别 `landing` 角色。

## 四、Agent 在线与离线安装 / 升级

- 节点无法直连 GitHub 时，在可联网机器下载正式包后，将 `dx-3fv-vX.Y.Z.tar.gz` 与 `.sha256` 传至目标节点，执行离线安装：
  ```bash
  sudo bash scripts/agent-install.sh --package /tmp/dx-3fv-vX.Y.Z.tar.gz --sha256 /tmp/dx-3fv-vX.Y.Z.tar.gz.sha256 -a <PANEL_HOST> -s <NODE_SECRET>
  ```
- 仅在 Agent 源码确有修复且安排好变更窗口时才升级 Agent；切勿为追求版本号数字一致而无必要中断转发业务。

## 五、升级后核验清单

1. 检查实际运行版本：`readlink -f /opt/dx-3fv/current` 与管理页面仪表盘版本显示。
2. 验证原有管理员账号密码直接登录，无需重新初始化。
3. 核对所有主机在线状态、原有业务数量、入口端口、IX 端口、落地地址、启停状态（暂停业务不得自动恢复）、流量计数与测速专用端口保持不变。
4. 确认数据库 `PRAGMA integrity_check` 为 `ok` 且文件权限为 `0600 dx-3fv:dx-3fv`。
