# DX-3FV 完整工程知识库与架构技能树（v2.0.2）

> 新接手开发者或 AI 请先阅读 [docs/development/START-HERE.md](../development/START-HERE.md) 与 [CURRENT_BASELINE.md](../../CURRENT_BASELINE.md)。

## 1. 项目定位、来源与开源许可证关系

### 1.1 项目定位
DX-3FV 是面向**个人自用（单管理员、不开放注册、不经营商业转发）**的轻量级 IPv4 流量转发管理面板与原生 Agent 体系，核心服务于“多台入口前置 + 低配置 NAT/IX 中转 + 海外落地”的长期稳定转发场景。

核心优先级（从高到低）：
1. 真实 TCP / UDP 转发业务稳定运行（不误停、不误删、不串线）。
2. Agent、GOST 与 Runtime 长期稳定、低资源占用（适配低配 IX）。
3. 数据库、端口范围、租约与实际监听严格一致。
4. 故障能够通过业务监控与手动诊断快速定位。
5. 日常在线修改落地便捷、操作直观合理。

### 1.2 上游来源与许可证义务
| 项目 | 关系 | 许可证与保留义务 |
|---|---|---|
| **Flux Panel（哆啦A梦）** | 早期上游参考理念（单入口面板模型） | 仅作架构与交互研究参考，不直接复制受限代码 |
| **FLVX (`rc16`)** | DX-3FV 直接源码底座（Panel + React UI + GOST Agent 通信骨架） | 保留上游 `LICENSE` / `LICENSE-APACHE` / `NOTICE` / `THIRD_PARTY_NOTICES.md` |
| **ForwardX** | 独立参考项目（仅借鉴主机紧凑列表、链路测速入口等交互思路，未移植 FXP 私有隧道） | 不复制其私有或协议源码 |
| **GOST v3 (`go-gost`)** | 转发数据面引擎（内嵌于 `go-gost/` 与 `go-gost/x/`） | MIT 许可证，保留 `LICENSES/GOST-MIT.txt` |

### 1.3 为什么坚持现有技术选型
- **保留 GOST**：数据面成熟稳定，原生支持 TCP/UDP 转发、非 TLS Authenticated Relay 及按服务粒度热更新，避免自研隧道协议带来不可控稳定性风险。
- **Go 原生非 Docker 部署**：单二进制 `dx-3fv-paneld` + `dx-3fv-agent` 配合 `systemd` 与 `Caddy`，对低配 NAT/IX 主机内存和磁盘极度友好，且易于与同机其他网站/Docker 服务隔离共存。
- **独立 SQLite WAL**：单管理员个人场景零外部数据库运维负担，配合 `PRAGMA journal_mode=WAL`、`0600` 权限、事务写锁（`lockPortAllocationTx`）及 `.backup` 一致性备份即可保证强一致（同时兼容 PostgreSQL）。
- **保留三类业务模型**：单端口转发（直连落地）、共享隧道转发（多业务复用同一隧道与固定 IX 端口）、多端口转发（每条业务独立入口端口 + 独立 IX NAT 映射端口），覆盖全部实际拓扑。

---

## 2. 系统总体架构与 Mermaid 流程图

> 以下示意图全部使用 RFC 5737 示例地址（`198.51.100.10`、`203.0.113.20`、`192.0.2.30`）与抽象主机名，不涉及任何真实部署地址。

### 2.1 控制面与数据面总览

```mermaid
flowchart LR
    U["管理员浏览器<br/>React 18 + Vite"] -->|HTTPS / WSS<br/>Caddy 反向代理| P["Panel 控制面<br/>dx-3fv-paneld (127.0.0.1:17365)"]
    P <--> DB[("SQLite WAL<br/>/var/lib/dx-3fv/dx-3fv.db<br/>Schema 21")]
    P <-->|WSS 控制通道 + AES 加密<br/>心跳 / 配置下发 / 探测 / 测速| A1["入口前置 Agent<br/>Entry Host (198.51.100.10)"]
    P <-->|WSS 控制通道 + AES 加密<br/>心跳 / 配置下发 / 探测 / 测速| A2["IX 中转 Agent<br/>IX NAT Host (203.0.113.20)"]

    C["用户客户端"] -->|TCP / UDP<br/>入口端口 e.g. 20001| A1
    A1 -->|直连单端口| L["海外落地目标<br/>192.0.2.30:443"]
    A1 -->|共享隧道 / 多端口独立 IX<br/>非 TLS Relay 或 TCP/UDP| A2
    A2 -->|转发至落地| L
```

