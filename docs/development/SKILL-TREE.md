# DX-3FV 工程技能树与源码导航（v2.0.3）

> 本文档面向没有任何历史聊天上下文的开发者与 AI 助手，按 24 个主题完整列出 DX-3FV 的架构边界、真实源码路径、关键函数、排障路径与二次开发红线。所有示例地址均使用 RFC 5737 文档网段与 `example.com`。

## 一、项目定位

- **目标场景**：个人自用的 IPv4 流量转发管理面板与原生 Agent 体系（单管理员、不开放注册、不经营商业套餐），重点保障长期运行的转发稳定性、运行中热改落地地址不断流与低配置中转/落地机轻量资源占用。
- **技术栈**：Go `1.26.11`（`go-backend` + `go-gost` + `go-gost/x`）、SQLite WAL（兼容 PostgreSQL）、React + Vite + Tailwind v4（Node `22.23.4` / `pnpm 10.28.1`）、Caddy 反向代理、Debian 12 `amd64` 原生 `systemd`。

## 二、版本与正式发布制度

- 自 `v2.0.0` 起永久取消新的公开 RC / Beta / Alpha / Preview / GitHub Prerelease，仅发布正式 Official Release。
- 版本号严格十进位递增：`v2.0.0 -> v2.0.1 -> v2.0.2 -> v2.0.3 -> ... -> v2.0.9 -> v2.1.0`（禁止 `v2.0.10`）。
- 禁止覆盖已发布 Tag 或 Release、禁止 `force push`、禁止推送私有实验分支或未脱敏数据。纯文档改动可独立提交，无需发版。

## 三、项目源码血缘和维护原则

- 控制面与前端由早期转发面板底座演进，数据面基于定制 GOST v3（`go-gost/` 与独立子模块 `go-gost/x/`）。
- 维护原则：**最小改动、先核源码再实测、不重复造轮子、单二进制统一制品、保护既有稳定业务优先于新增功能**。

## 四、整体架构

```text
[管理员浏览器 (React/Vite)]
        │ HTTPS / WSS (Caddy -> 127.0.0.1:6365)
        ▼
[dx-3fv-paneld (Go + SQLite WAL Schema 21)]
   ├─ 控制通道 WSS (/system-info) ──► Entry Agent (mode=normal, GOST v3 转发)
   ├─ 控制通道 WSS (/system-info) ──► IX Agent    (mode=normal, GOST v3 中转)
   └─ 控制通道 WSS (/system-info) ──► Landing Agent (mode=landing, 轻量指标 + 按需 TCP 测速)
```

## 五、源码目录地图

| 路径 | 职责 |
|---|---|
| `go-backend/cmd/paneld/main.go` | Panel 进程入口、配置加载、数据库迁移、定时任务与 HTTP/WS 启动 |
| `go-backend/internal/http/handler/` | HTTP API 处理器、业务生命周期、端口策略、测速调度、健康监控与升级 |
| `go-backend/internal/store/repo/` | GORM Repository、Schema 迁移、端口锁/租约事务、角色与流量回执 |
| `go-backend/internal/ws/server.go` | 节点与管理员 WebSocket 会话管理、命令派发、模式冲突预检与实时广播 |
| `go-gost/main.go`, `config.go`, `program.go` | Agent 启动入口、运行模式解析（`normal`/`landing`）与 GOST 运行时管理 |
| `go-gost/x/socket/websocket_reporter.go` | Agent 侧 WS 通信、命令路由、本地白名单、指标采样与服务热更新 |
| `go-gost/x/service/global_traffic_manager.go` | 数据面流量汇总与 `0600` 持久化 `traffic_outbox` |
| `vite-frontend/src/App.tsx`, `src/pages/` | 前端路由与 9 个核心页面（含主机管理、测速中心与三类转发页） |
| `scripts/` & `release/native/` | 一键安装脚本、离线 Agent 安装脚本、原生构建/升级/回退/卸载脚本 |

## 六、功能模块职责

