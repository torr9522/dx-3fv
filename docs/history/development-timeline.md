# 开发时间线

- 基线：冻结 FLVX rc16，保留原 Forward、Tunnel、Node、用户与 Agent/GOST 合同。
- Phase 1/2：建立 IX PortPool/Resource/Lease/Owner、PathProfile、IXRoute、两段 Runtime、
  Reconciler、迁移 journal、诊断和累计流量；坚持不创建 synthetic Tunnel。
- Phase 2.5：形成转发一级导航及单端口/隧道/多端口三个页面，审计 Tunnel 协议，统一
  诊断、Landing 输入、前置文案和分组折叠。
- Phase 2.6：修正 Echo 误报，默认 IPv4-only，验证中文名称与导航折叠，完成 Agent
  兼容和前端依赖收尾。
- Phase 3：功能冻结，整理原生安装/升级/回滚、许可证、Secret 和 SBOM。RC1 因 Go
  SBOM 绝对路径淘汰，RC2 因构建模板错误淘汰，RC3 通过构建与测试站演练。
- Phase 4：只建立 sanitized 公开历史、独立知识库和 Debian 12 一键安装验收。
- Phase 5：修正多端口新增业务 PathProfile 作用域，关闭 UDP session expiry 入队竞态，
  迁移 React Router 7，并以 10697 个真实 payload 完成 61 分钟持续流量验收；真实单包
  丢失与外部 TLS 失败保留为发布证据；随后完成最高 100 并发的七场景压力验证，修复
  full Pool 自动分配穷举 65K 候选导致的 Panel 全局阻塞，并完成 Panel、SQLite、四
  Agent、部分创建删除、Lease、编辑回滚、共享 Relay 和失败升级的真实恢复矩阵；不
  宣称零丢包或无限容量 SLA。
- Phase 6：从 RC 候选收敛到正式稳定版；完成 Debian 12 原生安装、升级、回滚、固定
  版本安装器和正式 Release 流程，并通过 `v1.0.1` 的维护发布验证语义版本比较与更新
  来源。后续产品版本使用正式 Annotated Tag，不再把 RC 作为常规发布路径。
- Phase 7：在 `v1.0.2` 至 `v1.0.6` 完成 Landing 文案、`10000-65535` 高位随机自动
  入口端口、三类入口端口策略统一、品牌显示统一和 Forward 更新生命周期串行化。
  手动端口仍按节点策略和实际占用判定，不被自动分配下限重新定义。
- Phase 8：`v1.0.7` 为单端口、Tunnel Forward 和多端口业务补齐单条流量重置，并使
  仪表盘汇总三类业务显示流量；单条重置不影响兄弟业务，全面板重置不清除配额、
  计费、历史统计、Runtime、Listener 或 Lease。
- Phase 9：`v1.0.8` 至 `v1.0.10` 完成状态中文化、Agent liveness、60 秒自动健康检测、
  流量重置屏障、三类业务稳定分组身份和公共纵向 UI；Schema 由 12 升至 15。
  `v1.0.9` 将自动健康收敛为 TCP-only，`v1.0.10` 统一三页视觉组件，但模型、API、
  CRUD、Runtime、Lease、流量和诊断仍相互独立。
- Phase 10：`v1.0.11` 先隔离 `AUTO_HEALTH_CHECK` 与 `MANUAL_DIAGNOSTIC` 的任务、
  状态和历史；`v1.0.12` 再按最终规则把手动多端口诊断收敛为 GZ 到 IX、IX 到
  Landing、实际业务入口到 Landing 三段 TCP Connect，不要求 Echo 或 Payload。
  同版将 Panel、Agent/GOST Runtime 和诊断默认值收敛为 DX-3FV 专属 IPv4-only，
  但不要求在共享宿主机上未经依赖审计全局禁用 IPv6。

逐项根因和 Tag 见 `docs/issues/` 与 `docs/history/release-history.md`。
