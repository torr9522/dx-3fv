# Changelog

All notable changes to DX-3FV are documented in this file.

> 版本发布制度（自 Round 16 起永久生效）：正式版本直接发布 Official Release，不再创建新的公开 RC / Beta / Alpha / Prerelease，版本号严格十进位递增（`v2.0.1 -> v2.0.2 -> ... -> v2.0.9 -> v2.1.0`）。

## [v2.0.5] - 2026-12-26

### 修复与加固
- **前置入口全端口池测速端口误拦截修复 (`DX3FV-R26-02`)**：孤儿 NAT 检测排除同节点合法 `full` 入口端口池资源，普通公网前置可正常配置并持久化测速专用端口，同时保持入口业务端口 `> 10000` 强校验。
- **NAT 节点身份持久化与三层纵深防护 (`DX3FV-R26-01`, `DX3FV-R27B-01`, `DX3FV-R27B-02`)**：在 `vite_config["ix_nat_managed_node_ids"]` 持久化 NAT 主机身份（零 Schema 变更、无删主机外键死锁），将其加入 `systemManagedConfigKeys` 防止系统设置覆写，使用 SQLite 写优先事务锁防并发丢更新，损坏 JSON 严格 fail-closed，并在 `CreateNode` / `DeleteNode` 自动清理对应节点标记；公网 IX 可通过角色切换（`ix -> entry -> ix`）或删除重建恢复。
- **Agent 重连生命周期锁与防旧快照覆写 (`DX3FV-R26-CI-01`)**：以单向生命周期锁（`TunnelLock -> ForwardLock`、独立 `IXRouteLock`，引用计数 0 泄漏）串行化重连下发与在线编辑/暂停/删除，消除重连重复 `UpdateService` 与旧重试快照覆盖最新配置/复活已停删业务；补齐 `retryFailedRedeploys` 空指针防护。
- **纯 TCP 业务重连与暂停/恢复历史 UDP 监听安全自愈 (`DX3FV-R27-01`, `DX3FV-R27B-03`)**：补齐 `ListForwardsByTunnelTx` / `ListActiveForwardsByNode` 的 `Protocol` 与 `PageGroupID` 映射，抽离按精确服务名归属删除的 `cleanupObsoleteForwardProtocolServices`，覆盖活跃重连、暂停重连与恢复三路径，绝不误伤合规 UDP 或跨实例服务。
- **安装文档与发版校验 (`DX3FV-R26-DOC-01`)**：补充极简 Debian 12 预装 `curl` 前置说明，新增 `scripts/check-release-docs.sh`。

### 兼容性说明
- 数据库 Schema 保持 **`21`**（无需迁移）；`go-gost/` 功能源码 **0 行改动**，现有生产 `v2.0.1` / `v2.0.2` / `v2.0.3` / `v2.0.4` Agent 无需升级或重启，支持 `v2.0.4 <-> v2.0.5` 无损升降级与回退。

## [v2.0.4] - 2026-12-24

### 修复与加固
- **端口资源统一治理 (`DX3FV-R23-01`–`07`, `DX3FV-R25-01`–`03`)**：统一共享隧道自动/手动端口、多端口、离散 NAT 池、低位 NAT 池、SSH 保留端口与测速专用端口防冲突；消除测速口配置持 SQLite 写锁执行 `PortProbe` 阻塞；孤儿 NAT 映射残留 fail-closed；共享隧道创建前置 `LockPortNodesTx`。
- **业务监控故障归因修正 (`DX3FV-R23-08`)**：精确区分前置离线、IX 离线、双端离线与管理连接异常。
- **Panel 侧控制通道心跳加固 (`DX3FV-R23-09`)**：保持 `15s/45s` 兼容既有 Agent，引入单调时钟、`WriteControl` 与 `<=3s` 有界 Singleflight 按需 Ping 复核。

## [v2.0.3] - 2026-12-23

### 新增功能
- **落地主机角色与单二进制 Agent 轻量运行模式 (`DX3FV-0280` / `DX3FV-0281`)**：
  - 主机管理支持新增 `landing`（落地）角色，Panel 侧在内存缓存最新实时指标（不写历史指标库、不参与转发业务与自动业务巡检）。
  - 复用单一 `dx-3fv-agent` 二进制与统一发行包，通过 `mode=landing` / `AGENT_MODE=landing` 启动轻量模式：跳过 GOST 转发运行时、不枚举转发连接、15 秒上报一次实时指标、空闲零监听、Panel 与 Agent 双侧白名单隔离转发命令。
  - 测速中心扩展支持全部 6 类自有受管主机之间的手动 TCP 双向测速（不含外部测速、不含 UDP 测速、不自动测速）。

