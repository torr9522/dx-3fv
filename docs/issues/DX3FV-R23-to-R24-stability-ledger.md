# DX-3FV Round 23 -> Round 24 稳定性与端口资源治理台账 (`DX3FV-R23-01`–`09`, `DX3FV-R24-01`)

- **正式官方基线**：`v2.0.3`（正式发布目标 `v2.0.4`，基于 `v2.0.3` `3d796694c01b6e86c3da1d76fda9a3ef57db4232` 演进）
- **内部开发分支**：`fix/v2.0.4-round24-stability`
- **通过全量回归的内部构建制品**：`dev-20261224-2603461`（Commit `260346176af4f9908623da6da1cb0c83d178c47f`）
- **兼容性**：Schema `21` 未变更，`go-gost/` 零改动，完全兼容既有 `v2.0.1` normal Agent 与 `v2.0.3` landing Agent，具备仅升级 Panel 的条件。

| 编号 | 缺陷简述 | 根因 | 原子修复 Commit | 本地 Annotated Tag | 验证状态 |
|---|---|---|---|---|---|
| `DX3FV-R23-01` | 共享隧道自动分配端口越界（v2.0.3 抽样 998/1000 越界） | `pickNodePortTx` 未读取 `ix_port_resource` 有效 NAT/离散映射端口池 | `6acaf1b` | `fix/r24-dx3fv-r23-01-02-03-05-unified-port-governance` | PASS (`0/1000` 越界) |
| `DX3FV-R23-02` | 共享隧道手动填写非法/未校验/空洞端口未拦截 | `CheckTunnelNodePortAvailabilityTx` 未按真实可分配端口集合校验 | `6acaf1b` | 同上 | PASS (含 QIX 56662 空洞与 56667 唯一空闲) |
| `DX3FV-R23-03` | 共享隧道与测速专用端口互不避让、SSH 端口保护不统一 | 端口占用集合未跨资源池/隧道/多端口/测速/SSH 统一计算 | `6acaf1b` | 同上 | PASS (`56668`/`34799` 全链路拦截) |
| `DX3FV-R23-04` | `chainNodes` 缺少端口范围及可用性校验、负/溢出端口可入库 | `mutations.go` 仅校验 `outNodeId`，未对 `chainNodes` 复用统一校验与严格整数解析 | `fec4c06` | `fix/r24-dx3fv-r23-04-chain-node-port-validation` | PASS (`-5`/`65536` 与同请求重复端口均拦截) |
| `DX3FV-R23-05` | 低位 NAT 端口（如 `5000-5099`）被硬编码 `10000` 下限错误拦截 | `AutoEntryPortMin=10000` 误施加在显式 NAT 资源池节点上 | `6acaf1b` | `fix/r24-dx3fv-r23-01-02-03-05-unified-port-governance` | PASS (`5000-5099` 正常分配) |
| `DX3FV-R23-06` | 测速端口配置忽略多资源池、不支持无 NAT 公网 IX、非对称 NAT 重复分配、`liveBusyCheck` 持 SQLite 写锁阻塞 1352ms | `ConfigureNodeSpeedtestPort` 仅读首池、未做外部/内部双端占位、且在事务写锁内执行 Agent 网络探测 | `65ff80f` | `fix/r24-dx3fv-r23-06-speedtest-port-and-lock-fix` | PASS (写锁阻塞 `1352ms -> 0ms`，多池/公网/非对称全通过) |
| `DX3FV-R23-07` | 隧道弹窗未展示节点真实 NAT/离散端口池、空闲/已占用/测速/SSH 提示 | `vite-frontend/src/pages/tunnel.tsx` 未渲染 `portUsage` 真实端口摘要与前端前置提示 | `f15382d` | `fix/r24-dx3fv-r23-07-frontend-tunnel-port-hint` | PASS (Chromium 实测 QIX 精准展示 `56661、56665、56667、56668` 及空闲 `56667`) |
| `DX3FV-R23-08` | IX 节点离线时业务监控误报为前置节点离线 | `business_monitor.go` 与 `business_health.go` 故障阶段与节点名称归因逻辑默认回落到入口节点 | `247bd1d` | `fix/r24-dx3fv-r23-08-business-monitor-failure-node` | PASS (实测显示 `IX 节点离线（前海ix）` 且不误报前置) |
| `DX3FV-R23-09` | 瞬时管理链抖动后测速被 20s 心跳护栏误拒、单向控制故障阻塞 10s | WS 心跳复用 wall-clock 且测速前无按需实时 Ping 复核，WriteControl 串行受阻 | `14fb8fe` | `fix/r24-dx3fv-r23-09-heartbeat-hardening-and-preflight` | PASS (5 组 NetNS 对照选出方案 D：15s/45s + 单调时钟 + WriteControl + 3s Singleflight Preflight) |
| `DX3FV-R24-01` | 统一端口治理后 NAT 排除 SSH 端口文案变更导致既有单测断言失败 | `validateManualSpeedtestPort` 检查顺序先命中非活跃范围而非排除 SSH 原因 | `2603461` | 无独立 Tag（回归收口提交） | PASS (`go test -p 1 ./...` 全绿) |
| `DX3FV-R25-01` | 自定义非 22 SSH 端口在单端口转发与多端口分配路径未统一拦截 | `CheckForwardPortAvailabilityTx` 与 `ixPortCandidates` 未接入 `nodeSSHReservedPortsTx` | `541681b` | `fix/r25-dx3fv-r25-01-custom-ssh-port-guard` | PASS (`-race` 单元与实机验证通过) |
| `DX3FV-R25-02` | NAT 端口池异常清空但残留 `pool_id > 0` 映射行时存在回退 `node.Port` 风险 | `ResolveNodeAllocatablePortsTx` 仅检查 `len(allNATPools)`，未检查未归属映射残留 | `84f132e` / `f6d818f` | `fix/r25-dx3fv-r25-02-orphan-nat-fail-closed` | PASS (孤儿 NAT fail-closed；独立排除行与纯公网 IX 正常) |
| `DX3FV-R25-03` | 共享隧道创建在 SQLite 延迟事务中读取端口前未前置加锁 | `prepareTunnelCreateState` 未先调用 `LockPortNodesTx` | `78e2456` | `fix/r25-dx3fv-r25-03-tunnel-port-tx-lock` | PASS (5 路并发与 Chromium 双窗口抢占最后空闲口严格仅 1 胜出) |