### 2.2 三类业务数据流与端口策略

```mermaid
flowchart TD
    B["管理员提交业务<br/>单端口 / 隧道 / 多端口"] --> V1["Handler 入口校验<br/>协议继承 + IPv4-only + validateLocalNodePort / ValidateNodeAllowedEntryPort"]
    V1 --> TX["数据库事务 + lockPortAllocationTx 全局端口写锁"]
    TX --> P1{"业务类型"}
    P1 -->|单端口 / 共享隧道| F1["selectForwardPortTx<br/>严格交集: node.Port ∩ 自动范围(10000-65535)<br/>排除 SSH 22 / 占用 / 租约 / 测速端口"]
    P1 -->|多端口 full 入口池| F2["AllocateIXPorts -> ixPortCandidates<br/>强制读取 node.Port ∩ 池范围<br/>单次批量加载占用集合 ixOccupiedPortSetTx"]
    P1 -->|多端口 IX NAT 池| F3["AllocateIXPorts (IXPoolKindNAT)<br/>已校验 NAT 映射池内分配"]
    F1 --> D1["持久化 Forward + ForwardPort -> 下发 Agent UpdateService"]
    F2 --> D2["持久化 IXPortLease + IXRouteRuntime -> 下发 Entry/IX Agent"]
    F3 --> D2
```

### 2.3 在线修改落地、连接终止与故障回滚流程

```mermaid
sequenceDiagram
    participant UI as 浏览器
    participant P as Panel (ixRouteUpdate / forwardUpdate)
    participant DB as SQLite
    participant A as Entry / IX Agent

    UI->>P: 提交在线修改（落地 IP/端口 或 入口端口）
    P->>DB: 1. 前置校验（node.Port / 协议 / 节点在线状态）
    alt 非法端口（如 9999 / 10000 或空洞端口）
        P-->>UI: 立即拒绝（不建迁移记录、不断开旧连接、无租约残留）
    else 参数合法
        P->>DB: 2. 写入迁移计划 / 申请新端口临时租约 (ix_route_migration_entry)
        P->>A: 3. UpdateService 下发新配置（Agent 按服务粒度关闭旧活跃连接）
        alt 下发失败
            P->>A: 4. 自动回滚旧 Runtime
            P->>DB: 5. 释放临时租约，恢复旧配置与 active 状态
            P-->>UI: 返回明确中文错误（原业务不中断）
        else 下发成功
            P->>DB: 6. 提交迁移、释放旧租约、递增 businessConfigVersions
            P-->>UI: 返回成功并触发最新一代异步健康复检
        end
    end
```

### 2.4 主机活性、自动巡检与原生 TCPv4 测速调度

```mermaid
flowchart LR
    H["60s 公平轮转巡检<br/>business_health.go"] --> Y{"写操作让路<br/>activeConfigActions > 0?"}
    Y -->|是| Y1["最多让路 1.5s 且探测并发降至 ≤2"]
    Y -->|否| S["每节点共享信号量 ≤6<br/>单业务 in-flight 去重"]
    S --> ST{"节点正在测速<br/>activeSpeedtestNodeIDs?"}
    ST -->|是| SK["transient_skip<br/>不误报故障、不伪造成功时间"]
    ST -->|否| PR["下发 Agent TCP 探测<br/>校验 pre-probe generation + config version"]
    PR --> DB2[("更新 business_health<br/>与 7 天 business_fault_incident")]
```

---

## 3. 真实前端路由表（与 `vite-frontend/src/App.tsx` 严格一致）