- **主机管理 (`/hosts`)**：`vite-frontend/src/pages/node.tsx` + `handler/handler.go` + `repo/repository_node_role.go`，负责节点注册、角色划分、实时指标、中文日志、测速端口与安装命令生成。
- **单端口转发 (`/single-forward`)**：直连入口 -> 落地，不经 IX。
- **共享真实隧道 (`/forward`)**：入口 -> 共享 IX 固定中转端口（`tunnel` / `chain_tunnel`）-> 落地。
- **多端口转发 (`/multiport`)**：入口 `full` 端口池 + IX 独立 `nat` 端口映射租约（`ix_route` / `ix_port_lease`）。
- **链路管理 (`/links`) & 测速中心 (`/speedtest`)**：展示真实路径与受管主机双向 TCP 测速。
- **业务监控 (`/monitor`) & IX 端口 (`/ix-ports`)**：聚合业务实时健康与 IX NAT 映射资源池。

## 七、关键模块调用链

- **新增/编辑转发**：前端表单 -> `POST /api/v1/forward/create|update` -> `handler/mutations.go` -> `repo/repository_port_allocation.go`（`lockPortAllocationTx`）-> `ws/server.go:SendCommand` -> Agent `websocket_reporter.go:dispatchCommand` -> `socket/service.go` 更新 GOST Registry。
- **新增主机角色须检查**：`repo/repository_node_role.go` -> `handler/node_role_guard.go` -> `handler/handler.go` -> `handler/business_health.go` -> `handler/upgrade.go` -> `ws/server.go` -> `handler/speedtest.go` -> `vite-frontend/src/pages/node.tsx` 与三类转发页。

## 八、主机身份与角色体系

- 支持三类角色：`entry`（前置）、`ix`（IX 中转）、`landing`（落地），核心函数：`repo/repository_node_role.go` 的 `NormalizeNodeRole`、`IsLandingNodeRole`、`CheckNodeRoleChangeConflicts`、`CheckNodeDeleteBlocked`。
- `handler/node_role_guard.go:validateNodeRoleForSlot` 与 `validateTunnelNodeRoles` 强制阻止 `landing` 主机进入任何单端口、隧道、多端口或 IX 资源槽位；删除落地主机不影响既有转发目标地址。

## 九、Agent 正常及轻量运行模式

- 复用同一个 `dx-3fv-agent` 二进制与统一发行包，通过 `go-gost/config.go:NormalizeAgentMode` 与 `ResolveEffectiveAgentMode` 决定运行模式：
  - `normal`（默认）：完整 GOST v3 转发运行时、转发连接追踪、流量 outbox 与配置下发。
  - `landing`（轻量）：`go-gost/main.go` 与 `program.go` 在启动早期跳过 GOST 转发运行时初始化，直接调用 `go-gost/x/socket/websocket_reporter.go:StartLandingWebSocketReporter`；每 15 秒上报一次实时资源指标（首帧立即上报）、不枚举转发连接、空闲零转发监听、本地白名单 `IsLandingAgentCommandAllowed` 拒绝所有转发/隧道/IX 配置命令。
- **防误降级与防覆盖**：`.agent-mode` 持久化守卫防止配置文件损坏导致落地节点意外退回 `normal`；`scripts/agent-install.sh` 阻止已有 `normal` 节点被误覆盖安装为 `landing`；`ws/server.go:handleNode` 在升级连接前预检 `mode_mismatch` 并按节点限频记录事件日志。

## 十、单端口转发

- 入口源码：`handler/mutations.go`（`forwardCreate`/`forwardUpdate`）、`handler/forward_lifecycle.go`、`vite-frontend/src/pages/single-forward.tsx`。
- 遵守个人模式单业务单落地限制（`handler/single_landing_policy.go:validatePersonalSingleLanding`）与分组协议继承锁定。

## 十一、真实共享隧道

- 入口源码：`handler/mutations.go`（`tunnelCreate`/`tunnelUpdate`）、`vite-frontend/src/pages/tunnel.tsx`、`vite-frontend/src/pages/forward.tsx`。
- 隧道与页面分组生命周期解耦（删除空分组不删除隧道）；`tunnelUpdate` 仅改元数据快速路径前执行只读 `resolveTunnelRelayAuth(nil, runtimeState, false)` 守卫（`DX3FV-0286`），确保中继认证完整。

## 十二、多端口和 IX 资源池

