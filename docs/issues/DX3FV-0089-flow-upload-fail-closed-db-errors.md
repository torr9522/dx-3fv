# DX3FV-0089：流量上报遇到数据库异常时必须 fail-closed 避免误删活业务

## 根因

`flowUpload` 在调用 `GetFlowUploadForwardMetas` 失败时吞掉错误并将 `metas` 替换为空 map，
`buildNodeFlowUploadBatch` 在归属查询失败时也直接返回空批次。瞬时数据库异常下，活跃转发会因
不在 `metas` 中被误判为 `orphanServices`，进而提交 `flow_upload_receipt` 返回 `200 ok` 永久
丢弃流量，同时向 Agent 下发 `DeleteService` 删除正在运行的转发服务。

## 修复

- 为 `buildNodeFlowUploadBatchStrict` 返回显式错误，保持内部测试辅助函数兼容。
- `flowUpload` 在 `GetNodeBySecret`、`GetFlowUploadForwardMetas` 或归属查询返回错误时直接返回
  `503 Service Unavailable`，不落库回执、不触发 orphan 清理，保留 Agent 侧 outbox 重试。
- 新增 `TestFlowUploadFailsClosedOnMetadataLookupError` 回归测试验证 503、零删服与零回执。
