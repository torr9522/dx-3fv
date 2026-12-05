# DX3FV-0085：隔离自动健康检测与手动链路诊断

## 根因

多端口手动诊断接口长期使用 `payloadEcho` 布尔值控制完整 Payload 探测，前端每次
打开诊断弹窗又把该值重置为 `false`。因此普通点击“开始探测”只会得到两个 TCP
Connect 结果，TCP 端到端返回 `controlled_payload_required`，UDP 返回
`udp_nonce_echo_required`。

v1.0.9 增加自动 TCP-only 健康检测时，将自动与手动策略继续压缩在
`payloadEcho`、`persistHistory`、`automaticTCPOnly` 三个布尔参数中。该提交没有删除
Agent 的 EchoProbe，但这种调用约定使两个职责仍然耦合，也让前端默认关闭 Echo 的
旧行为继续影响手动诊断。

## 修复

- 后端使用 `AUTO_HEALTH_CHECK` 和 `MANUAL_DIAGNOSTIC` 显式选择策略。
- 自动任务仅执行三个 TCP Connect 证据，不生成 nonce、不调用 UDP/EchoProbe，也不写
  手动历史。
- 手动任务按业务协议执行 TCP/UDP 探测，并始终使用唯一随机 nonce 验证 Payload。
- 入口 UDP 从入口 Agent 向真实 IX 公网端口发送 nonce；出口 UDP 从 IX Agent 向
  Landing 发送 nonce；端到端 UDP 从实际业务入口发送 nonce。
- 旧客户端传入 `payloadEcho=false` 时仍按完整手动诊断执行，避免静默降级。
- 前端使用现有历史接口恢复最近一次手动诊断，刷新和重新登录不会清空证据。

## 证据边界

TCP Connect 不会被呈现为 TCP Payload PASS，UDP socket 建立也不会被呈现为 UDP
Payload PASS。Landing 不返回 nonce 时结果为 UNVERIFIED 并保留原因；返回内容与 nonce
不一致时结果为 FAIL。诊断不创建或重建 Runtime、Listener、Lease。

## 验证

- 后端全量测试与 Contract 测试通过。
- Agent 与 go-gost/x 全量测试通过，覆盖 exact nonce、nonce mismatch 和 UDP 无 Echo。
- AUTO/MANUAL 并发测试确认两套结果互不覆盖，Runtime 与 Lease 数量不变。
- 隔离回环环境使用两个测试 Agent 和 TCP/UDP Echo Landing，通过真实 Chromium 在
  1440px 与 390px 从 UI 发起六项完整诊断；JavaScript error、HTTP 5xx 和水平溢出均为 0。

Schema 仍为 15。Agent 的生产实现没有变化，现有 v1.0.10 Agent 无需升级。