- 入口源码：`handler/ix_routes.go`、`handler/ix_route_diagnosis.go`、`repo/repository_ix_ports.go`、`repo/repository_ix_route_migrations.go`、`vite-frontend/src/pages/multiport.tsx`、`vite-frontend/src/pages/ix-ports.tsx`。
- 期望态 `ix_route.desired_state` 与观测态 `ix_route_runtime.observed_state` 分离；删除时先下发清理并等待 Agent 确认释放后才将租约由 `releasing` 转为 `released`。

## 十三、端口范围与租约管理

- **统一端口策略 (`DX3FV-0278` / `DX3FV-0283`)**：`repo/port_range.go` 提供精确分段成员校验（支持不连续多段范围，拒绝空洞端口）；`repo/repository_port_allocation.go` 与 `repo/repository_ix_ports.go` 在 `lockPortAllocationTx` 写锁内统一执行单端口、隧道、多端口（含 `full` 池）及主机范围收窄冲突校验。
- 非落地本地主机禁止置空 `node.Port` 隐式放宽范围（`DX3FV-0283`）；落地主机允许不配置转发端口范围；海外落地低端口（如 `80`/`443`）不受入口范围限制。
- 租约排查：检查 `ix_port_lease` 表的 `state`（`active`/`releasing`/`pending_release`/`released`）与 `owner_type`（含临时迁移 `ix_route_migration_entry`）。

## 十四、业务在线修改机制

- 修改入口路径前须核对：`handler/mutations.go:forwardUpdate`（纯改名跳过服务重启以保持现有 TCP 长连接不断，变更落地后立即下发并由 Agent `websocket_reporter.go` 按服务关闭旧连接）、`handler/ix_routes.go:ixRouteUpdate`（事务迁移与失败回滚 `rollbackIXRouteEdit`）、`handler/business_health.go:onBusinessLifecycleChange`（刷新配置代际防旧探测结果覆盖）。
- 暂停态业务编辑必须保持暂停态，不得自动恢复运行。

## 十五、WebSocket 通信与命令并发

- Panel 侧：`go-backend/internal/ws/server.go`（`SendCommand`、`IsNodeOnline`、`NodeLastActivityAge`、`IsLandingNodeCommandAllowed`、`SetNodeRole`）。
- Agent 侧：`go-gost/x/socket/websocket_reporter.go`（配置写串行队列 + 只读命令并发池 `maxConcurrentReadCommands=16` + 写期间 `TcpPing` 节流）。
- 定位 WS 命令超时：核对 `requestId` 对应日志、`node_liveness`、`NodeLastActivityAge`、是否命中 `mode_mismatch` 限频或节点并发信号量。

## 十六、实时监控和后台任务

- 自动业务健康：`handler/business_health.go`（每 60 秒 IPv4 TCP 探测、10 秒超时、2 次失败告警/2 次成功恢复、单节点信号量 ≤ 6、配置写与测速期间自动让路，**完全跳过 `landing` 节点**）。
- 实时状态与历史事件分离：`node_liveness` / `business_health` 表示当前状态，`node_event_log` / `business_fault_incident` 保留 7 天历史审计记录；`landing` 节点实时指标仅存 Panel 内存缓存，不写入历史指标表。
- 心跳滞后阈值对齐：修改采样频率时必须同步检查 `handler/handler.go` 与 `vite-frontend/src/pages/node/display.ts`（`normal` 节点与 `landing` 15s 采样对应 45s 滞后阈值）。

## 十七、测速中心

- 入口源码：`handler/speedtest.go`（`speedtestStart`、`selectSpeedtestDirection`、`handleSpeedtestProgress`、`abortSpeedtestTask`、`handleSpeedtestNodeOffline`）、`vite-frontend/src/components/speedtest/SpeedtestCenter.tsx`。
- 仅支持管理员自有受管主机之间的手动 TCP 双向测速（6 种角色组合），自动选择可直连目标作为监听方（避开 NAT 侧作为被动监听方），按需启动/释放单一测速端口监听，严格执行单主机互斥，不入库测速历史，不计入业务流量。

## 十八、数据库 Schema 与迁移

