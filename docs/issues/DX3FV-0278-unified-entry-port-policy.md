# DX3FV-0278：统一三类转发业务入口端口策略与主机范围收窄保护

- **状态**：已修复并随 `v2.0.2` 正式发布
- **修复提交**：`4f1ccbe`（Tag `fix/DX3FV-0278`）
- **影响组件**：Panel 后端与 React 前端（**未修改 `go-gost/` 与 Schema**）

## 问题现象与根因（v2.0.1 实机复现证实）

当管理员将入口主机可用端口范围设为 `10001-65535`（禁止 `10000` 及以下）时：
1. **多端口 `full` 池完全绕过 `node.Port`**：`go-backend/internal/store/repo/repository_ix_ports.go` 中 `ixPortCandidates` 的 `full` 分支从未读取 `node.Port`，手工输入 `9999` / `10000` 可直接建单、建租约并下发至 Agent 真实监听，自动分配也可能落入 `10000` 或不连续范围空洞。
2. **不连续范围空洞绕过**：`mutations.go` 中 `validateLocalNodePort` 仅使用 `parsePortRangeMinMax` 比较最小/最大值，无法拦截如 `10001,12000-12005,20000-20002` 中间的 `16000`。
3. **循环逐端口查库隐患**：`ixPortCandidates` 在循环内逐口调用 `ixPortAlreadyOwned`（每端口 7–9 条 SQL），高占用或耗尽场景持锁时间被放大。
4. **主机端口范围收窄无保护**：`nodeUpdate` 直接覆写 `node.port`，可能将存量活跃/暂停业务或测速端口排除在新范围之外。
5. **前端写死 `10000-65535`**：单端口、隧道、多端口三个业务弹窗写死 `10000-65535` 文案，未反映所选主机的真实 `node.port`。

## 修复方案

1. 新增 `go-backend/internal/store/repo/port_range.go`：提供严格语法校验 `ValidatePortRangeSpec`、合并分段 `ParsePortRangeSegments`、精确成员判断 `IsPortInRangeSpec`、交集 `IntersectPortRangeSegments` 及原子范围收窄守卫 `CheckNodePortRangeShrinkConflictsTx`。
2. `ixPortCandidates`（`full` 池）强制读取 `node.Port` 作为权威允许范围，手工/自动/编辑迁移临时租约/运行时冲突重试全部统一受限；自动分配与 NAT 分配改用单次事务批量查询 `ixOccupiedPortSetTx`，彻底消除逐口 SQL 风暴。
3. `CheckForwardPortAvailabilityTx`、`selectForwardPortTx`、`validateLocalNodePort`、`ixRouteCreate`、`ixRouteUpdate` 统一前置拦截非法端口（拒绝时零废路由、零迁移租约残留、不断开旧 TCP 长连接），且完全不影响落地低端口（`80`/`443`）、IX NAT 中间端口与其他主机自身策略。
4. `UpdateNode` 在 `lockPortAllocationTx` 写锁内原子校验存量活跃/暂停转发、多端口、保留租约、固定隧道端口与非 IX 测速端口冲突，给出明确中文冲突清单。
5. 新增 `vite-frontend/src/utils/port-range.ts` 并在 `single-forward.tsx`、`forward.tsx`、`multiport.tsx` 动态展示当前选中主机的实际允许端口范围并提供前端早校验。

## 验证结果

- 单元测试与 `-race`：`TestDX3FV0278*`（边界矩阵 `1..65536`/负数/小数/非数字、落地 `80/443/53`、`10001-10001`/`10001-10003` 确定性耗尽、不连续范围空洞、跨主机 A/B/C 独立性、编辑失败保护、窄范围运行时冲突重试、收窄保护、12 路并发无重复租约 410ms、20 口耗尽检查 12.9ms）全部通过。
- 前端单测 `src/utils/port-range.test.ts` 与真实 Chromium 浏览器全流程（三类业务错填 `10000` 拦截 -> 改填合法端口创建单条 -> 持活 TCP 拒绝非法编辑 -> 收窄保护 -> 不连续范围空洞拦截）全部通过。
