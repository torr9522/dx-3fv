# DX-3FV 工程知识库与交接手册（v2.0.0）

本文档旨在确保任何新接手的开发者或 AI 无需依赖私有历史对话，即可完整理解 DX-3FV 的产品定位、系统架构、源码目录、核心设计决策、数据库模型与发布/维护流程。

## 1. 项目定位与冻结边界

- **产品定位**：面向个人自用（单管理员、不开放注册、不经营商业转发）的轻量级 IPv4 转发管理面板与原生 Agent 体系，重点服务于“多台入口前置 + 低配置 NAT/IX 中转 + 海外落地”的长期稳定运行场景。
- **核心优先级**：真实 TCP/UDP 转发稳定 > 数据/端口/租约一致性 > Agent/GOST 低资源长期稳定 > 精准监控与排障 > 日常在线修改落地便捷。
- **永久放弃方向（禁止重新引入）**：
  1. **服务器更换 / 永久接管 / 自动主机迁移**：因涉及深层多表状态机与跨节点租约一致风险，已永久废弃；节点硬件损坏时采用记录业务、清理旧资源、重建分组与业务的方式恢复。
  2. **国内外第三方外部测速 / 公共测速节点**：已永久取消；测速中心仅提供自有受管主机之间的原生单连接 TCPv4 双向测速。
  3. **广州前置业务转发 TLS**：业务转发通道禁止使用 TLS/MTLS/WSS/MWSS，仅允许 TCP、TCP+UDP 与非 TLS Authenticated Relay（Panel 管理面 HTTPS 与 Agent 管理通道正常使用 TLS）。

## 2. 系统总体架构与源码树

```text
dx-3fv/
├── go-backend/                  # Go 原生 Panel 后端（单二进制 dx-3fv-paneld）
│   ├── cmd/paneld/              # 主入口
│   ├── internal/http/handler/   # HTTP API、WS 调度、三类业务、业务健康监控、测速中心
│   │   ├── business_health.go   # 60s 公平轮转自动探测、共享每节点限流(≤6)、写让路、版本防旧覆盖、动态 stale
│   │   ├── business_monitor.go  # 业务监控总览与 7 天故障工单查询
│   │   ├── speedtest.go         # 原生双向 TCP 测速调度与单任务并发锁
│   │   ├── mutations.go         # 节点/隧道/转发增删改与 Agent 安装命令生成
│   │   └── ix_port_*.go / ix_route_*.go # IX 端口池、租约、多端口转发编排
│   ├── internal/ws/             # Agent WebSocket 管理通道（单写、代际隔离、请求序号）
│   ├── internal/store/          # SQLite WAL 仓储层与 Schema 21 迁移/校验
│   └── tests/contract/          # 发布/契约/权限/清理回归测试
├── go-gost/                     # 原生转发 Agent（基于 GOST v3 封装，dx-3fv-agent）
│   └── x/socket/                # WS 控制客户端、配置恢复、TCPPing 写让路节流(≤4)、原生测速执行器
├── vite-frontend/               # React + TypeScript + Vite 前端静态资源
│   └── src/pages/               # dashboard / node(主机管理) / links(链路管理) / forward(单口/隧道) / multiport / business-monitor / speedtest / ix-ports / config
├── release/native/              # systemd 单元、Caddy 模板、install/upgrade/rollback/uninstall 原生脚本
├── scripts/                     # install.sh（一键安装/卸载）、agent-install.sh、build-native-release.sh
└── docs/                        # 架构、安装、数据库、运维、发布与历史 Issue 文档
```

## 3. 三类核心业务模型

| 业务类型 | 路由页面 | 网络拓扑 | 端口与租约机制 | 典型用途 |
|---|---|---|---|---|
| **单端口转发** | `/single-forward` | 入口前置 → 目标落地 | 入口节点自动或手动分配单端口，分组协议统一继承，一条业务单落地 | 直连型单一落地转发 |
| **共享隧道转发** | `/links` + `/tunnel-forward` | 入口前置 → 真实隧道（IX 固定端口）→ 目标落地 | 多条隧道业务共享同一真实隧道及其 IX 固定端口；三层生命周期删除保护（业务→分组→真实隧道） | 节省 NAT/IX 端口的复用中转 |
| **多端口转发** | `/multiport` | 入口前置 → 独立 IX 端口 → 目标落地 | 每条业务绑定独立 `ix_port_lease` 租约，入口与 IX 双端同时下发与清理 | 独立端口、独立诊断的精细化中转 |

