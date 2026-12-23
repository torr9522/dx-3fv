# DX-3FV v2.0.2 发布说明

- **版本类型**：Official Stable Release（`Latest`，非 Prerelease）
- **发布日期**：2026-12-23
- **数据库 Schema**：`21`（`flavor=round14b-speedtest-only`，较 `v2.0.1` 无变更）
- **Agent / GOST 变更**：无（`git diff v2.0.1..v2.0.2 -- go-gost/` 为空；实测 `Panel v2.0.2 + Agent v2.0.1` 完全兼容）

## 核心变更

1. **统一三类转发业务入口端口策略 (`DX3FV-0278`)**
   - 每台入口主机配置的 `node.Port` 允许端口范围现在作为单端口、共享隧道、多端口（含 `full` 入口端口池）的统一权威边界，覆盖手工输入、自动分配、在线编辑迁移临时租约及运行时冲突重试。
   - 彻底修复多端口 `full` 池绕过 `node.Port`、不连续范围空洞端口绕过以及逐端口查库隐患。
   - 新增主机端口范围收窄原子冲突保护（拒绝把存量活跃/暂停业务或测速端口排除在新范围之外，并给出清晰中文冲突列表）。
   - 前端三类业务弹窗动态展示当前选中主机的实际允许端口范围，不再写死 `10000-65535`。
   - 不影响落地低端口（如 `80`/`443`）、IX NAT 中间端口及其他主机自身配置。
2. **原生升级与回退脚本停服前加固 (`DX3FV-0279`)**
   - `upgrade-native.sh` 在停服前增加关键包结构检查、`MANIFEST` 架构匹配校验与磁盘可用空间预检，并安全维护 `FLUX_VERSION`。
3. **公开仓库开发历史与无上下文二开知识库补齐**
   - 新增 [docs/development/START-HERE.md](../development/START-HERE.md)、[docs/history/pitfalls-and-decisions.md](../history/pitfalls-and-decisions.md)、[docs/issues/DX3FV-0230-to-0279-ledger.md](../issues/DX3FV-0230-to-0279-ledger.md) 并全面更新总知识库、时间线、Schema 0–21 演进表与 `AGENTS.md`。

## 从 `v2.0.1` 保留数据升级

```bash
tar -xzf dx-3fv-v2.0.2.tar.gz
cd dx-3fv-v2.0.2
sha256sum -c SHA256SUMS
sudo ./scripts/upgrade-native.sh "$PWD"
```

因 `go-gost/` 无改动且已实测验证 `Panel v2.0.2 + Agent v2.0.1` 全链路兼容，升级 Panel 期间转发数据面可保持零中断，无需重启或重装现有 `v2.0.1` Agent。

## 校验方式

每个正式发布资产均提供配套 `.sha256` 文件及包内 `SHA256SUMS`，安装与升级前请务必完成校验。
