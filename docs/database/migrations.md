# 数据库 Schema 演进与状态维护知识库（Schema 0–21）

`repo.Open`（SQLite WAL）与 `OpenPostgres` 在启动时依次执行遗留列准备、`autoMigrateAll` 与 `migrateSchema`。当前正式数据库版本记录在单行表 `schema_version`，目标版本为 **Schema 21**（`flavor=round14b-speedtest-only`）。

## 一、Schema 0–21 完整演进表

| Schema | 引入阶段 / 版本 | 变更内容与原因 | 影响模块 | 旧数据兼容与回填 |
|---:|---|---|---|---|
| 0–2 | FLVX 底座 | 继承模型补齐与可空策略字段规范化 | 全部基础表 | 幂等建表，保留原 ID |
| 3 | v0.x | `vite_config.value` 转为便携文本类型 | 系统配置 | 无损转换 |
| 4 | v0.x | 修复限速规则与隧道绑定兼容性 | 限速 / 隧道 | 保持原有外键语义 |
| 5 | v0.x | PostgreSQL 流量计数字段升级为 64 位整数 | 流量统计 | 防大流量溢出 |
| 6 | v0.x | 修复隧道指标时间桶唯一索引 | 隧道监控 | 去重并重建索引 |
| 7 | Phase 1 | 新增独立 IX 端口命名空间：`ix_port_pool`、`ix_port_resource`、`ix_port_lease`、`ix_port_observation` | IX 端口资源 | 纯增量建表 |
| 8 | Phase 1/2 | 新增 `ix_path_profile`、`ix_route`、`ix_route_runtime`（多端口独立编排，不建伪 Tunnel） | 多端口转发 | 纯增量建表 |
| 9 | Phase 2 | 新增 `flow_upload_receipt` 实现 Agent 断线补报幂等去重 | 流量统计 | 纯增量建表 |
| 10 | Phase 2 | 新增 `ix_route_diagnosis` 持久化手动分段诊断证据 | 手动诊断 | 纯增量建表 |
| 11 | Phase 2 | 新增 `ix_route_migration` 持久化多端口编辑迁移与自动回滚日志 | 在线编辑 | 纯增量建表 |
| 12 | Phase 2.5 | 单端口直连转发协议兼容与旧 SQLite `forward.protocol` 补齐 | 单端口转发 | 缺省回填兼容协议 |
| 13 | v1.0.9 | 新增 `business_health` 与带代际号的 `node_liveness` | 自动健康探测 | 纯增量建表 |
| 14 | v1.0.10 | 新增 `forward_page_group` 稳定业务展示分组并回填已有分组身份 | 单端口/隧道分组 | 自动回填旧业务分组 |
| 15 | v1.0.12 | 为 `forward` 和 `ix_route` 增加 `traffic_reset_at`，防止旧回执把重置后的流量回滚 | 流量重置 | 默认 `0` |
| 16 | Round 5 / v2.0.0 | 新增分组级协议字段（`forward_page_group.protocol`、`forward.page_group_id`、`ix_path_profile.protocol_mode`）并拓宽分组唯一索引以支持同路径不同协议分组 | 分组协议锁定 | 保留旧行，按业务反推协议 |
| 17 | Round 5 / v2.0.0 | 为 `forward` 和 `ix_route` 新增单线路累计流量限额列 `traffic_limit_bytes` 与 `limit_paused` | 单业务限额 | 默认 `0`（不限） |
| 18 | Round 7 / v2.0.0 | 新增 `business_fault_incident`（7 天故障工单持久化，保留开合与恢复记录） | 业务监控 | 纯增量建表 |
| 19 | Round 8 / v2.0.0 | 新增 `node_event_log`（7 天去重中文节点事件日志，与当前实时状态解耦） | 主机中文日志 | 纯增量建表 |
| 20 | Round 8 / v2.0.0 | 为 `node` 增加显式角色字段 `role`（`entry` / `ix` / `""`），按 `node_id` 强绑定 | 主机角色与筛选 | 历史节点兼容空值并支持编辑设置 |
| 21 | Round 14B / v2.0.0 | **官方风味 `round14b-speedtest-only`**：仅在 `node` 表新增 `speedtest_port` 与 `egress_ip`，写入 `vite_config` 标记 `schema_21_flavor=round14b-speedtest-only` | 原生 TCP 测速 | 默认 `0` / `""`，含不兼容库启动守卫 |

## 二、重要历史警示：两种 Schema 21 的兼容性差异

