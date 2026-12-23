# AGENTS — DX-3FV 工程接手与开发规范

DX-3FV 是个人自用的 IPv4 流量转发管理面板与原生 Agent 体系（Go 原生 Panel + React/Vite 前端 + 定制 GOST v3 单二进制双模式 Agent，SQLite WAL / PostgreSQL）。

## 无上下文接手必读顺序

任何新开启的 AI 或开发者会话在修改代码前，**必须依次阅读**：
1. [CURRENT_BASELINE.md](./CURRENT_BASELINE.md)
2. 本文档 `AGENTS.md`
3. [docs/development/START-HERE.md](./docs/development/START-HERE.md)
4. [docs/development/SKILL-TREE.md](./docs/development/SKILL-TREE.md)
5. [docs/dx-3fv/KNOWLEDGE-BASE.md](./docs/dx-3fv/KNOWLEDGE-BASE.md)
6. 任务对应模块的源码、`docs/database/migrations.md`、`docs/history/pitfalls-and-decisions.md` 与 `docs/issues/`

禁止仅凭历史聊天摘要修改代码；历史 Issue 与旧 Release Notes 为时间点证据，禁止回写篡改。

## 仓库结构

| 目录 | 职责 | 入口 |
|---|---|---|
| `go-backend/` | Panel 控制面（Go + GORM + SQLite WAL / PostgreSQL） | `cmd/paneld/main.go` |
| `go-gost/` | 转发数据面与单二进制双模式 Agent（`normal` / `landing`） | `main.go`, `config.go` |
| `go-gost/x/` | 协议 Handler / Dialer / Listener / Socket 控制通道（独立模块） | `go-gost/go.mod` `replace => ./x` |
| `vite-frontend/` | React 管理前端（shadcn bridge + Tailwind v4） | `src/App.tsx` |
| `release/native/` | 原生 systemd / Caddy / 安装 / 升级 / 回退 / 卸载脚本 | `upgrade-native.sh` |
| `scripts/` | 一键安装器、离线 Agent 安装器、正式/内部构建脚本 | `install.sh`, `agent-install.sh`, `build-native-release.sh` |

## 常用开发与验证命令

```bash
# 后端单测、竞态检查与全量验证（Go 1.26.11）
(cd go-backend && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./internal/ws/... ./internal/store/repo/...)
(cd go-backend && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -p 1 ./...)

# Agent 与模式守卫回归测试
(cd go-gost && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./...)
(cd go-gost/x && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./socket/...)

# 前端单测、TypeScript 检查与生产构建
(cd vite-frontend && node --experimental-strip-types --test src/utils/*.test.ts src/layouts/*.test.ts)
(cd vite-frontend && pnpm exec tsc --noEmit && pnpm run build)

# 原生制品构建（内部验证 vs 正式发布）
bash scripts/build-native-dev.sh dev-local-test ./build/dev-releases
bash scripts/build-native-release.sh vX.Y.Z ./build/releases
```

## 核心编码与运行约定

- **认证头**：`Authorization` 传裸 JWT，**不要加 `Bearer ` 前缀**。
- **统一 API 响应**：`{code, msg, data, ts}`，`code == 0` 表示成功。
- **前端组件**：统一从 `src/shadcn-bridge/heroui/*` 导入；`globals.css` 必须保留 `tailwind-theme.pcss` 导入；主机管理列表需保持 `1280×720` 与 `1366×768` 零横向滚动与按钮零裁切。
- **数据库访问**：Handler 通过 `Repository` 方法访问数据库；所有 GORM 模型必须显式定义 `TableName()`；禁止使用 SQLite 不兼容的 `type:jsonb` / `type:serial`。
- **端口资源强一致**：所有端口分配、占用核验与主机端口范围修改必须在 `lockPortAllocationTx` 写锁内执行，且以主机自身 `node.Port` 为权威允许范围；禁止非落地本地主机置空端口范围静默放宽，禁止限制落地低端口或 IX NAT 端口。
- **落地角色与轻量模式边界**：`landing` 节点严禁进入转发业务、自动业务巡检与历史指标落库；单二进制 Agent 的 `landing` 模式必须跳过 GOST 转发运行时初始化并保留 `.agent-mode` 防误降级与本地命令白名单。
- **固定工具链版本**：Go `1.26.11`（三模块 `go.mod` 一致，勿用 `1.27.0–1.27.3`）；Node `22.23.4`（`.node-version`）；`pnpm 10.28.1`。

## 永久项目红线（严禁违背）

1. **版本发布制度**：永久取消新的公开 RC / Alpha / Beta / Preview / GitHub Prerelease。所有正式发版严格十进位递增（`v2.0.1 -> v2.0.2 -> v2.0.3 -> ... -> v2.0.9 -> v2.1.0`，禁止 `v2.0.10`）；禁止覆盖已发布正式版本或移动 Tag；禁止 `force push`；纯文档修订可单独提交文档 Commit，无需单独发版。
2. **永久废弃功能（禁止重新引入）**：服务器自动更换 / 永久接管 / 自动主机迁移（含 `node_takeover_task`）、第三方国内外外部测速、公共测速节点、UDP 测速、新增商业化多用户复杂功能、广州业务转发 TLS、无必要后台常驻服务。
3. **运维与开发机治理边界**：所有源码修改、构建与成果归档仅在唯一永久开发构建机完成，不在生产机或临时测试机存放唯一源码；任务收尾前必须清点并回收所有临时后台任务、SSH 转发与临时凭据；共享多站点服务器严禁卸载共享 Caddy 或覆盖已有域名配置；公开仓库严禁出现真实生产/测试 IP、域名、密码、Secret、`.env`、私钥、machine-id 或未脱敏内部报告。
