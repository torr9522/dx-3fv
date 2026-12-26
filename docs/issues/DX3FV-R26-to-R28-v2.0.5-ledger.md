# DX-3FV Round 26–28 缺陷与工程加固总账（v2.0.5）

> 归档范围：`v2.0.4`（`cc46331`）→ `v2.0.5`  
> 说明：仅记录正式产品缺陷、工程修复与对应验收方式；全部路径与示例已脱敏。

| 编号 | 级别 | 原始现象 | 触发条件 | 根因 | 修复方式与模块 | 提交 | 验收与维护注意 |
|---|---|---|---|---|---|---|---|
| `DX3FV-R26-02` | P1 | 广州入口公网主机无法配置测速专用端口 | 入口主机同时挂有多端口 `full` 端口池 | 孤儿 NAT 检测未排除同节点合法 `full` 池资源 | `go-backend/internal/store/repo/repository_port_governance.go` 排除同节点 `full` 池 | `919bfbc` | 真机 UI 配置测速口 `21490` 刷新持久化；继续严守入口 `>10000` 边界 |
| `DX3FV-R26-01` | P1 | 删除最后一个 NAT 端口池后节点退化为公网 IX | 删除 NAT IX 最后一个端口池 | 仅靠当前存在 NAT 池动态推断 NAT 身份 | Scheme C：`vite_config["ix_nat_managed_node_ids"]` 持久化节点 ID（`repository_nat_identity.go`） | `a07d158` | 零 Schema 变更，无删节点外键死锁；删最后 NAT 池后 `25000` 仍被拦截 |
| `DX3FV-R26-CI-01` | P1 | Agent 重连时同一业务双发 `UpdateService`，重试旧快照可覆盖在线编辑或复活已停删业务 | Agent 重连与在线编辑/停用/删除并发发生 | 重连同步与写操作未串行化，重试直接使用内存旧快照 | 引入单向生命周期锁（`TunnelLock -> ForwardLock`、独立 `IXRouteLock`），重试强制回读最新 DB 状态（`upgrade.go` / `ix_route_lifecycle.go` / `mutations.go`） | `52e9e03` / `87808bb` | 禁止反向加锁；禁止持 SQLite 写事务发 WS；`-race` 与卡死 Agent 隔离验证通过 |
| `DX3FV-R27-01` | P1 | 纯 TCP 共享隧道业务重连后意外开启 UDP 监听 | 节点重连触发 `ListForwardsByTunnelTx` / `ListActiveForwardsByNode` | 查询遗漏 `protocol` 与 `page_group_id` 列，默认回落 `tcp+udp` | 补齐两处 SQL 查询列映射并在重连时清理多余协议服务（`repository_control.go` / `repository_nftables.go` / `upgrade.go`） | `7e6f6bd` / `ce5d3fc` | 严格按精确服务名删除，绝不按端口/模糊匹配 |
| `DX3FV-R27B-01` | P1 | `ix_nat_managed_node_ids` 可能被系统设置更新接口误覆盖或清空 | 调用 `/api/v1/config/update` 覆盖未知配置键 | 未列入 `systemManagedConfigKeys` 白名单 | 加入 `go-backend/internal/store/repo/config_policy.go` 保护列表 | `dc94336` | `/config` UI 保存与 API 强写双验证，`code=-1` 拒绝外部覆写 |
| `DX3FV-R27B-02` | P1 | 并发写 NAT 身份可能丢更新、损坏 JSON 静默降级、ID 复用无清理 | 多事务并发读改写 `vite_config` 或 JSON 损坏 | WAL 模式下先 `SELECT` 后 `UPDATE` 无写锁序列化 | `lockNATManagedConfigRowTx` 写优先事务锁、损坏 JSON fail-closed、`CreateNode` 清理残留标记 | `dc94336` | `-race` 并发压测、损坏 JSON 与 ID 复用单测全通过 |
| `DX3FV-R27B-03` | P1 | 暂停态纯 TCP 历史业务重连或恢复时未自愈清理多余 `_udp` 监听 | 受 `v2.0.4` 影响的纯 TCP 业务在升级时正处于暂停态 | 仅活跃重连路径调用反向服务清理；`retryFailedRedeploys` 缺 `nil` 防护 | 抽离精确归属 `cleanupObsoleteForwardProtocolServices`，覆盖活跃重连、暂停重连与用户恢复三路径并补 `nil` 防护 | `bd2078e` | `v2.0.4 -> v2.0.5` 活跃与暂停双业务实机自愈验证通过 |
| `DX3FV-R26-DOC-01` | P2 | 极简 Debian 12 重装镜像缺 `curl` 导致一键安装首步报错；文档版本号偶发漂移 | 极简镜像直接执行 `curl` 安装命令 | 未标注 `curl` 前置依赖且缺自动化版本号一致性校验 | 更新 `docs/installation/one-command.md` 与 `docs/upgrade/native.md`，新增 `scripts/check-release-docs.sh` | `b11a8e6` | 发版前必须运行 `scripts/check-release-docs.sh` |
