# DX-3FV v2.0.1 正式发布说明

- **版本性质**：正式稳定补丁版（`Latest`，按十进制补丁位规范由 `v2.0.0` 递增）
- **数据库 Schema**：`21`（`flavor=round14b-speedtest-only`，与 `v2.0.0` 完全兼容，无需数据库迁移）
- **支持平台**：Debian 12 `x86_64 / amd64`

## 修复内容（相对 v2.0.0）

- **DX3FV-0277（IX 端口池在线编辑解码修复）**：修复 `POST /api/v1/ix-port/pool/update` 在接收前端完整 `IXPortPool` 对象（包含 `nodeId`、`kind`、`nextPort`、`createdTime`、`updatedTime` 字段）时被严格 JSON 解码器拒绝并返回 `请求参数错误` 的回归缺陷，同时完整保留显式 `status=0` 禁用与省略 `status` 保持原状态的能力。
- **回归测试补强**：新增 `TestDX3FV0277IXPortPoolUpdateAcceptsFullFrontendPayloadAndOptionalStatus` HTTP 路由级回归测试，并在全新独立服务器上对公开下载的 `v2.0.1` 正式制品完成全量真实浏览器与数据面验收。

## 升级与兼容性说明

- 完整继承 `v2.0.0` 全部功能、永久排除策略（无服务器更换/永久接管、无外部测速、广州前置零业务 TLS）及 Schema 21 数据格式。
- 历史发布 `v2.0.0` 保持原样不覆盖；推荐新部署与生产迁移直接使用本版 `v2.0.1`。