### 修复与加固
- **落地模式配置损坏保护、安装器防覆盖与 WS 冲突限频 (`DX3FV-0282`)**：新增 `.agent-mode` 持久化守卫（`ResolveEffectiveAgentMode`）、`scripts/agent-install.sh` 阻止 `normal -> landing` 误覆盖、`ws/server.go` 升级前预检拒绝 `mode_mismatch` 防止锁泄漏并限频事件日志，补齐落地 15 秒心跳对应的 45 秒滞后判定阈值。
- **非落地本地主机空端口范围防意外放宽 (`DX3FV-0283`)**：禁止非落地本地主机将 `node.Port` 置空时静默退回默认 `10000-65535`，同时保留落地免填转发端口范围及既有数据编辑兼容。
- **主机管理响应式布局与界面收尾 (`DX3FV-0284` / `DX3FV-0285`)**：全面适配 `1280×720`（展开/收起侧栏）与 `1366×768`，实现主机管理表格零横向滚动、6 个操作按钮零裁切，移除重复磁盘标签并统一测速中心角色提示文案。
- **隧道元数据更新中继认证完整性守卫 (`DX3FV-0286`)**：`tunnelUpdate` 仅改元数据快速路径补齐只读 `resolveTunnelRelayAuth` 校验，消除认证缺失时跳过下发的边界竞态。
- **开发知识库与技能树更新**：新增 `docs/development/SKILL-TREE.md`（24 节完整技能树），补齐 Round 19–21 演进记录、双方案选型依据、测试方法规范与 `DX3FV-0280`–`DX3FV-0286` 问题总账。

### 兼容性说明
- 数据库 Schema 保持 **`21`**（`round14b-speedtest-only`），较 `v2.0.2` / `v2.0.1` 无表结构变更。
- `Panel v2.0.3` 完全兼容既有 `Agent v2.0.1` / `v2.0.2`（`normal` 节点无需升级或重启）；仅新增 `landing` 节点需部署 `Agent v2.0.3`。回退至 `v2.0.2` 前需先移除全部 `landing` 主机。

## [v2.0.2] - 2026-12-23

### 修复与加固
- **统一三类转发业务入口端口策略 (`DX3FV-0278`)**：
  - 多端口 `full` 入口端口池强制读取并遵守入口主机自身 `node.Port` 允许范围（手工输入、自动分配、编辑迁移临时租约与运行时绑定冲突重试全部统一受限），消除 `v2.0.1` 中多端口绕过主机端口下限的问题。
  - 新增 `go-backend/internal/store/repo/port_range.go`，以精确分段成员校验替代 `parsePortRangeMinMax`，彻底修复不连续范围（如 `10001,12000-12005,20000-20002`）中间空洞端口可被放行的问题。
  - `ixPortCandidates` 改为单次事务批量加载占用集合 `ixOccupiedPortSetTx`，消除循环内逐端口 SQL 查询风暴；高并发与耗尽场景毫秒级响应。
  - `UpdateNode` 在共享端口写锁 `lockPortAllocationTx` 内原子执行主机端口范围收窄冲突检查，若存在活跃/暂停转发、多端口、保留租约、固定隧道端口或非 IX 测速端口位于新范围外，则拒绝修改并给出明确中文冲突列表。
  - 单端口、共享隧道、多端口前端弹窗动态展示当前所选主机的实际允许端口范围并提前给出中文校验提示，不再写死 `10000-65535`；落地低端口（如 `80`/`443`）、IX NAT 中间端口与其他主机策略完全不受影响。
- **原生升级与回退脚本停服前加固 (`DX3FV-0279`)**：
  - `release/native/upgrade-native.sh` 在停止 Panel 前新增关键文件结构检查、`MANIFEST` 架构匹配校验与磁盘可用空间预检（含数据库备份余量），并统一安全写入 `FLUX_VERSION`。
- **完整开发历史与无上下文接手知识库重建**：
  - 新增 `docs/development/START-HERE.md`（含 3 个完整排障与二开范例）、`docs/history/pitfalls-and-decisions.md`（30 项历史踩坑与永久产品决策）、`docs/issues/DX3FV-0230-to-0279-ledger.md`（完整脱敏历史问题总账）及更新版 `KNOWLEDGE-BASE.md`、`development-timeline.md`、`docs/database/migrations.md`（Schema 0–21）、`AGENTS.md` 与 `docs/upgrade/native.md`。

### 兼容性说明
- 数据库 Schema 保持 **`21`**（`round14b-speedtest-only`），无结构变更。
- `go-gost/` 与 Agent 源码无变更；实测 **`Panel v2.0.2 + Agent v2.0.1`** 完全兼容，生产环境可仅执行 Panel 保留数据升级实现业务转发零中断。

## [v2.0.1] - 2026-12-22

- 修复 `ixPortPoolUpdate` 在 `DisallowUnknownFields` 严格模式下拒收前端完整 `IXPortPool` JSON 载荷的问题 (`DX3FV-0277`)，补齐路由级回归测试并通过 19/19 真实 Chromium 全链路验收。

## [v2.0.0] - 2026-12-22