| 路由路径 | 页面组件 / 行为 | 说明 |
|---|---|---|
| `/` | `LoginRoute` | 管理员登录页（已登录自动跳转 `/dashboard`） |
| `/dashboard` | 仪表盘 | 有效业务统计、健康摘要、24h 流量图 |
| `/hosts` | `NodePage` (`node.tsx`) | 主机管理（紧凑列表、角色筛选、测速端口、中文节点日志弹窗；`/node` 与 `/monitor` 自动重定向至此） |
| `/links` | `LinksPage` (`tunnel.tsx`) | 链路管理（共享隧道管理 + 原生双向 TCP 测速中心；`/tunnel` 自动重定向至此） |
| `/single-forward` | `SingleForwardPage` | 单端口直连转发 |
| `/forward` | `ForwardPage` | 共享隧道转发（`/forwards` 兼容入口） |
| `/multiport` | `MultiportPage` | 多端口独立 IX 转发 |
| `/ix-ports` | `IXPortsPage` | IX NAT 端口池与映射资源管理 |
| `/business-monitor` | `BusinessMonitorPage` | 业务监控总览与 7 天故障工单 |
| `/config` | `ConfigPage` | 系统设置、手动检查更新 |
| `/change-password` | 密码修改 | 管理员凭据修改 |
| `/profile` / `/user` / `/group` / `/limit` / `/panel-sharing` | 兼容/辅助页面 | 个人模式下精简隐藏入口，保留后端兼容路由 |

---

## 4. 源码修改导航（36 项功能定位表）

> “如果我要修改某项功能，应该从哪些文件开始看？”——本表全部路径与关键函数均已通过仓库源码核实。

