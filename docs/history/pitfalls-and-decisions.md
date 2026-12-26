# 历史缺陷踩坑总表（30 项）与永久产品决策记录

本文件汇总 DX-3FV 历轮真实工程实践中最易复发、最关键的 30 类技术踩坑及已冻结产品规则，供未来二次开发与故障排查直接查阅。

---

## 一、30 项历史踩坑与根因修复索引

| # | 现象 | 触发条件 / 根因 | 修复方式 | 对应模块 | 关联 Issue / 版本 | 回归风险 |
|---:|---|---|---|---|---|---|
| 1 | WS 1006 历史断连长期标红 | 历史断连字符串直接混入主机当前状态展示 | 实时状态改由 `node_liveness` + 在线状态决定，历史断连迁入 7 天 `node_event_log` | `node_logs.go`, `node.tsx` | Round 8 / `v2.0.0` | 高：勿再把历史事件直接当当前故障渲染 |
| 2 | 在线主机持续显示“运行异常” | 孤儿 `ix_route_runtime` 持续触发重扫报错，且无自动恢复清除 | 启动清理孤儿运行时 + 过滤已完成软删 + 恢复后写入 `runtime_sync_recovered` | `ix_routes.go`, `upgrade.go` | `DX3FV-0256` / `v2.0.0` | 高：删除路由时必须连带清理运行时 |
| 3 | 节点心跳滞后未及时提示 | WS 心跳超过 15s 未更新但尚未超时断连，UI 仍显绿色在线 | 后端记录 `lastRecvMs`，`/hosts` 与 `/links` 本地秒级计时渲染琥珀色滞后提示 | `ws/server.go`, `node.tsx`, `tunnel.tsx` | `DX3FV-0258`, `0265`, `0266` / `v2.0.0` | 低 |
| 4 | 已删除节点残留孤儿业务/资源 | 删除节点前未全面拦截转发、隧道、端口池与路径引用 | 增加全量删除守卫 `nodeDelete` 拒绝删除仍被引用的节点 | `mutations.go` | `DX3FV-0224` / `v2.0.0` | 中 |
| 5 | 已删除多端口业务残留孤儿运行时 | 人工删行或部分失败留下无父路由的 `ix_route_runtime` | `ListIXRouteIDsByNode` 增加 `INNER JOIN ix_route` 并启动幂等清理孤儿行 | `repository_ix_routes.go` | `DX3FV-0256` / `v2.0.0` | 高 |
| 6 | 空闲期后台变更指令风暴（228 条/分） | 对已完成软删墓碑无限触发 `reconcileIXRoute` 且无退避 | 过滤已终态软删路由 + `30s->300s` 指数退避 | `jobs.go`, `ix_routes.go` | `DX3FV-0256` / `v2.0.0` | 高 |
| 7 | 大量并发探测导致 Agent 拒收只读命令 | 24 并发巡检 + 无限制 `CheckService` 压满 Agent `maxConcurrentReadCommands=16` | 全局共享每节点探测信号量 (≤6) + `CheckService` 纳入限流 + 写期间 Agent 节流 `TcpPing` ≤4 | `business_health.go`, `websocket_reporter.go` | `DX3FV-0261`, `0262`, `0264` / `v2.0.0` | 高 |
| 8 | 瞬时限流或测速并发引发业务误报警 | 瞬时限流被计入 `failure_streak`；测速打满链路时后台仍探测同节点业务 | 瞬时忙归类 `transient_skip`；测速节点窗口期跳过自动探测 | `business_health.go` | `DX3FV-0257`, `0270` / `v2.0.0` | 中 |
| 9 | 500 目标轮转场景误判健康状态过期 | 固定 180s stale 阈值小于大规模公平轮转周期 | `effectiveBusinessHealthStaleThreshold(totalActive)` 动态扩至最多 420s 且跳过不刷成功时间 | `business_health.go` | `DX3FV-0269` / `v2.0.0` | 中 |
| 10 | 快速连续修改 `A->B->A` 旧探测覆盖新状态 | 探测结束才取 generation，且未纳入单调配置版本 | 探测前预捕获 `probeGen` + `businessConfigVersions` 写入签名 | `business_health.go` | `DX3FV-0263` / `v2.0.0` | 中 |
| 11 | 测速冷启动首次点击偶发 ACK 超时 | Agent 先起高速打流再回 `SpeedtestRunResponse`，控制帧被拥塞 | Agent 改先回 ACK 再延迟 35ms 起流 + Panel 20s 心跳预检 + 10s ACK 超时 | `websocket_reporter.go`, `speedtest.go` | `DX3FV-0259` / `v2.0.0` | 中 |
| 12 | 测速期间业务监控缺少提示或误告警 | 监控页未感知测速任务；同节点巡检未避让 | `/api/v1/business-monitor/overview` 返回 `activeSpeedtestNodeIds`/`speedtestNotice` + 探测避让 | `business_monitor.go`, `business_health.go` | `DX3FV-0252`, `0254`, `0270` / `v2.0.0` | 低 |
| 13 | 测速异常中止后监听端口未即时释放 | 仅发单端停止或依赖超时退出 | 终态失败/取消立即向双端发送 `SpeedtestStop` | `speedtest.go` | `DX3FV-0252` / `v2.0.0` | 中 |
| 14 | 共享隧道固定 IX 端口被误释放或抢占 | 隧道端口未统一纳入多端口与单端口冲突表 | `usedPortSetTx` / `ixOccupiedPortSetTx` / `CheckTunnelNodePortAvailabilityTx` 全量互斥 | `repository_port_allocation.go`, `repository_ix_ports.go` | Round 8 / `v2.0.0` | 高 |
| 15 | 删除空隧道业务分组误伤共享隧道 | 展示分组与底层 `tunnel` 生命周期耦合 | 严格解耦三层生命周期（隧道 / 分组 / 业务），删分组不删隧道 | `forward_page_group.go`, `forward.tsx` | Round 8, `DX3FV-0226` / `v2.0.0` | 中 |
| 16 | IX NAT 公网 IP 无法在机器内直接监听 | 试图把 NAT 公网 IP 当本地绑定地址 | 区分 `public_port`/`public_ip` 与 `internal_port`/`internal_ip`（默认 `0.0.0.0`），测速优先由 IX 监听 | `ix_routes.go`, `speedtest.go` | Phase 1–2, `DX3FV-0252` / `v2.0.0` | 高 |
| 17 | 在线修改落地后旧 TCP 长连接仍连旧目标 | GOST 更新配置未主动中断旧服务已建立的长连接 | Agent 侧按服务维度追踪并关闭被修改/暂停/删除服务的活跃连接 | `go-gost/x/socket/websocket_reporter.go` | `DX3FV-0227` / `v2.0.0` | 高 |
| 18 | 仅修改业务名称导致在线断线 | 元数据变更走了完整 Runtime 重建路径 | 元数据未变 Runtime 时仅更新 DB，跳过迁移与 Agent RPC | `ix_routes.go`, `mutations.go` | `DX3FV-0209` / `v2.0.0` | 中 |
| 19 | 暂停态多端口业务编辑后无法恢复 | 前端禁止编辑暂停多端口或未同步刷新暂停 Runtime | 开放暂停态安全编辑元数据，恢复时强制按最新配置重建 Runtime | `ix_routes.go`, `multiport.tsx` | `DX3FV-0229` / `v2.0.0` | 中 |
| 20 | 暂停业务编辑或重启后意外恢复运行 | 重建配置未严格保持 `paused` 期望态 | `rebuildIXRouteRuntimesFromCurrent` 与 `forwardUpdate` 严格继承原启停状态 | `ix_routes.go`, `mutations.go` | Round 10 / `v2.0.0` | 高 |
| 21 | 单条业务变更波及同组兄弟业务 | 共享隧道/分组操作误触发整组重载 | 严格按单业务服务名粒度下发更新与连接终止 | `mutations.go`, `ix_routes.go` | Round 10–12 / `v2.0.0` | 高 |
| 22 | 全量端口候选查询阻塞控制面 | `full` 池循环内逐端口执行 7–9 次 SQL 查询 | 单次事务内批量加载占用集合 `ixOccupiedPortSetTx`，内存中 O(N) 过滤，耗尽检查 <30ms | `repository_ix_ports.go` | Phase 5, `DX3FV-0278` / `v2.0.2` | 高 |
| 23 | 并发申请或延迟释放导致端口租约冲突 | 未统一持锁或 `pending_release` 未阻塞再分配 | `lockPortAllocationTx` 串行写锁 + 唯一 `lease_key` + `pending_release` 强阻断 | `repository_port_allocation.go`, `repository_ix_ports.go` | `repository_port_hardening_test.go` | 高 |
| 24 | SQLite 数据库文件权限过宽 (`0644`) | 默认 umask 创建文件导致同机其他用户可读 | 安装与升级脚本强制 `chmod 0600` 与 `dx-3fv:dx-3fv` 属主 | `scripts/install.sh`, `upgrade-native.sh` | Round 10 / `v2.0.0` | 中 |
| 25 | Agent 本地 `gost.json` 损坏或非普通文件阻塞 | 异常断电损坏 JSON，或测试环境 FIFO 管道阻塞 `ReadFile` | 增加 `IsRegular()` 校验与损坏文件隔离重建机制 | `go-gost/x/socket/config_recovery.go` | `DX3FV-0271` / `v2.0.0` | 中 |
| 26 | 安装/卸载影响同机共享 Caddy 网站 | 粗暴重启/卸载 Caddy 或覆盖主 `Caddyfile` | 独立配置 `/etc/caddy/conf.d/dx-3fv.caddy` + 域名冲突拒绝覆盖 + 零中断 `caddy reload` | `scripts/install.sh`, `uninstall-native.sh` | `DX3FV-0274` / `v2.0.0` | P0 |
| 27 | 国内入口/IX 节点无法稳定直连 GitHub 下载 Agent | 安装脚本仅支持直连 GitHub Release | 新增 `scripts/agent-install.sh --package` 离线包 + SHA256 安装与 Panel 缓存上传 | `scripts/agent-install.sh`, `agent_package_upload.go` | `DX3FV-0274` / `v2.0.0` | 中 |
| 28 | 编辑 IX 端口池点击保存报未知字段失败 | `ixPortPoolUpdate` 局部结构体与 `DisallowUnknownFields` 拒收前端完整对象 | 补齐请求结构体完整字段并增加路由级回归测试 | `go-backend/internal/http/handler/ix_ports.go` | `DX3FV-0277` / `v2.0.1` | 中 |
| 29 | 端口池显式传 `status=0` 无法禁用 | `status == 0` 被误当未传参回退为 `1` | 使用 `*int` 区分显式 `0` 与省略字段 | `ix_ports.go`, `repository_ix_ports_crud.go` | `DX3FV-0276` / `v2.0.0` | 中 |
| 30 | 多端口 `full` 池绕过主机 `node.Port` 且不连续范围存在空洞 | `ixPortCandidates` 未读 `node.Port`；`validateLocalNodePort` 仅用 `parsePortRangeMinMax`；`nodeUpdate` 无收窄守卫；前端写死 `10000-65535` | 新增 `port_range.go` 精确段校验并贯穿三类业务/手动/自动/编辑/重试；`UpdateNode` 持锁收窄保护；前端三页动态提示 | `port_range.go`, `repository_ix_ports.go`, `mutations.go`, `ix_routes.go`, `port-range.ts` | `DX3FV-0278` / `v2.0.2` | 高 |