- 跨代正式稳定版（Schema 15 -> 21 `round14b-speedtest-only`）：涵盖分组协议锁定、单业务累计流量软限额、实时业务健康巡检与 7 天故障工单、独立业务监控页、主机管理合并 (`/hosts`)、链路管理 (`/links`) 与原生单连接 TCPv4 双向测速中心、节点中文事件日志与角色标签、在线切落地按服务关闭旧连接、500 目标公平轮转与写操作优先让路、IX 端口池与资源全量 CRUD、全站 Checkbox 文字点击修复、共享 Caddy 零中断 reload 与离线 `--package` Agent 安装。详见 [docs/history/development-timeline.md](./docs/history/development-timeline.md) 与 [docs/issues/DX3FV-0230-to-0279-ledger.md](./docs/issues/DX3FV-0230-to-0279-ledger.md)。

本文件只概括公开里程碑，逐 Issue 证据位于 `docs/issues/`，完整时间线位于
`docs/history/development-timeline.md`。

## v1.0.12

- 手动多端口诊断按最终验收标准执行入口、IX 出口和完整业务入口三段 TCP
  Connect；完整业务入口成功建连即视为端到端链路通过，不再要求 Landing 提供
  Exact Nonce、TCP Echo 或 UDP Echo。
- `MANUAL_DIAGNOSTIC` 与 `AUTO_HEALTH_CHECK` 继续使用独立任务类型、持久化和
  状态机；手动结果不修改自动连续成功/失败计数，自动任务不覆盖手动历史。
- 自动健康检测保持 60 秒周期、10 秒超时、两次失败超时、两次成功恢复和
  TCP-only 规则不变；Schema 保持 15，Agent 协议与生产实现不变。
- Panel、Agent/GOST Runtime 和诊断的正式默认配置收敛为 IPv4：Panel 使用 IPv4
  loopback、DX-3FV systemd unit 禁止 `AF_INET6`，域名探测固定解析 A 记录；共享
  Caddy 和宿主机全局 IPv6 仍由部署环境在依赖审计后管理。

## v1.0.11

- 自动健康检测与手动多端口诊断改用显式独立任务类型，自动检测继续保持
  TCP-only，手动诊断不再被旧版 `payloadEcho=false` 请求降级。
- 手动诊断默认验证 TCP 端到端 Payload，以及入口、出口和端到端 UDP nonce
  Echo；nonce 不一致明确失败，目标不具备 Echo 能力时保留可读的未验证原因。
- 手动诊断历史在刷新和重新登录后可重新打开；自动健康状态、连续成功/失败计数
  和手动历史继续使用独立存储，Schema 保持 15。

## v1.0.10

- 单端口、隧道和多端口转发统一使用公共分组容器、页面工具栏、纵向业务列表
  和业务信息行，桌面与手机端保持一致的响应式布局。
- 隧道转发移除旧横向卡片、宽表格和平铺视图，保留 Tunnel ID、真实 GZ → IX
  路径、隧道类型、传输协议、运行状态和流量倍率信息。
- 三类业务继续使用各自独立的数据模型、API、CRUD、Runtime、Lease、诊断、
  健康检测和流量重置逻辑；Schema 保持 15。

## v1.0.9

- 所有支持 TCP 的已启用业务仅使用 TCP 全链路证据判定自动健康，UDP
  未验证或失败不再导致“部分验证”。
- 自动调度不再执行 UDP Ping/Echo；UDP-only 业务明确显示“TCP 不适用/未检测”，
  手动 UDP 诊断与 UDP 转发保持不变。
- 保持 60 秒周期、10 秒超时、两次失败超时和两次成功恢复状态机不变。

## v1.0.8

- 全站运行状态中文化，并分离业务配置状态、线路健康与 Runtime 状态。
- 对启用的 Forward 和 IX Route 增加 60 秒自动全链路检测、两次失败超时与
  两次成功恢复防抖。
- 增加持久化、Generation-safe 的 Agent 心跳状态与依赖线路故障联动。
- 单端口、隧道、多端口统一分组容器和页面工具栏；分组身份分别使用稳定
  Node ID、Tunnel ID 和 PathProfile ID，业务数据与 CRUD 保持独立。
- 统一单条与全面板流量重置语义，并阻止重置前的延迟 Agent 报告恢复业务
  显示计数，同时保留配额、计费与历史统计。
- Schema 从 12 升至 15；业务配置、Lease、Runtime、端口和 Agent 身份保持兼容。

## v1.0.0-rc.3

- 固定 Schema 12、Panel/Agent/GOST Runtime 和三种转发业务模型。
- 修复 Go module SBOM JSON 流解析并清除构建机绝对路径。
- RC1 因 SBOM 路径泄漏淘汰；RC2 因正式构建失败淘汰。

## v0.1.43 - v0.1.48

- 修正诊断 Echo 证据语义，默认 IPv4-only。
- 验证中文显示名称，增加转发一级导航折叠。
- 修复前端生产依赖并完成冻结前回归。

## v0.1.29 - v0.1.42

- 新增单端口、隧道转发、多端口三级导航与统一诊断。
- 拆分 Landing host/port，增加路径折叠，关闭负载均衡 UI 但保留底层兼容。

## v0.1.1 - v0.1.28

- 建立 IX PortPool、Resource、Lease/Owner、PathProfile、IXRoute、Reconciler、
  累计流量 Outbox/Receipt 与分段诊断。