## 4. 关键工程与可靠性设计

1. **在线修改落地安全**：仅改名称不中断长连接；改目标地址时保持入口端口不变，关闭旧 TCP 连接并切至新目标，旧目标宕机也可直接热切；暂停态编辑严格保持暂停不误拉起。
2. **并发控制与写操作优先**：
   - Panel 端全局共享每节点探测信号量（每节点 ≤6）、非重叠巡检锁、64 槽有界异步触发队列；
   - 用户配置写操作（13 个写接口）触发全局 `activeConfigActions` 让路（自动探测工作池缩容至 ≤2）；Agent 端 `mutationPending` 写命令排队期间自动将 `TcpPing` 并发节流至 ≤4。
   - 500 业务规模下按 `48～120` 动态批量游标公平轮转，零饥饿。
3. **防陈旧探测覆盖与防误报**：
   - 探测开始前预捕获单调 `probeGen` 并校验 `businessConfigVersions`（业务/隧道级版本号），彻底阻断 `A→B→A` 快速切换后的在途旧结果污染；
   - 2-strike 防抖（单次失败进 `degraded`，连续 2 次进 `timeout` 并建工单）；
   - 节点正在运行测速时后台自动探测自动 `transient_skip`，避免带宽打满触发虚假降级；
   - 动态过期阈值（`effectiveBusinessHealthStaleThreshold`）：常规规模 180s、500 业务轮转自动放宽至 `(rounds+2)*60s`，既不误报过期，也杜绝长期跳过检测导致的“假绿”。
4. **原生测速中心**：仅限自有受管主机之间、单连接 TCPv4、双向连续测量、3/5/10/15s 可选、独立测速专用端口、空闲时严格零监听、不计入业务流量统计、不保存历史记录。
5. **Agent 离线韧性**：Panel 暂时离线期间，Agent 已下发并持久化到 `gost.json` 的业务继续转发；Panel 恢复后 Agent 自动重连同步，无重复规则与配置风暴。

## 5. 数据库与兼容性（Schema 21）

- 引擎：SQLite（WAL 模式、`PRAGMA foreign_keys = ON`、`0600` 文件权限）。
- 当前 Schema：`21`（`flavor=round14b-speedtest-only`）。
- 明确拒绝启动包含已废弃归档表 `node_takeover_task` 的不兼容实验库，保护数据边界。
- 备份规范：使用 `sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup <dest>"` 执行在线一致性热备，并核验 `PRAGMA integrity_check` 与 `PRAGMA foreign_key_check`。

## 6. 开发、测试、构建与发布流程

- **后端单测与竞态**：`cd go-backend && go test -p 1 ./... && go test -p 1 -parallel 1 ./tests/contract && go test -race ./internal/http/handler ./internal/ws`
- **Agent 单测与竞态**：`cd go-gost && go test ./... && cd x && go test -race ./socket/...`
- **前端构建与单测**：`cd vite-frontend && pnpm install --frozen-lockfile && pnpm run build && node --test $(find src -name '*.test.ts' | sort)`
- **原生发布包构建**：在已打 Annotated Tag（如 `v2.0.0`）且工作区干净的提交上运行 `bash scripts/build-native-release.sh v2.0.0`，输出 `dx-3fv-<ver>.tar.gz`、`.sha256`、`install.sh`（Agent 引导脚本）及源码归档。
- **版本规范**：自 `v2.0.0` 起永久取消 RC / Beta / Alpha / Prerelease 预发布，所有对外版本均为正式版；严格按十进制补丁位递增（`v2.0.0` → `v2.0.1` → … → `v2.0.9` → `v2.1.0`，禁止使用 `v2.0.10`，禁止移动或覆盖已发布的 Tag 与 Release）。

## 7. 关键演进摘要

从早期 Flux Panel / FLVX 底座出发，DX-3FV 在 v1.0.x → v2.0.0 演进中依次完成了：原生 Go+SQLite+Caddy 非 Docker 部署、三类业务与 IX 端口租约模型、IPv4-only 与零业务 TLS 约束、个人模式精简与中文节点日志、统一业务健康监控与 7 天故障记录、主机/链路管理合并改版、原生双向 TCP 测速中心、参考 ForwardX/FLVX 后的并发与写操作优先重构，以及全面脱敏与 GitHub 独立一键安装闭环。