- 当前正式 Schema：`21`（`flavor=round14b-speedtest-only`），完整 0–21 演进表见 [docs/database/migrations.md](../database/migrations.md)。
- 迁移入口：`go-backend/internal/store/repo/migrations.go` 与 `repository_round14b_schema.go`（内置废弃 `node_takeover_task` 阻断守卫）。

## 十九、构建与制品管理

- 固定工具链：Go `1.26.11`（`GOTOOLCHAIN=go1.26.11`，`CGO_ENABLED=0`，`-trimpath`）、Node `22.23.4`、`pnpm 10.28.1`。
- 内部验证包：`bash scripts/build-native-dev.sh <dev-ver> ./build/dev-releases`。
- 正式发行包（要求工作区干净且正式 Annotated Tag 指向 HEAD）：`bash scripts/build-native-release.sh vX.Y.Z ./build/releases`，输出 `dx-3fv-vX.Y.Z.tar.gz`（含 `SHA256SUMS` 与 `MANIFEST`）及 `.sha256`。

## 二十、安装与升级

- 一键安装与离线 Agent 安装见 [docs/installation/one-command.md](../installation/one-command.md)；保留数据原子升级见 [docs/upgrade/native.md](../upgrade/native.md)。
- 确认旧 Agent 兼容策略：当新版本 Panel 未改变 `normal` 转发协议且已通过「新 Panel + 旧 `v2.0.1` Agent」实机回归时，生产环境优先仅升级 Panel，不对正在承载业务的既有前置/IX Agent 执行无必要重启或重装。

## 二十一、备份和回滚

- 一致性在线备份必须使用 `sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup '<dst>'"`，严禁对活跃 WAL 库仅拷贝主 `.db` 文件，并核验 `PRAGMA integrity_check` 与 `PRAGMA foreign_key_check`。
- 同 Schema 版本（如 `v2.0.3 <-> v2.0.2`）支持保留最新业务数据执行程序回退：`sudo /opt/dx-3fv/current/scripts/rollback-native.sh`；**从 `v2.0.3` 回退至 `v2.0.2` 前必须先隔离并移除全部 `landing` 主机身份**。

## 二十二、历史缺陷与永久设计红线

- 详见 [docs/history/pitfalls-and-decisions.md](../history/pitfalls-and-decisions.md) 与 [docs/issues/README.md](../issues/README.md)。
- 永久废弃（禁止重启开发）：服务器自动更换/永久接管/自动迁移、国内外第三方外部测速、UDP 测速、广州业务转发 TLS、商业化多用户/套餐/计费、无必要后台常驻服务。

## 二十三、测试方法与验收标准

- 详见 [docs/development/testing.md](./testing.md)：统一使用 `smaps_rollup` 的 `PSS` + `RSS` 评估内存；禁用静默 TCP 连接工具冒充应用层数据面验收；必须做测速同源同目标校准；浏览器需真实 Chromium 覆盖 `1280×720`、`1366×768`、`1440×900`、`1920×1080`；禁止修改断言掩盖产品缺陷。

## 二十四、后续二次开发工作流程

1. **只在一台永久受控开发构建机上进行源码维护、构建与归档**（生产机与临时测试机严禁作为唯一源码存放点）。
2. 先阅读 `CURRENT_BASELINE.md` -> `AGENTS.md` -> `START-HERE.md` -> `SKILL-TREE.md` -> `KNOWLEDGE-BASE.md`。
3. 冻结开发前基线（Git Tag/Bundle + 测试环境备份），建立独立功能/修复分支与最小原子提交。
4. 在授权隔离测试环境完成单测、竞态检查、真实浏览器与真实数据面回归（包含与旧版生产 Agent 的混合版本兼容测试）。
5. 执行公开内容脱敏扫描与干净目录独立构建验证；每次任务收尾强制清点并回收所有临时后台任务、端口转发与临时凭据。

## 二十二、端口资源统一治理、监控归因与控制通道加固（v2.0.4 正式落地）