### 历史未完全定论事项的诚实记录
- **UDP 历史偶发首包失败**：历史实机对照测试中曾观察到极少量 UDP 首包偶发超时/丢失，**尚未在全部网络路径上完全证明所有失败均源自单一原因**（禁止武断全部归咎于公网自然丢包）。经用户评估后，该现象已正式标为 **`ACCEPTED_BY_USER`**，不开展无止境大规模 UDP 专项重构，保持轻量常规回归验证即可。

---

## 二、永久产品决策与已废弃方向说明

### 2.1 当前生效的永久产品决策
1. **个人自用优先**：单管理员、无开放注册、不扩建多用户套餐/代理商/商业计费体系。
2. **转发稳定优先**：所有新增监控/测速/管理逻辑不得以降低业务转发稳定性为代价。
3. **IPv4 与单业务单落地**：默认 IPv4-only，每条业务对应单一落地目标，简化日常运维与故障定位。
4. **分组协议锁定与三层隧道生命周期**：协议在分组创建时锁定并由业务自动继承；隧道、分组、业务三层生命周期严格解耦。
5. **主机角色与主机权威端口策略**：主机按 `entry` / `ix` 区分；每台主机自身配置的 `node.Port`（如运维按需为某入口主机设置 `10001-65535`）作为该主机所有转发业务的统一权威入口范围，**产品代码绝不硬编码特定主机名称/IP/全局 10001 下限**，且绝不限制落地低端口（如 `80`/`443`）或 IX NAT 中间端口。
6. **测速设计边界**：仅支持自有受管主机之间的原生单连接 TCPv4 双向测速；空闲不常驻、不保存历史测速库、不设人工速率上限、不做第三方测速。
7. **运维与升级策略**：跨大版本迁移曾采用全新安装与逐条手工恢复；常规维护版本（如 `v2.0.1 -> v2.0.2`）优先执行保留数据升级；若 Agent 源码无变化且实测兼容，优先仅升级 Panel 实现零业务转发中断。
8. **版本发布制度**：永久取消新的公开 RC/Beta/Alpha/Prerelease，全部正式发版严格按十进位小版本递增（`v2.0.1 -> v2.0.2 -> ... -> v2.0.9 -> v2.1.0`）。