在 Round 14 开发过程中，历史上曾出现过**两套不同的 Schema 21**：
1. **已废弃的原始 Round 14 实验库（含换机表）**：曾在 `archive/round14-with-takeover-*` 分支包含 `node_takeover_task` 及 `installation_id` 等服务器永久接管专用表/字段。该方案因跨节点多表一致风险被用户**永久放弃并整体回滚**。
2. **当前正式版 Schema 21（`round14b-speedtest-only`）**：仅包含 `node.speedtest_port` 与 `node.egress_ip`，**不包含**任何换机表或字段。

`go-backend/internal/store/repo/repository_round14b_schema.go` 中的 `migrateRound14BSchema` 内置了显式不兼容阻断守卫：一旦检测到数据库中存在已废弃的 `node_takeover_task` 表，Panel 将拒绝静默打开该实验库并明确报错，防止损坏生产数据。

## 三、核心表与运行状态语义说明

| 数据表 | 核心职责 | 关键状态字段与维护语义 |
|---|---|---|
| `node` | 受管主机定义与资源边界 | `status`（1=在线/0=离线）、`role`（`entry`/`ix`/`landing`）、`port`（权威允许入口端口范围，支持多段不连续）、`speedtest_port`（测速专用端口，所有转发分配必须避让） |
| `forward` / `forward_port` | 单端口与共享隧道转发业务 | `status`（1=启用/0=暂停）、`limit_paused`（因流量限额自动暂停标记）、`traffic_reset_at`（重置时间戳） |
| `forward_page_group` | 单端口与隧道页面业务分组 | `kind`（`single`/`tunnel`）、`protocol`（锁定分组协议，新增业务自动继承） |
| `tunnel` / `chain_tunnel` | 共享隧道拓扑与固定中转端口 | 独立于页面分组生命周期；删空分组不删隧道 |
| `ix_port_pool` / `ix_port_resource` | 前置 `full` 池与 IX `nat` 端口映射资源 | `excluded=1` 标记 SSH 或保留端口；`verification_status='verified'` 标记通过映射核验的 NAT 端口 |
| `ix_port_lease` | 多端口端口租约（防重分配核心） | `state`：`active`（占用中）-> `releasing` / `pending_release`（待 Agent 确认释放，**期间严禁重新分配**）-> `released`（已安全释放）；编辑迁移使用临时 `owner_type='ix_route_migration_entry'` |
| `ix_path_profile` | 多端口入口-IX 路径配置 | 绑定 `entry_node_id`/`ix_node_id`/`entry_pool_id`/`ix_pool_id` 与锁定 `protocol_mode` |
| `ix_route` / `ix_route_runtime` | 多端口业务期望态与实际下发态 | `desired_state`（`active`/`paused`/`deleted`）与 `observed_state`（`active`/`pending`/`degraded`/`cleanup_pending`/`deleted`）分离；已完成的 `deleted` 墓碑不得再被重扫 |
| `ix_route_migration` | 多端口在线编辑事务日志 | `preparing` -> `applying` -> `finalizing` -> `committed` / `rollback_pending` / `rolled_back` |
| `node_liveness` / `node_event_log` | 主机实时同步健康与 7 天历史日志 | 实时状态与历史事件彻底分离；故障恢复后立即标绿，历史事件留存 7 天备查 |
| `business_health` / `business_fault_incident` | 业务实时健康快照与 7 天故障工单 | 当前状态（`healthy`/`degraded`/`paused`）与历史已恢复工单严格区分 |
| `flow_upload_receipt` | Agent 流量上报幂等回执 | 防止断线重传导致重复累加流量 |

## 四、变更与回退铁律

- 任何新增表/列必须先写增量迁移测试（覆盖旧版 SQLite 与已标记当前版本但缺列的兼容场景），再递增 `currentSchemaVersion`。
- 升级前必须执行 `sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup '...'"` 并核验 `PRAGMA integrity_check;`、`PRAGMA foreign_key_check;` 与文件权限 `0600 dx-3fv:dx-3fv`。
- 同一 Schema 版本内（如 `v2.0.1 <-> v2.0.2 <-> v2.0.3`，均为 Schema 21）支持安全保留数据升级与纯二进制回退（注意：从 `v2.0.3` 回退至 `v2.0.2` 前必须先删除所有 `landing` 角色主机）；跨 Schema 回退必须配对恢复升级前数据库备份，禁止旧二进制持续写入新 Schema。
