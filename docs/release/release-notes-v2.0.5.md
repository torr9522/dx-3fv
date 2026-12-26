# DX-3FV v2.0.5 Release Notes

- **发布类型**：Official Release（正式稳定版，非 RC / Pre-release）
- **版本递进**：`v2.0.4` -> `v2.0.5`
- **数据库 Schema**：`21`（`round14b-speedtest-only`，与 `v2.0.0`–`v2.0.4` 完全一致，**无需数据库迁移**）
- **Agent 与 GOST 核心**：`go-gost/` 功能源码 **0 行改动**，GOST 核心未变更；**生产环境所有既有 `v2.0.1` / `v2.0.2` / `v2.0.3` / `v2.0.4` Agent 均保持原样运行，无需升级或重启**（正式发行包中 `dx-3fv-agent` 仅重新注入了 `-X main.version=v2.0.5` 构建元数据）。

---

## 一、本次修复的实际问题

1. **修复广州公网前置全端口池误判导致测速端口无法保存 (`DX3FV-R26-02`)**
   - 前置入口节点同时挂有多端口 `full` 端口池时，不再被孤儿 NAT 检测误判为受限 NAT 主机，测速专用端口可正常保存、修改与持久化，同时严格保留广州入口业务端口 `> 10000` 的端口范围校验。
2. **修复删除最后一个 NAT 端口池后节点误退化为公网 IX 及三层纵深防护 (`DX3FV-R26-01`, `DX3FV-R27B-01`, `DX3FV-R27B-02`)**
   - 采用零 Schema 变更的持久化 NAT 身份记录（`vite_config["ix_nat_managed_node_ids"]`），删除最后一个 NAT 池后仍保持 NAT 端口保护（拒绝未登记端口），同时消除删除主机时的外键/关联死锁。
   - 将 `ix_nat_managed_node_ids` 纳入 `systemManagedConfigKeys` 防止系统设置保存误清空；使用 SQLite 写优先事务序列化根治并发读改写丢更新；JSON 损坏时严格 fail-closed；`CreateNode` / `DeleteNode` 自动清理对应节点标记。
   - 如确需将历史 NAT IX 恢复为普通公网 IX，可通过编辑主机切换角色（`ix -> entry -> ix`）或删除重建主机完成。
3. **修复 Agent 重连时的重复下发与旧快照覆盖在线编辑 (`DX3FV-R26-CI-01`)**
   - 引入单向生命周期锁（`TunnelLock -> ForwardLock`，独立 `IXRouteLock`，引用计数自动回收 0 泄漏），将重连恢复与用户在线编辑/暂停/删除串行化隔离，消除重连重复 `UpdateService`、旧重试快照覆盖最新落地地址、以及已暂停/已删除业务复活等并发竞态；补齐 `retryFailedRedeploys` 空指针防护。
4. **修复纯 TCP 业务重连与恢复时的历史 UDP 残留监听 (`DX3FV-R27-01`, `DX3FV-R27B-03`)**
   - 修复 `ListForwardsByTunnelTx` 与 `ListActiveForwardsByNode` 遗漏 `Protocol` 与 `PageGroupID` 字段的问题，纯 TCP 业务重连不再意外开启 UDP 监听。
   - 抽离按精确服务名（`<forwardID>_<userID>_<userTunnelID>_{udp,tcp}`）归属校验的 `cleanupObsoleteForwardProtocolServices`，覆盖活跃重连、暂停态重连与用户点击恢复三条路径，安全自愈历史残留 UDP 监听且绝不误伤合规 UDP 或其他实例服务。
5. **完善极简 Debian 12 安装前置说明与发布文档一致性校验 (`DX3FV-R26-DOC-01`)**
   - 在一键安装说明中明确极简系统预装 `curl` 前置步骤，新增 `scripts/check-release-docs.sh` 校验脚本与安装说明版本号一致性。

---

## 二、升级、兼容与已知说明

- **数据库迁移**：不需要（Schema 保持 `21`）。
- **生产 Agent 升级**：不需要（兼容既有 `v2.0.1` / `v2.0.2` / `v2.0.3` / `v2.0.4` normal 及 landing Agent）。
- **现有业务配置**：无需任何调整，入口端口、落地目标、协议、分组、隧道与租约 100% 保留。
- **保留数据升级（从 `v2.0.1`–`v2.0.4` 升级至 `v2.0.5`）**：
  ```bash
  tar -xzf dx-3fv-v2.0.5.tar.gz
  cd dx-3fv-v2.0.5
  sha256sum -c SHA256SUMS
  sudo ./scripts/upgrade-native.sh "$PWD"
  ```
- **全新安装（Debian 12 x86_64）**：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh)
  ```
- **测试范围说明**：已完成 Go 全包单测、`-race` 并发检测、合约测试、GOST 测试、前端 TypeScript/构建检查、真实 Chromium 三类业务操作与保存中断/双窗口竞态验收、AEAD/SS2022 真实数据面验证、公开制品全新安装与 `v2.0.4 <-> v2.0.5` 升降级回退验证；独立 24 小时动态稳定性测试与 `v2.0.4` 72 小时长期稳定性测试仍在后台持续运行观察中。