### 2.2 永久废弃方案与放弃原因
- **服务器更换 / 永久接管 / 自动主机迁移（Round 14 `DX3FV-0233`/`0245`/`0247`）**：实机验证暴露跨节点租约重写、`ix_port_resource` 旧 IP 残留、预序列化 `ix_route_runtime` 配置陈旧等 P0 一致性缺陷，复杂度远超个人自用收益。用户决定**永久废弃**；未来硬件故障采用记录原业务、清理旧资源、重建分组与业务的标准运维方式恢复。
- **第三方国内外外部测速 / 公共测速节点 / UDP 测速**：引入外部依赖与误导指标，用户决定**永久取消**。
- **广州前置业务转发 TLS**：明确禁止在业务转发层使用 TLS/MTLS/WSS/MWSS（管理面 HTTPS 与 Agent WSS 控制通道不受影响）。

---

## Round 19 – Round 21 新增踩坑与工程决策

31. **为什么新增落地角色但不将其纳入转发业务生命周期 (`DX3FV-0280`)**：海外落地主机主要用于查看服务器实时资源状态以及作为自有受管主机 TCP 双向测速端点；转发业务本身仅需落地 `IP:Port` 即可工作，不强依赖落地安装 Agent。保持二者完全解耦后，即使删除或卸载落地 Agent，所有既有转发线路仍持续正常转发，也不会产生额外的业务巡检负担。
32. **为什么不独立开发第二套 Probe 程序，以及方案 A 与方案 B 的选型 (`DX3FV-0281`)**：独立开发第二套程序会带来双倍构建、双倍发行包、双倍升级/安装脚本维护成本；而仅靠 Panel 侧拦截（方案 A）仍会在落地机启动完整 GOST 转发运行时。最终采用方案 B（复用同一个 `dx-3fv-agent` 二进制，经 `mode=landing` 在启动早期跳过 GOST 转发运行时、不枚举连接、15 秒轻量采样、空闲零监听、双侧白名单拒绝转发指令），兼顾轻量、安全与单制品统一维护。
33. **旧 Agent 15 秒连接缓存与心跳滞后阈值对齐**：落地轻量模式将实时指标上报周期调整为 15 秒（同时连接建立后立即发送首帧指标），因此前后端心跳滞后判定阈值必须同步放宽至 45 秒（`vite-frontend/src/pages/node.tsx`（`lagThresholdSec`）、`vite-frontend/src/pages/node/display.ts` 与 `handler/handler.go`），避免正常落地主机被误判为「心跳滞后」。
34. **内存统计必须使用 `smaps_rollup` 的 PSS + RSS**：对比 `normal` 与 `landing` 进程内存占用时，单看 RSS 易受共享内存页与 Go GC 周期波动影响；自 Round 20 起统一同时记录 `/proc/<pid>/smaps_rollup` 的 `Pss` 与 `Rss`。
35. **禁止用静默 TCP 连接测试工具冒充应用层数据面通过**：纯 TCP 握手成功无法证明完整转发链路可达且无目标漂移；所有真实数据面回归必须使用可区分不同落地目标的应用层 Echo（TCP/UDP）与真实协议往返。
36. **测速中心必须做同源同目标校准**：判断测速数值是否合理时，必须以相同源主机与目标主机的独立基准（如 `iperf3`）对照，明确区分运营商跨网/跨境限速与程序本身回归。
37. **落地模式配置损坏保护、安装防覆盖与 WS 模式冲突限频 (`DX3FV-0282`)**：配置文件损坏或缺失 `mode` 字段时，不能让原本的 `landing` 节点静默回落成 `normal` 转发模式，故引入 `.agent-mode` 持久化守卫（`ResolveEffectiveAgentMode`）；安装脚本阻止在已有 `normal` Agent 上误覆盖为 `landing`；WebSocket 服务端在协议升级前先校验 `mode_mismatch`（防止升级后解锁遗漏）并对同一节点的冲突事件日志限频。
38. **非落地本地主机空端口范围防意外放宽 (`DX3FV-0283`)**：修复本地非落地主机编辑时将 `node.Port` 置空会被隐式放宽回 `10000-65535` 的边界缺陷；同时保留落地主机免填转发端口范围及既有历史记录编辑兼容。
39. **主机管理 `1280×720` / `1366×768` 响应式零滚动与隧道元数据认证守卫 (`DX3FV-0284`–`DX3FV-0286`)**：小屏笔记本常用 `1280×720` 展开侧栏，必须让 IP/流量单元可换行、紧凑列宽以保障 6 个操作按钮零裁切；`tunnelUpdate` 仅改元数据快速路径在跳过下发前必须通过只读 `resolveTunnelRelayAuth` 校验，避免极端情况下遗漏中继认证。
40. **Panel 与旧版正常 Agent 的渐进式兼容升级策略与永久开发机制度**：生产变更优先遵循最小影响面——当新版 Panel 与既有 `v2.0.1` `normal` Agent 完全兼容时，仅升级 Panel、不动运行中的前置与 IX Agent；全部源码、构建制品、技能树与备份均集中维护于唯一永久受控开发构建机，任务结束前强制回收全部临时后台任务。