- **唯一可分配端口解析入口**：`go-backend/internal/store/repo/repository_port_governance.go` 的 `ResolveNodeAllocatablePortsTx` 统一汇总所有活跃 `ix_port_resource`（含多个资源池、离散端口、低位 NAT 端口与非对称 NAT `public_port`/`internal_port` 双端占位）、公网无 NAT 回退范围、SSH 保留端口与 `speedtest_port`。共享隧道自动分配、手动校验、`chainNodes`、编辑与测速端口配置必须全部复用同一入口，禁止各自维护端口集合。
- **SQLite 写锁外置探测原则**：`ConfigureNodeSpeedtestPort` 必须将跨节点 `PortProbe`（`liveBusyCheck`）放在 SQLite 写事务之外执行，探测通过后再进入短写事务完成原子复核与持久化，避免长达秒级的数据库写锁阻塞。
- **业务监控故障节点归因**：`business_monitor.go` 与 `business_health.go` 按真实离线节点生成 `entry_offline` / `ix_offline` / `entry_and_ix_offline` 阶段标签，严禁在 IX 节点离线时默认归因给前置节点。
- **Panel 侧控制通道心跳加固（不改动 Agent）**：`go-backend/internal/ws/server.go` 保持 `15s` Ping / `45s` 超时兼容既有 `v2.0.1` / `v2.0.3` Agent，采用 Go 单调时钟偏移（防止系统校时跳变）、独立 `WriteControl` Ping 发送、分离 `lastRecv` 与 `lastPong` 统计，并在测速等管理动作命中 20s 滞后灰区时触发 `<=3s` 有界 Singleflight 按需 Ping 复核（超时仅保守拒绝当次请求，不强制踢下线）。
- **Round 25 预发布加固补充 (`DX3FV-R25-01`–`03`)**：自定义 SSH 端口（`node_ssh_config.port`）在单端口、共享隧道、多端口与测速端口全路径受保护；`pool_id > 0 AND excluded = false` 的孤儿 NAT 资源残留触发 fail-closed（不影响独立排除行及纯公网 IX）；共享隧道创建前置获取 `LockPortNodesTx` 消除多窗口最后空闲端口并发竞态。
- **非对称 NAT 支持边界**：多端口转发 (`ix_route`) 完整支持非对称 NAT 转发（入口拨公网映射端口、IX 监听内网端口）；共享隧道与测速专用端口仅允许同口 NAT（拒绝非对称映射并做双端占位保护）。
- **混合版本 Agent 兼容与真实浏览器验收方法**：发版前必须在完全断外网隔离 NetNS（`nft` 阻断测试网段外发）中以真实历史二进制组合（`v2.0.1 normal + v2.0.3 normal + v2.0.3 landing`）执行双窗口 Playwright 真人点击、并发抢口、运行中编辑与 4 类故障归因回归；Release 资产 `install.sh` 必须严格取自 `scripts/agent-install.sh`。


## 25. v2.0.5 并发生命周期锁、NAT 身份纵深防护与纯 TCP 历史 UDP 安全自愈（Round 26–28）
- **单向生命周期锁图**：`TunnelLock -> ForwardLock`（严格单向，禁止反向获取），`IXRouteLock` 独立；锁表采用引用计数自动删除（100 轮压测 0 泄漏）；严禁在持有 SQLite 写事务时调用 WebSocket `SendMsg`。
- **Scheme C 持久化 NAT 身份**：`go-backend/internal/store/repo/repository_nat_identity.go` 通过 `vite_config["ix_nat_managed_node_ids"]` 持久化 NAT 主机身份（零 Schema 变更）；受 `config_policy.go:systemManagedConfigKeys` 保护阻止设置接口覆写；事务内 `lockNATManagedConfigRowTx` 先写占锁再读改写消除并发丢更新；JSON 损坏严格 fail-closed；`CreateNode` / `DeleteNode` 自动清理；公网 IX 恢复路径为角色切换（`ix -> entry -> ix`）或删除重建主机。
- **纯 TCP 历史 UDP 安全清理**：`go-backend/internal/http/handler/upgrade.go:cleanupObsoleteForwardProtocolServices` 严格按精确服务名 `<forwardID>_<userID>_<userTunnelID>_{udp,tcp}` 执行清理（绝不按端口或模糊前缀删除），覆盖活跃重连、暂停态重连与 `resumeForwardServices` 恢复三路径。
- **发版与维护校验**：发版前必须执行 `scripts/check-release-docs.sh`、全包 `go test ./...`、`-race`、`pnpm run build`、敏感信息扫描及公开制品重新下载后的独立安装/升级/回退验证。
