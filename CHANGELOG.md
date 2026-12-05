# Changelog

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