| # | 功能模块 | 起始源码文件 | 关键函数 / 组件 | 主要数据表 | 关联测试 | 修改风险提示 |
|---|---|---|---|---|---|---|
| 1 | 面板启动 | `go-backend/cmd/paneld/main.go`, `go-backend/internal/app/app.go` | `main`, `NewApp` | `schema_version`, `vite_config` | `go-backend/tests/contract/` | 严禁跳过 Schema 版本守卫 |
| 2 | HTTP API 路由 | `go-backend/internal/http/handler/handler.go` | `Register`, `New` | 全部业务表 | `go-backend/internal/http/handler/` | 保持 `{code,msg,data,ts}` 统一响应 |
| 3 | 权限认证 | `go-backend/internal/auth/jwt.go`, `go-backend/internal/http/middleware/auth.go` | `GenerateToken`, `ValidateToken` | `user`, `passkey` | `go-backend/internal/http/middleware/` | Header 传裸 JWT，**不带 `Bearer ` 前缀** |
| 4 | WebSocket 服务 | `go-backend/internal/ws/server.go` | `ServeHTTP`, `SendCommand`, `IsNodeOnline`, `NodeLastActivityAge` | `node`, `node_liveness` | `go-backend/internal/ws/` | 保持有界单写协程与屏蔽 `*Response` 广播 |
| 5 | Agent 心跳 | `go-gost/x/socket/websocket_reporter.go`, `go-backend/internal/ws/server.go` | `reportSystemInfo`, `NodeLastActivityAge` | `node`, `node_liveness`, `node_metric` | `go-gost/x/socket/` | 勿提高心跳频率或增加高频写库 |
| 6 | 节点创建/编辑 | `go-backend/internal/http/handler/mutations.go`, `go-backend/internal/store/repo/repository_mutations.go` | `nodeCreate`, `nodeUpdate`, `CreateNode`, `UpdateNode` | `node` | `port_policy_r18_test.go` | `UpdateNode` 持端口写锁校验收窄冲突 |
| 7 | 节点角色 | `go-backend/internal/http/handler/node_role_guard.go`, `go-backend/internal/store/repo/repository_node_role.go` | `validateNodeRoleForSlot`, `NormalizeNodeRole`, `CheckNodeRoleChangeConflicts` | `node` | `go-backend/internal/store/repo/` | 角色按 `node_id` 强绑定，修改需防引用冲突 |
| 8 | 主机中文日志 | `go-backend/internal/http/handler/node_logs.go`, `go-backend/internal/store/repo/repository_node_event_log.go` | `nodeEventLogs`, `RecordNodeEvent` | `node_event_log` | `go-backend/internal/http/handler/` | 保留 7 天去重，不让历史日志标红在线主机 |
| 9 | 单端口新增 | `go-backend/internal/http/handler/mutations.go`, `go-backend/internal/store/repo/repository_mutations.go` | `forwardCreate`, `CreateDirectForwardTx` | `forward`, `forward_port`, `forward_page_group` | `forward_auto_port_policy_test.go`, `port_policy_r18_test.go` | 必须同时遵守分组协议与 `node.Port` |
| 10 | 单端口编辑 | `go-backend/internal/http/handler/mutations.go`, `go-backend/internal/http/handler/forward_lifecycle.go` | `forwardUpdate`, `ReplaceForwardPorts` | `forward`, `forward_port` | `port_policy_r18_test.go` | 纯改名不断线；非法端口须先拒不破旧连接 |
| 11 | 隧道创建/编辑 | `go-backend/internal/http/handler/mutations.go`, `go-backend/internal/http/handler/tunnel_lifecycle.go` | `tunnelCreate`, `tunnelUpdate`, `CheckTunnelNodePortAvailabilityTx` | `tunnel`, `chain_tunnel` | `go-backend/internal/http/handler/` | 禁止广州前置业务使用 TLS 协议 |
| 12 | 隧道业务分组 | `go-backend/internal/http/handler/forward_page_group.go`, `go-backend/internal/store/repo/repository_forward_page_group.go` | `forwardPageGroupCreate`, `ValidateForwardPageGroup` | `forward_page_group` | `go-backend/internal/http/handler/` | 删除空分组不得误删底层共享隧道 |
| 13 | 多端口路径 | `go-backend/internal/http/handler/ix_routes.go`, `go-backend/internal/store/repo/repository_ix_routes.go` | `ixPathCreate`, `ixPathUpdate`, `ixPathDelete` | `ix_path_profile` | `ix_routes_test.go` | 有业务时锁定协议模式 (`ErrIXPathProtocolLocked`) |
| 14 | IX Route 编排 | `go-backend/internal/http/handler/ix_routes.go`, `go-backend/internal/store/repo/repository_ix_routes.go` | `ixRouteCreate`, `ixRouteUpdate`, `reconcileIXRoute` | `ix_route`, `ix_route_runtime`, `ix_route_migration` | `ix_routes_test.go`, `port_policy_r18_test.go` | 严禁创建伪 Tunnel；软删路由必须排除巡检 |
| 15 | IX 端口池 | `go-backend/internal/http/handler/ix_ports.go`, `go-backend/internal/store/repo/repository_ix_ports_crud.go` | `ixPortPoolCreate`, `ixPortPoolUpdate`, `UpdateIXPortPoolGuarded` | `ix_port_pool`, `ix_port_resource` | `repository_ix_ports_crud_test.go` | `full` 池仍受 `node.Port` 约束；保留显式 `status=0` |
| 16 | 端口申请 | `go-backend/internal/store/repo/port_range.go`, `repository_port_allocation.go`, `repository_ix_ports.go` | `selectForwardPortTx`, `AllocateIXPorts`, `ixPortCandidates` | `node`, `forward_port`, `ix_port_lease` | `repository_port_policy_r18_test.go` | 必须在 `lockPortAllocationTx` 事务内执行，禁逐口查库 |
| 17 | 端口释放 | `go-backend/internal/store/repo/repository_ix_ports.go`, `go-backend/internal/http/handler/ix_routes.go` | `RequestIXPortLeaseRelease`, `CompleteIXPortLeaseRelease` | `ix_port_lease` | `repository_port_hardening_test.go` | 必须确认 Agent 停服后再完成释放 |
| 18 | 端口冲突 | `go-backend/internal/store/repo/repository_port_allocation.go`, `repository_ix_ports.go` | `CheckForwardPortAvailabilityTx`, `ixOccupiedPortSetTx`, `usedPortSetTx` | 全部端口/租约/观测表 | `repository_port_conflict_regression_test.go` | 覆盖 `22`、`speedtest_port`、`pending_release` 与观测占用 |
| 19 | NAT 映射 | `go-backend/internal/http/handler/ix_ports.go`, `go-backend/internal/store/repo/repository_ix_ports_crud.go` | `ixPortResourceUpsert`, `ixPortResourceDelete` | `ix_port_resource`, `ix_port_pool` | `repository_ix_ports_crud_test.go` | 保护 IX 管理 SSH 端口（`excluded=1`） |
| 20 | 服务下发 | `go-backend/internal/http/handler/control_plane.go`, `go-gost/x/socket/websocket_reporter.go` | `sendNodeCommand`, `handleUpdateService`, `handleDeleteService` | `ix_route_runtime`, `forward` | `control_plane_test.go` | 写指令优先级高于只读探测 |
| 21 | 运行状态与恢复 | `go-backend/internal/http/handler/upgrade.go`, `go-backend/internal/http/handler/jobs.go` | `reconcileNodeRuntime` | `node_liveness`, `ix_route_runtime` | `go-backend/internal/http/handler/` | 重连收敛采用退避并过滤已完成软删 |
| 22 | 流量计数 | `go-backend/internal/http/handler/flow_upload_batch.go`, `go-backend/internal/store/repo/repository_flow_receipts.go` | `flowUpload`, `ApplyFlowUploadReceipts` | `forward`, `ix_route`, `flow_upload_receipt`, `statistics_flow` | `go-backend/internal/store/repo/` | 幂等回执防重复记账；`traffic_reset_at` 防旧包回滚 |
| 23 | 流量限制 | `go-backend/internal/http/handler/business_traffic_limit.go`, `traffic_limit.go` | `parseBusinessTrafficLimitPtr`, `isBusinessTrafficExceeded` | `forward`, `ix_route` | `go-backend/internal/http/handler/` | 软限额：超额后由 Panel 触发暂停，不因 Panel 离线停服 |
| 24 | 自动暂停 | `go-backend/internal/http/handler/flow_upload_batch.go`, `ix_routes.go` | `MarkIXRouteTrafficLimitPaused` | `forward`, `ix_route` | `go-backend/internal/http/handler/` | 已暂停业务编辑元数据后不得意外自动恢复 |
| 25 | 在线修改落地 | `go-backend/internal/http/handler/mutations.go`, `ix_routes.go`, `go-gost/x/socket/websocket_reporter.go` | `forwardUpdate`, `ixRouteUpdate`, `applyIXRouteRuntimeSet` | `forward`, `ix_route`, `ix_route_migration` | `ix_routes_test.go`, `port_policy_r18_test.go` | 必须递增配置版本并终止旧服务残留 TCP 连接 |
| 26 | 健康巡检 | `go-backend/internal/http/handler/business_health.go`, `business_monitor.go` | `sharedBusinessHealthNodeSemaphore`, `checkBusinessHealthTarget`, `effectiveBusinessHealthStaleThreshold` | `business_health`, `business_fault_incident` | `business_health_test.go` | 每节点共享上限 ≤6；测速窗口 `transient_skip` |
| 27 | 自动恢复 | `go-backend/internal/http/handler/jobs.go`, `ix_routes.go`, `go-gost/x/socket/config_recovery.go` | `reconcileIXRoute`, 配置损坏隔离恢复 | `ix_route_runtime`, `ix_route_migration` | `go-gost/x/socket/` | 非普通文件（FIFO）跳过恢复避免阻塞 (`DX3FV-0271`) |
| 28 | 手动诊断 | `go-backend/internal/http/handler/manual_diagnosis.go`, `ix_route_diagnosis.go` | `ixRouteDiagnose`, `forwardDiagnose` | `ix_route_diagnosis` | `dx3fv0173_manual_diagnosis_test.go` | 不走默认第三方外网探测 (`DX3FV-0251`) |
| 29 | 自有主机测速 | `go-backend/internal/http/handler/speedtest.go`, `speedtest_port.go`, `go-gost/x/socket/` | `speedtestStart`, `ConfigureNodeSpeedtestPort`, `handleSpeedtestRun` | `node(speedtest_port)` | `speedtest_port_test.go` | 单连接 TCPv4；先回 ACK 再发流 (`DX3FV-0259`)；HTTP 409 互斥 |
| 30 | 前端公共组件 | `vite-frontend/src/components/forward-group-layout.tsx`, `src/utils/port-range.ts`, `src/shadcn-bridge/heroui/checkbox.tsx` | `ForwardGroupContainer`, `formatEntryPortHint`, `Checkbox` | 无 | `src/utils/port-range.test.ts` | 统一从 `src/shadcn-bridge/heroui/*` 导入 |
| 31 | 前端路由 | `vite-frontend/src/App.tsx`, `vite-frontend/src/layouts/` | `ProtectedRoute`, 导航配置 | 无 | `src/layouts/*.test.ts` | 保持 `/hosts`、`/links` 重定向兼容 |
| 32 | 安装脚本 | `scripts/install.sh`, `scripts/agent-install.sh`, `release/native/install-native.sh` | `main`, `configure_caddy`, `--package` 离线安装 | 无 | `bash -n` + 实机验收 | 绝不覆盖已有共享域名或整停共享 Caddy |
| 33 | 升级脚本 | `release/native/upgrade-native.sh`, `release/native/rollback-native.sh` | `upsert_flux_version`, `restore_sqlite_backup`, `restart_previous_on_error` | `/var/lib/dx-3fv/dx-3fv.db` | `bash -n` + 失败/回退演练 | 停服前强制校验结构、架构、SHA256 与磁盘空间 |
| 34 | 卸载脚本 | `release/native/uninstall-native.sh`, `scripts/install.sh` (`--uninstall`) | `run_uninstall` | 无 | `bash -n` | 仅清理 `/etc/caddy/conf.d/dx-3fv.caddy`，不卸共享 Caddy |
| 35 | GitHub Actions | `.github/workflows/native-ci.yml` | `Native CI` | 无 | GitHub Actions | 正式发版推送后必须等待 `Native CI` 全绿 |
| 36 | 正式制品构建 | `scripts/build-native-release.sh`, `scripts/build-native-dev.sh` | 构建 Panel/Agent/Frontend + `MANIFEST` + `SHA256SUMS` + SBOM | 无 | 制品校验与重下测试 | 正式发布版仅使用 `build-native-release.sh vX.Y.Z` |

