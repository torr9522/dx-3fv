# DX3FV-0086：按完整 TCP 建连判定手动链路诊断

## 最终需求修正

v1.0.11 将自动健康检测与手动诊断分离后，手动任务仍要求 Landing 返回 Exact
Nonce，并按业务协议执行 UDP nonce Echo。生产 Landing 并不承诺部署受控 Echo，
因此真实转发链路已经能够建立 TCP 连接时，手动结果仍会显示未验证。

最终验收标准要求自动与手动任务继续独立，但两者的 TCP 检测目标一致：验证实际
配置的 GZ 入口到 IX、IX 到 Landing，以及业务入口经完整转发链路到 Landing 的 TCP
连接。应用层 Echo、Exact Nonce 和 UDP Echo 均不是本轮健康判定条件。

## 修复

- `MANUAL_DIAGNOSTIC` 固定执行三段 `TcpPing`，每段均记录独立延迟、丢包、状态和
  失败原因。
- 端到端测试从 GZ 节点连接真实业务入口 Listener，由现有 Runtime 经 IX 转发到
  Landing；成功建立即为完整 TCP 路径通过。
- 手动任务不生成 nonce，不调用 `EchoProbe` 或 `UdpPing`；旧客户端传入的
  `payloadEcho` 字段仅保留兼容，不再改变策略。
- 手动结果仍写入 `ix_route_diagnosis`，自动结果仍写入 `business_health`。两者可并发，
  不共享连续成功/失败计数，不重建 Runtime、Listener 或 Lease。
- `AUTO_HEALTH_CHECK` 继续执行三段 TCP Connect，并保持既有 60 秒、10 秒、两次失败、
  两次成功恢复规则。

## 兼容与边界

Schema 仍为 15。Agent 命令协议和生产实现没有变化，现有 Agent 无需升级。底层
EchoProbe 代码保留供其他既有用途使用，但不再作为多端口手动诊断的通过条件。
UDP 未验证不影响本轮 TCP 健康结论。

## 验证要求

- 后端全量测试、Contract 测试和 AUTO/MANUAL 并发 race 测试通过。
- Agent、go-gost/x、前端构建、Lint、安装器与品牌 Contract 通过。
- 隔离环境由真实 Chromium 从 UI 发起诊断，三段结果均为 `tcp_connect`，刷新和重新
  登录后手动历史仍可读取，自动 generation 与 streak 不被手动任务改变。
- 正式发布后仅以真实活动生产线路的三段 TCP Connect 作为生产诊断门禁；不创建
  Echo Listener、Runtime、Lease 或 NAT，不重置生产流量。
