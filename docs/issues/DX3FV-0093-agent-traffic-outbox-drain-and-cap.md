# DX3FV-0093：修复 Agent 流量 outbox 在持续流量下无法排空及队列无上限问题

## 根因

`GlobalTrafficManager.collectAndReport()` 每周期最多只发送 1 条积压 outbox，且发送后若存在
新流量又立即追加 1 条并因 `hadPending == true` 跳过发送。面板短暂离线堆积 $N$ 批后，恢复期间
只要仍有业务流量，队列长度就会永久卡在 $N$ 无法排空；且队列无上限约束。

## 修复

- 引入 `drainPendingOutbox()`，每周期有界排空最多 20 条积压批次，排空后再发送本周期新批次。
- 为 `trafficOutboxQueue` 增加 500 批上限保护，超限时按服务名合并最老批次以保留字节总和并防止磁盘膨胀。
- 新增 `TestCollectAndReportDrainsBacklogUnderContinuousTraffic` 回归测试。
