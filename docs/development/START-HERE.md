# 未来开发者与 AI 无上下文接手指南（START-HERE）

本指南面向**完全没有历史聊天记录、无法访问原开发机私有目录**的新开发者或新 AI 会话。只要检出本公开仓库 `https://github.com/torr9522/dx-3fv`，即可按以下固定顺序独立理解系统、排查缺陷并安全完成二次开发与发布。

## 一、固定阅读顺序（按序执行）

1. [CURRENT_BASELINE.md](../../CURRENT_BASELINE.md) — 确认当前正式版本、Schema 版本、永久放弃方向与版本制度。
2. [AGENTS.md](../../AGENTS.md) — 了解仓库结构、工具链版本、编码约定与禁止事项。
3. 本文档（`docs/development/START-HERE.md`） — 掌握无上下文接手纪律与三个实操范例。
4. [docs/development/SKILL-TREE.md](./SKILL-TREE.md)（24 节完整工程技能树）
5. [docs/dx-3fv/KNOWLEDGE-BASE.md](../dx-3fv/KNOWLEDGE-BASE.md) — 阅读总架构、Mermaid 数据流、36 项源码修改导航与真实前端路由表。
5. [docs/history/development-timeline.md](../history/development-timeline.md) 与 [CHANGELOG.md](../../CHANGELOG.md) — 理解从 FLVX 基线、`v1.0.12` 到 `v2.0.0` / `v2.0.1` / `v2.0.2` 的完整演进脉络。
6. [docs/database/migrations.md](../database/migrations.md) — 核对 Schema 0–21 演进、两版历史 Schema 21 差异及全部核心状态字段语义。
7. [docs/history/pitfalls-and-decisions.md](../history/pitfalls-and-decisions.md) — 避开已踩过的 30 个真实工程坑，遵守已冻结产品决策。
8. [docs/issues/README.md](../issues/README.md) 与 [docs/issues/DX3FV-0230-to-0279-ledger.md](../issues/DX3FV-0230-to-0279-ledger.md) — 查明历史问题编号、保留/废弃边界与最新修复。
9. 目标任务相关的后端/前端/Agent 源码与对应 `*_test.go` / `*.test.ts`。
10. [docs/development/testing.md](./testing.md) — 确认单元测试、`-race`、契约测试与前端构建命令。
11. [docs/upgrade/native.md](../upgrade/native.md) 与 [docs/release/release-process.md](../release/release-process.md) — 遵守正式发版与保留数据升级规范。

## 二、不可违背的接手纪律

- **不依赖历史聊天摘要**：任何架构假设、路由名、字段名、版本号必须直接从当前检出的源码和 Git Tag 核实。
- **不依赖原开发机私有路径**：公开文档与脚本必须完全自洽，不假设任何私有目录或本地缓存存在。
- **不假定历史报告仍代表当前代码**：旧 Issue 与旧 Release Notes 是当时时间点的真实证据，不可篡改历史，也不可替代当前源码实测。
- **先核实实际状态**：开工前先执行 `git status`、`git rev-parse HEAD`、`git describe --tags --always` 与 `go version` / `node -v`。
- **先复现再修复**：先用单元测试或隔离环境复现真实缺陷，确认根因后再做最小改动。
- **严禁直接在生产环境开发或试错**：所有改动必须在本地与隔离测试环境完成构建、升级、回归与浏览器验证后才能进入生产维护窗口。
- **不把 API 成功等同于真实浏览器成功**：前端弹窗、表单验证、动态提示与状态刷新必须使用真实浏览器验证。
- **不把端口监听成功等同于业务实际可用**：转发业务必须验证真实 TCP/UDP 数据面回显或连通性。
- **不把单次成功等同于长期稳定**：涉及并发锁、租约、探测、重连的改动必须通过 `go test -race` 与连续切换/恢复检查。
- **严禁恢复已永久放弃的方向**：不得重新引入服务器永久接管/自动换机（含 `node_takeover_task`）、第三方外部测速、UDP 测速、广州业务转发 TLS 或新增商业化多用户复杂功能。
- **严禁将无关修改混入同一提交**：代码修复、升级脚本加固、文档重建与版本发布各自使用清晰原子提交。