---

## 5. 工具链、构建与发布硬约束

- **Go**：`1.26.11`（`go-backend/go.mod`、`go-gost/go.mod`、`go-gost/x/go.mod` 三模块一致；勿使用存在标准库缺陷的 `1.27.0–1.27.3`）。
- **Node.js / pnpm**：`Node 22.23.4`（`.node-version`），`pnpm 10.28.1`。
- **支持平台**：Debian 12 `amd64`（主验收平台，原生非 Docker）。
- **版本发布铁律**：不再发布任何 RC/Alpha/Beta/Prerelease；正式版本号严格十进位递增（`v2.0.1 -> v2.0.2 -> ... -> v2.0.9 -> v2.1.0`，禁止 `v2.0.10`）；禁止覆盖既有正式 Tag 或 Release，禁止 `force push`。

---

## 十二、v2.0.3 新增能力：落地角色与单二进制 Agent 轻量模式

1. **为什么采用单二进制双模式（方案 B）而非独立第二套 Probe 或仅 Panel 屏蔽（方案 A）**：
   - Round 19 对比验证了方案 A（原 Agent 不动，仅 Panel 屏蔽）与方案 B（单一 `dx-3fv-agent` 二进制通过 `mode=landing` 跳过转发运行时）。方案 B 既无需维护第二套二进制/安装体系，又在 Agent 进程启动早期彻底跳过 GOST 转发运行时、不枚举转发连接、空闲零监听并在本地拒绝一切转发指令，安全边界与维护成本显著优于方案 A。
