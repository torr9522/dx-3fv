# DX-3FV 历史问题与变更索引（Issues Ledger）

本目录记录 DX-3FV 研发过程中所有可追溯的公开问题与功能变更记录。

- **早期基线与 Phase 1–10 (`DX3FV-0001` – `DX3FV-0229`)**：按独立文件归档于本目录 `DX3FV-*.md`，保留历史原貌不篡改。
- **跨代演进与 v2.0.0 – v2.0.2 完整索引 (`DX3FV-0230` – `DX3FV-0279`)**：见脱敏总账 [DX3FV-0230-to-0279-ledger.md](./DX3FV-0230-to-0279-ledger.md)（严格区分已保留、已废弃回滚与未分配跳号）。
- **`v2.0.2` 独立 Issue 文档**：
  - [DX3FV-0278-unified-entry-port-policy.md](./DX3FV-0278-unified-entry-port-policy.md) — 统一三类业务入口端口策略、批量占用查询、不连续范围精确校验与主机范围收窄保护。
  - [DX3FV-0279-native-upgrade-prestop-hardening.md](./DX3FV-0279-native-upgrade-prestop-hardening.md) — 原生升级与回退脚本停服前预检（包结构、架构、磁盘空间）与 `FLUX_VERSION` 安全写入。
- **`v2.0.3` 完整变更与缺陷总账 (`DX3FV-0280` – `DX3FV-0286`)**：
  - [DX3FV-0280-to-0286-v2.0.3-ledger.md](./DX3FV-0280-to-0286-v2.0.3-ledger.md) — 落地主机角色、单二进制 Agent 轻量模式、6 组合测速、模式防降级与安装防覆盖、空端口范围保护、`1280×720` 响应式修复与隧道元数据更新认证守卫。

- [DX3FV-R26-to-R28-v2.0.5-ledger.md](./DX3FV-R26-to-R28-v2.0.5-ledger.md)：Round 26–28 缺陷与 `v2.0.5` 工程加固总账。