## 三、三个完整接手实操示例

### 示例一：需要修改主机入口端口分配策略

1. **先读哪些源码**：
   - 共享范围解析与收窄保护：`go-backend/internal/store/repo/port_range.go`（`ValidatePortRangeSpec`、`ParsePortRangeSegments`、`IsPortInRangeSpec`、`IntersectPortRangeSegments`、`CheckNodePortRangeShrinkConflictsTx`）
   - 普通转发端口分配与可用性校验：`go-backend/internal/store/repo/repository_port_allocation.go`（`CheckForwardPortAvailabilityTx`、`selectForwardPortTx`、`CheckTunnelNodePortAvailabilityTx`）
   - 多端口 `full` / `nat` 池分配与批量占用查询：`go-backend/internal/store/repo/repository_ix_ports.go`（`AllocateIXPorts`、`ixPortCandidates`、`ixOccupiedPortSetTx`）
   - HTTP 入口前置校验：`go-backend/internal/http/handler/mutations.go`（`validateLocalNodePort`、`nodeCreate`、`nodeUpdate`、`forwardCreate`、`forwardUpdate`）与 `go-backend/internal/http/handler/ix_routes.go`（`ixRouteCreate`、`ixRouteUpdate`、`prepareIXRouteEditLane`）
   - 测速专用端口：`go-backend/internal/store/repo/repository_round14b_schema.go`（`ConfigureNodeSpeedtestPort`）
   - 前端动态提示与早校验：`vite-frontend/src/utils/port-range.ts`、`vite-frontend/src/pages/single-forward.tsx`、`vite-frontend/src/pages/forward.tsx`、`vite-frontend/src/pages/multiport.tsx`
2. **必须注意哪些资源依赖**：
   - 三类业务入口共享同一套 `lockPortAllocationTx` 写锁，修改端口范围（`UpdateNode`）同样持有该锁以杜绝并发竞态。
   - 必须同时避让 SSH 保留端口 `22`、单端口/隧道 `forward_port`、固定隧道端口 `chain_tunnel`、多端口租约 `ix_port_lease`（含 `active`/`releasing`/`pending_release`）、排除资源 `ix_port_resource(excluded=1)`、系统监听观测 `ix_port_observation` 与节点 `speedtest_port`。
   - 禁止将某一台入口主机的范围硬编码到源码；不得影响落地低端口（如 `80`/`443`）与 IX 节点 NAT 中间端口。
3. **执行哪些验证**：
   ```bash
   (cd go-backend && CGO_ENABLED=1 go test -race -v -run TestDX3FV0278 ./internal/store/repo/... ./internal/http/handler/...)
   (cd go-backend && CGO_ENABLED=1 go test -p 1 ./...)
   (cd vite-frontend && node --experimental-strip-types --test src/utils/port-range.test.ts && pnpm run build)
   ```

### 示例二：排查“在线修改落地后旧连接仍走到旧目标”

1. **排查顺序与源码位置**：
   - 单端口 / 隧道转发更新路径：`go-backend/internal/http/handler/mutations.go`（`forwardUpdate`）与 `go-backend/internal/http/handler/forward_lifecycle.go`（检查是否仅改名跳过下发，以及目标变更后是否下发服务更新）。
   - 多端口转发迁移路径：`go-backend/internal/http/handler/ix_routes.go`（`ixRouteUpdate`、`applyIXRouteRuntimeSet`、`rollbackIXRouteEdit`）与 `go-backend/internal/store/repo/repository_ix_route_migrations.go`。
   - Agent 侧连接终止：`go-gost/x/socket/websocket_reporter.go`（`UpdateService` / `PauseService` / `DeleteService` 对按服务维度追踪的活跃连接执行关闭，对应历史修复 `DX3FV-0227`）。
   - 业务监控防旧探测结果覆盖：`go-backend/internal/http/handler/business_health.go`（`onBusinessLifecycleChange`、`businessConfigVersions`、`businessTargetSignature`，对应 `DX3FV-0263`）。
