# DX-3FV 技能树与源码导航（架构速查版）

> 完整 24 节无上下文工程技能树（含角色体系、Agent 双模式、端口策略、测速、排障与二开工作流）请主阅：[docs/development/SKILL-TREE.md](../development/SKILL-TREE.md)。本文保留核心调用链速查摘要。

## Panel 启动与 API

- 入口：`go-backend/cmd/paneld/main.go`（加载配置、打开 SQLite WAL / PostgreSQL、执行 `repo.Migrate`、`ws.NewServer`、`handler.New`、注册后台调度任务与 HTTP 服务）。
- 路由注册：`go-backend/internal/http/handler/handler.go`；认证头使用裸 JWT（不加 `Bearer `）；统一返回 `{code, msg, data, ts}`。
- 角色与隔离：`repo/repository_node_role.go`（`NormalizeNodeRole`、`IsLandingNodeRole`、`CheckNodeRoleChangeConflicts`、`CheckNodeDeleteBlocked`）与 `handler/node_role_guard.go`（`validateNodeRoleForSlot`、`validateTunnelNodeRoles`）。

## Forward、Tunnel 与 Multiport / IX

- 单端口与共享隧道：`handler/mutations.go`（`forwardCreate`/`forwardUpdate`/`tunnelCreate`/`tunnelUpdate`，含 `DX3FV-0286` 元数据快速路径只读 `resolveTunnelRelayAuth` 守卫）与 `handler/forward_lifecycle.go`。
- 多端口与 IX 资源池：`handler/ix_routes.go`（`ixRouteCreate`/`ixRouteUpdate`/`reconcileIXRoute`）、`handler/ix_route_diagnosis.go`（`ixRouteDiagnose`）、`repo/repository_ix_ports.go`、`repo/repository_ix_route_migrations.go`。
- 统一入口端口与租约锁：`repo/port_range.go`（精确多段范围校验）与 `repo/repository_port_allocation.go`（`lockPortAllocationTx` 写锁内统一校验三类业务、禁止非落地空端口范围放宽 `DX3FV-0283` 与范围收窄冲突检查）。

## Agent 双模式与 GOST

- Panel 侧 `internal/ws/server.go:Server` 管理节点会话、升级前 `mode_mismatch` 预检限频（`DX3FV-0282`）与 `IsLandingNodeCommandAllowed` 命令白名单。
- Agent 侧单二进制支持双模式（`go-gost/config.go:ResolveEffectiveAgentMode` + `.agent-mode` 防误降级）：
  - `normal` 模式：`go-gost/program.go` 初始化完整 GOST v3 运行时、`socket/websocket_reporter.go`（写串行队列 + 读并发池）与 `service/global_traffic_manager.go`（`0600` 持久化 `traffic_outbox` + Panel `flow_upload_receipt` 幂等入账）。
  - `landing` 模式：`go-gost/main.go` 跳过转发运行时初始化，直接运行 `StartLandingWebSocketReporter`（15 秒轻量实时指标、不枚举连接、空闲零转发监听、`IsLandingAgentCommandAllowed` 本地拒绝转发指令）。

## 测速中心、前端与原生发布

- 测速中心：`handler/speedtest.go`（`selectSpeedtestDirection` 支持 6 类自有主机组合、按需临时监听、单主机互斥、节点离线自动中止）与 `vite-frontend/src/components/speedtest/SpeedtestCenter.tsx`。
- 前端入口：`vite-frontend/src/App.tsx`、主机管理 `src/pages/node.tsx`（`1280×720`/`1366×768` 零横向滚动响应式表格）与三类业务页 `single-forward.tsx`、`forward.tsx`、`multiport.tsx`。
- 原生发布与运维：`scripts/build-native-release.sh`、`scripts/install.sh`、`scripts/agent-install.sh`（防 `normal -> landing` 覆盖）、`release/native/upgrade-native.sh`、`release/native/rollback-native.sh`。