2. **核心实现与防呆守卫**：
   - `go-gost/config.go:ResolveEffectiveAgentMode` 结合 `.agent-mode` 持久化标记，防止配置文件损坏时落地节点意外退回 `normal` 转发模式（`DX3FV-0282`）。
   - `scripts/agent-install.sh` 阻止已有 `normal` 转发 Agent 被误覆盖为 `landing`。
   - `go-backend/internal/ws/server.go:handleNode` 在升级 WebSocket 前预检 `mode_mismatch`（避免锁泄漏）并对事件日志按节点限频。
   - 落地节点实时指标仅存 Panel 内存缓存（15 秒采样、45 秒心跳滞后阈值），不写历史指标表、不进入自动业务巡检、不绑定转发业务；删除落地主机不影响任何既有业务落地目标。
3. **测速中心 6 组合与旧版 Agent 兼容**：
   - `handler/speedtest.go:selectSpeedtestDirection` 支持 6 种自有受管主机组合的手动 TCP 双向测速。
   - `Panel v2.0.3` 完全兼容既有 `Agent v2.0.1` / `v2.0.2`；生产仅升级 Panel 时无需升级或重启现有前置/IX Agent。

---

## 十三、v2.0.4 新增稳定能力：端口资源统一治理、故障归因修正与控制通道加固

1. **统一端口治理 (`DX3FV-R23-01`–`07`)**：
   - 新增 `go-backend/internal/store/repo/repository_port_governance.go`，统一约束共享隧道自动/手动分配、隧道编辑、`chainNodes`、多端口及测速专用端口。
   - 完整覆盖多资源池、低位 NAT 端口（如 `5000-5099`）、离散端口池（精确跳过空洞并准确命中唯一空闲端口，耗尽时清晰报错）、非对称 NAT 双端防重、无 NAT 公网 IX 以及 SSH / 测速端口全链路防冲突。
   - 彻底移除测速端口配置中持 SQLite 写锁执行 `PortProbe` 的阻塞路径（写锁阻塞由 `1352ms` 降至 `0ms`）。
   - 前端 `vite-frontend/src/pages/tunnel.tsx` 基于 `portUsage` 展示真实可用映射范围、空闲/已占用/测速/SSH 提示并做前置拦截。