41. **共享隧道端口分配必须以统一 `ResolveNodeAllocatablePortsTx` 为唯一事实源 (`DX3FV-R23-01`–`05`)**：早期逻辑分别读取节点宽泛端口范围、首条资源池或硬编码 `10000` 下限，导致离散 NAT 节点自动分配 99.8% 越界、空洞端口和测速端口失守、低位 NAT 被误拒。统一解析器汇总全部活跃资源池、非对称双端占位、SSH 与测速保留端口，彻底消除多套口径分歧。
42. **绝对禁止在 SQLite 写事务锁内执行跨节点网络探测 (`DX3FV-R23-06`)**：`ConfigureNodeSpeedtestPort` 曾在写锁内调用 1500ms Agent `PortProbe`，导致无关 SQLite 写请求阻塞 1352ms。正确模式为“读事务取快照 -> 锁外网络探测 -> 短写事务原子复核落库”。
43. **业务监控与故障事件必须区分入口离线与 IX 离线 (`DX3FV-R23-08`)**：入口节点与 IX 节点任一方离线都会导致业务中断，但此前默认回落入口节点名称会误导排障方向。必须由真实离线节点决定 `entry_offline` / `ix_offline` / `entry_and_ix_offline` 阶段与展示文案。
44. **心跳优化宁稳勿躁：淘汰更短 `10s/30s`、保留 `15s/45s` + 按需 3s Singleflight Ping 复核 (`DX3FV-R23-09`)**：5 组 NetNS 实测证明把超时缩短到 `10s/30s` 会在 22s–33s 瞬时公网抖动下触发额外误断线；保留 `15s/45s` 并叠加单调时钟、`WriteControl` 与测速前 3s 有界按需复核，既消除瞬断恢复后误拒，又不引入误断线且 100% 兼容旧版 Agent。
45. **脱敏生产库用于隔离回放时必须同步改写 `ix_route_runtime.config`**：Round 24 首次 2 小时稳定测试因漏改 `ix_route_runtime.config` 中的历史内网监听 IP 导致每 5 分钟产生 `runtime_sync_failed`；修复脱敏脚本并完整复测 2 小时后实现全程 `0` 错误、`7.4 KB` 总日志。

