# 发布历史

功能 Tag 和问题映射以 `git tag --format='%(refname:short) %(contents:subject)'` 与
`docs/issues/` 为准。冻结候选：

- `v0.1.48-fix-frontend-runtime-dependencies`：业务冻结基线，Schema 12。
- `v1.0.0-rc.1`：构建成功但 SBOM 含构建机路径，淘汰。
- `v1.0.0-rc.2`：修复路径清洗但正式构建在 Go template 阶段失败，淘汰。
- `v1.0.0-rc.3`：修复 JSON stream 解析，通过原生构建、安装/升级/回滚和真实业务验收。
- `v1.0.0-rc.4`：Phase 5 功能收尾、Router 7、小时流量、100 并发和故障恢复候选。

Phase 4/5 的 publication Tag 只表示公开历史或安装器候选，不得冒充最终稳定版。
`v1.0.0` 以 RC4 已验证源码为基线，仅补充正式发布材料和固定安装器映射，不增加产品
功能或改变 Schema、Agent 协议及 Runtime。

Phase 5 独立交付：

- `v0.1.60-fix-multiport-create-scope`：新增业务入口与 PathProfile 作用域。
- `v0.1.61-fix-udp-session-expiry`：修复 UDP session 到期/入队竞态。
- `v0.1.62-migrate-react-router-7`：Declarative Mode 迁移到 React Router 7.18.6。
- `v0.1.63-verify-hour-scale-traffic`：61 分钟真实持续流量证据。
- `v0.1.64-fix-full-pool-allocation-scan`：100 并发验收与 full Pool 自动分配阻塞修复。
- `v0.1.65-verify-fault-recovery-matrix`：完整可恢复故障注入矩阵及最终业务回归证据。
- `v1.0.0`：首个稳定版；保留公网 UDP 网络依赖限制，不承诺零丢包或无限容量。
- `v0.1.67-publish-v1.0.0-installer`：发布正式原生包并将安装器固定到 `v1.0.0`。
- `v1.0.1-rc.1`：入口地址独立复制和更新策略维护候选。
- `v1.0.1-rc.2`：补充语义版本顺序修复并通过用户真人验收。
- `v1.0.1`：以 RC2 已验收逻辑发布的维护稳定版；不改变 Schema、Agent 协议或 Runtime。
- `v0.1.71-publish-v1.0.1-installer`：发布正式原生包并将安装器固定到 `v1.0.1`。

后续正式稳定版：

- `v1.0.2`：统一多端口 Landing 中文文案（DX3FV-0072）。
- `v1.0.3`：多端口自动入口改为从 `10000-65535` 随机选择可用端口
  （DX3FV-0073）。
- `v1.0.4`：将相同自动入口策略扩展到三类转发，并发布对应固定版本安装器
  （DX3FV-0074/0075）。
- `v1.0.5`：统一可见产品品牌（DX3FV-0076）。
- `v1.0.6`：串行化 Forward 更新生命周期，避免并发更新交错（DX3FV-0077）。
- `v1.0.7`：补齐单业务流量重置和三类业务仪表盘汇总（DX3FV-0078）。
- `v1.0.8`：状态中文化、自动链路健康、Agent liveness、稳定分组和流量重置屏障；
  Schema 从 12 升至 15（DX3FV-0079 至 0083）。
- `v1.0.9`：自动健康检测改为完整链路 TCP-only；不调度 UDP/Echo
  （DX3FV-0084）。
- `v1.0.10`：三类转发页复用公共分组和纵向业务 UI，业务模型与运行逻辑保持独立。
- `v1.0.11`：显式隔离自动健康与手动诊断的任务类型、状态机和历史；该版本的手动
  Payload/Echo 规则是历史阶段结论（DX3FV-0085）。
- `v1.0.12`：按最终要求将手动多端口诊断改为三段 TCP Connect，并收敛 DX-3FV
  专属 IPv4-only 运行默认值；Schema 保持 15（DX3FV-0086/0087）。这是当前正式版。

每个正式 Tag 的完整对象、Commit 和 Release 以 Git 与 GitHub 为准；当前产品与安装器
发布映射集中记录在根目录 `CURRENT_BASELINE.md`。上述条目是阶段摘要，不覆盖相应
Issue 和 Release Notes 的原始结论。

### `v2.0.4`（2026-12-24，正式维护稳定版）

- **定位**：正式投入生产使用后的首次核心稳定性与端口治理版本；Schema 保持 `21`，`go-gost/` 零改动，支持仅升级 Panel。
- **主要变更**：
  - 统一端口资源治理（`DX3FV-R23-01`–`07`、`DX3FV-R25-01`–`03`）：共享隧道自动/手动/编辑/`chainNodes`、多端口与测速专用端口统一遵循 NAT/离散资源池、非对称 NAT 边界、SSH（含自定义端口）与测速端口保护；NAT 池全停用/未核验/耗尽/残留孤儿资源时 fail-closed 不回退宽泛端口范围；`PortProbe` 移出 SQLite 写锁；隧道创建前置获取节点端口事务锁。
  - 业务监控故障归因修正（`DX3FV-R23-08`）：精确区分前置离线、IX 离线、双端离线与控制通道异常。
  - Panel 侧 WebSocket 心跳加固（`DX3FV-R23-09`）：维持 `15s/45s`，新增单调时钟、`WriteControl`、分离 `lastRecv`/`lastPong` 与 `<=3s` Singleflight 按需 Ping 复核，兼容既有 `v2.0.1`–`v2.0.3` 混合版本 Agent。
- **发布说明**：[docs/release/release-notes-v2.0.4.md](../release/release-notes-v2.0.4.md)

- **`v2.0.5`（2026-12-26，Official Release）**：修复前置全端口池误阻测速口（`DX3FV-R26-02`）、Scheme C 持久化 NAT 身份及三层纵深防护（`DX3FV-R26-01`, `DX3FV-R27B-01/02`）、Agent 重连生命周期锁与防过期快照覆写（`DX3FV-R26-CI-01`）、活跃与暂停态纯 TCP 历史 UDP 监听安全自愈（`DX3FV-R27-01`, `DX3FV-R27B-03`）及极简系统安装说明（`DX3FV-R26-DOC-01`）。Schema 保持 `21`，`go-gost/` 功能源码 0 改动，生产所有既有 Agent 保持不动。