2. **业务监控故障归因 (`DX3FV-R23-08`)**：
   - 修正 IX 节点离线时误显示前置节点名称的问题，精确区分「前置节点离线」「IX 节点离线」「前置与 IX 节点离线」及「主机管理连接异常，业务连通性待确认」。
3. **Panel 侧心跳加固 (`DX3FV-R23-09`)**：
   - 经 5 组隔离 NetNS 对照实验（`A v2.0.3 原版` / `B 仅端口修复` / `C 最小心跳加固` / `D 加固 + 3s 按需 Ping 复核` / `E 10s/30s`），实证淘汰更激进的 `10s/30s`（在 `22s`/`33s` 瞬断下产生额外误断线），合入方案 D（`15s/45s` + 单调时钟 + `WriteControl` + 3s 有界 Singleflight 按需 Ping 复核）。
   - 零修改 `go-gost/`、零变更 Schema `21`，在 `5× v2.0.1 normal + 7× v2.0.3 landing` 混合拓扑 2 小时稳定测试中达成 `0` 错误、`0` 重连、`0` 泄漏、`121/121` TCP 长连接存活与 `65/65` UDP 通过。
4. **Round 25 发布前加固与实机边界 (`DX3FV-R25-01`–`03`)**：
   - 补齐单端口与多端口路径的自定义 SSH 端口保护、孤儿 NAT 映射残留 fail-closed 防回退以及共享隧道创建前置 `LockPortNodesTx` 事务锁。
   - 明确非对称 NAT 支持边界：多端口支持完整非对称转发；共享隧道与测速仅支持同口 NAT 并对双端端口防重。
   - 在严格断外网隔离 NetNS 中使用真实混合版本二进制（`2× v2.0.1 normal + 3× v2.0.3 normal + 7× v2.0.3 landing`）验证全链路兼容，确认生产仅需升级 Panel、无需重启任何 Agent、Schema 保持 `21`。


---

## 十四、v2.0.5 稳定维护加固：生命周期锁、NAT 身份三层防护与纯 TCP 监听自愈

1. **前置全池测速口与 NAT 身份持久化 (`DX3FV-R26-01`, `DX3FV-R26-02`, `DX3FV-R27B-01/02`)**：
   - `repository_port_governance.go` 排除同节点合法 `full` 池，普通公网前置入口可正常配置测速专用端口。
   - `repository_nat_identity.go` 在 `vite_config["ix_nat_managed_node_ids"]` 持久化 NAT 节点 ID，受 `systemManagedConfigKeys` 保护、通过 `lockNATManagedConfigRowTx` 序列化并发写入、损坏 JSON fail-closed、`CreateNode`/`DeleteNode` 清理残留；删除最后 NAT 池后依然拒绝未登记端口。
2. **重连竞态隔离与防旧快照覆写 (`DX3FV-R26-CI-01`)**：
   - 单向 `TunnelLock -> ForwardLock` 与独立 `IXRouteLock` 串行化节点重连与在线写操作，重试强制重读最新数据库记录并补齐 `retryFailedRedeploys` 空指针防护，彻底杜绝双发 `UpdateService`、旧落地覆盖新编辑及已停删业务复活。
3. **纯 TCP 协议恢复与暂停/恢复 UDP 自愈 (`DX3FV-R27-01`, `DX3FV-R27B-03`)**：
   - `ListForwardsByTunnelTx` / `ListActiveForwardsByNode` 完整映射 `protocol` 与 `page_group_id`；`cleanupObsoleteForwardProtocolServices` 仅按精确服务名删除反向残留监听，覆盖活跃重连、暂停重连与恢复，零误伤合法 UDP 与跨实例服务。
4. **必须长期保留的技术红线**：
   - 广州入口业务端口 `> 10000`（自动分配与手工输入同步校验）；IX 端口由实际资源决定；禁止仅凭节点名称猜测 NAT/公网身份；业务/分组/真实隧道三层生命周期独立；落地角色严禁参与转发；不新增无必要后台任务、不恢复外部测速与废弃换机逻辑。