46. **孤儿 NAT 残留判定必须区分真实映射资源与独立排除行 (`DX3FV-R25-02`)**：若对所有 `ix_port_resource` 一刀切 fail-closed，会误伤独立手工排除端口（`excluded = true`）；准确条件为 `pool_id > 0 AND excluded = false`，既堵住 NAT 池异常缺失后的宽泛回退，又保持独立排除端口与纯公网 IX 兼容。
47. **共享隧道创建必须在读取占用端口前先升级为 SQLite 写锁 (`DX3FV-R25-03`)**：SQLite WAL 下 `BEGIN DEFERRED` 若先读后写，高并发抢占最后一个离散空闲端口时存在竞态；在 `prepareTunnelCreateState` 内读取前调用 `LockPortNodesTx` 可从事务边界彻底序列化并发申请。
48. **GitHub Release 资产 `install.sh` 必须严格校验来源于 `scripts/agent-install.sh`**：Panel 一键安装脚本位于 `scripts/install.sh`，而 Agent 下载入口指向 Release 中的 `install.sh`；发版门禁强制比对 `sha256(release/install.sh) == sha256(scripts/agent-install.sh)` 并检查所有 SHA256 严格为 64 位小写十六进制。

34. **NAT 主机身份必须持久化且受系统配置白名单与写锁保护（Round 27 / 27B，`DX3FV-R26-01`, `DX3FV-R27B-01/02`）**：禁止在删除最后 NAT 池时用外键锁死删除路径，也禁止静默回落为公网 IX；统一存入 `vite_config["ix_nat_managed_node_ids"]`、列入 `systemManagedConfigKeys`、事务内先写占锁再读改写、损坏 JSON fail-closed、公网 IX 通过角色切换（`ix -> entry -> ix`）或删除重建恢复。
35. **生命周期锁必须严格单向且短事务隔离（Round 27 / 27B，`DX3FV-R26-CI-01`）**：仅允许 `TunnelLock -> ForwardLock` 与独立 `IXRouteLock`，严禁持 SQLite 写事务等待 WebSocket ACK，所有重试路径必须强制重读最新数据库状态以防旧快照覆写或复活已停删业务。
36. **纯 TCP 清理历史 UDP 监听必须严格精确服务名归属（Round 27 / 27B，`DX3FV-R27-01`, `DX3FV-R27B-03`）**：仅删除 `<forwardID>_<userID>_<userTunnelID>_{udp,tcp}`，严禁按端口号或模糊前缀清理，且必须同时覆盖活跃重连、暂停态重连与用户点击恢复。