2. **排查验证手段**：
   - 检查单条业务修改时目标地址是否真正变更（纯改名不应断线，对应 `DX3FV-0209`）。
   - 确认修改失败时是否未破坏旧 Runtime、未残留 `ix_route_migration_entry` 临时租约。
   - 在隔离测试机保持真实 TCP 长连接并切换落地 `A -> B`，确认旧连接收敛且新请求命中目标 `B`，同时同组兄弟业务不受影响。

### 示例三：排查“主机在线但显示运行异常”

1. **先区分三类完全不同的状态**：
   - **WebSocket 连接在线状态**：`node.status` 与 `go-backend/internal/ws/server.go`（`IsNodeOnline`、`NodeLastActivityAge`）。
   - **当前 Runtime 同步健康**：`node_liveness` 表与 `go-backend/internal/http/handler/upgrade.go`（运行时下发与重连收敛结果；注意 `DX3FV-0256` 曾因孤儿 `ix_route_runtime` 引发循环失败）。
   - **7 天历史事件日志**：`node_event_log` 表与 `go-backend/internal/http/handler/node_logs.go`（历史 WS 1006 断连日志仅作审计记录，不应让当前健康的主机持续标红）。
2. **检查后台命令与并发限流**：
   - 查看 `go-backend/internal/http/handler/business_health.go` 的每节点共享信号量（上限 ≤ 6）与写操作优先让路（`activeConfigActions` / `beginConfigAction`）。
   - 查看 `go-gost/x/socket/websocket_reporter.go` 的只读命令并发池（`maxConcurrentReadCommands=16`）与配置写期间 `TcpPing` 节流（`mutationPending` 期间 ≤ 4，对应 `DX3FV-0264`）。
   - 查看 `/hosts` 节点的中文事件日志弹窗与 `dx-3fv-panel.service` / `dx-3fv-agent.service` 最近 `journalctl` 错误日志，确认是否存在未清理的孤儿监听、端口冲突或网络抖动。

### 示例四：修改 Agent 轻量落地模式或自有主机测速方向

1. **先确认双模式与角色隔离入口**：
   - Agent 模式解析与防降级守卫：`go-gost/config.go`（`NormalizeAgentMode`、`ResolveEffectiveAgentMode`）与 `go-gost/main.go`（启动早期跳过 GOST 转发运行时初始化）。
   - Agent 轻量上报与本地白名单：`go-gost/x/socket/websocket_reporter.go`（`StartLandingWebSocketReporter`、`IsLandingAgentCommandAllowed`）。
   - Panel 侧模式冲突预检与命令白名单：`go-backend/internal/ws/server.go`（`handleNode` 升级前 `mode_mismatch` 预检限频、`IsLandingNodeCommandAllowed`）。
   - 测速方向选择与互斥释放：`go-backend/internal/http/handler/speedtest.go`（`selectSpeedtestDirection`、`speedtestStart`、`abortSpeedtestTask`、`handleSpeedtestNodeOffline`）。
   - 前端心跳滞后阈值：`vite-frontend/src/pages/node/display.ts`（修改采样周期时必须同步调整 45 秒滞后判定阈值）。
2. **必须通过的验证**：
   - 运行 `(cd go-gost && GOTOOLCHAIN=go1.26.11 go test -race ./...)`、`(cd go-gost/x && GOTOOLCHAIN=go1.26.11 go test -race ./socket/...)`、`(cd go-backend && GOTOOLCHAIN=go1.26.11 go test -race ./internal/ws/... ./internal/http/handler/ -run 'Test.*Landing|Test.*Speedtest')`。
   - 验证损坏配置文件时落地模式不会静默回退到 `normal`，验证测速结束后监听端口立即释放且不写入业务流量计数。
