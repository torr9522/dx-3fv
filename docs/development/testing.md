# 测试策略

自动化基线见 `CONTRIBUTING.md`。数据库变更运行 migration/contract tests；Agent 命令
运行 `go-gost/x/socket` 与 lifecycle tests；Relay 运行 chain transport/auth/recovery；
IXRoute 运行端口分配、迁移、回滚、删除隔离和诊断测试。完整回归包含
`go-backend`、`go-gost`、`go-gost/x` 全量测试，前端冻结依赖安装、build 与 lint，以及
SQLite/Schema、Runtime、Lease/Owner 和 API/Agent Contract 测试。

真实验收分为两类：纯净 Debian 12 验证原生安装、升级、回滚、重启和登录；隔离业务
拓扑验证单端口、真实 Tunnel/Relay、多端口、端口所有权、流量和诊断。当前逻辑生产
角色为 GZ1、Frontsea IX1、GZ2、QIX 和 Blind-box IX，但公开测试不得连接生产节点。
Frontsea IX2 和旧四-Agent 拓扑仅为历史测试夹具，不是当前部署要求。

自动健康测试验证 `AUTO_HEALTH_CHECK` 的 60 秒周期、10 秒超时、两次失败、两次成功
恢复、完整 IPv4 TCP 路径和无 UDP/Echo 调度。手动多端口测试验证独立的
`MANUAL_DIAGNOSTIC` 三段 IPv4 TCP Connect、分段延迟与错误、历史持久化，以及不修改
自动 generation/streak。TCP Connect 不冒充应用层 Payload 证明；独立 UDP 回归若声称
成功，仍须有协议对应的响应证据。

浏览器需使用真实 Chromium 覆盖 1440px 与 390px，执行真实点击、输入、保存、刷新、
诊断、退出和重新登录，并检查 JavaScript error、HTTP 5xx、遮挡与水平溢出。API、Mock
或数据库成功不能代替真实 Runtime 和数据面证据。
