# DX-3FV 历史问题脱敏总账（DX3FV-0230 至 DX3FV-0279）

本总账基于仓库真实 Git 提交、Annotated Tag 与脱敏工程记录重建，严格标明每个编号的最终归属状态。

## 一、状态分类图例

- `RETAINED_IN_V2`：已合入 `main` 并保留于正式版 `v2.0.0` / `v2.0.1` / `v2.0.2`。
- `SUPERSEDED_BY_ROUND14B`：原始 Round 14 分支实现，随换机分支整体回滚后，由 Round 14B 纯净测速实现替代。
- `ABANDONED_AND_ROLLED_BACK`：属于永久废弃的服务器永久接管方案，仅保留于历史归档分支，未合入正式版。
- `UNASSIGNED_NUMBER_GAP`：历史上跳号未分配（无对应源码提交）。

## 二、逐项记录表（DX3FV-0230 – DX3FV-0279）

| Issue ID | 轮次 | 状态 | 对应正式版本 / 归档分支 | 摘要（脱敏） |
|---|---|---|---|---|
| `DX3FV-0230` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 被 `DX3FV-0250` 替代 | 初版 Schema 21 与测速专用端口预留 |
| `DX3FV-0231` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 被 `DX3FV-0251` 替代 | 移除隧道延迟诊断遗留默认 Bing 探测 |
| `DX3FV-0232` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 被 `DX3FV-0252` 替代 | 初版原生 Agent TCP 双向测速引擎 |
| `DX3FV-0233` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | 入口与 IX 服务器永久接管及 NAT 重映射（永久废弃） |
| `DX3FV-0234` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 被 `DX3FV-0253` 替代 | 初版主机合并、测速中心与换机前端（换机 UI 已移除） |
| `DX3FV-0235` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 被 `DX3FV-0254` 替代 | 链路测速/延迟入口、业务分组测速入口与监控提示 |
| `DX3FV-0236` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0254` | 多端口页面分组测速快捷按钮接线 |
| `DX3FV-0237` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | 换机状态接口 JSON 请求体解析修复（永久废弃） |
| `DX3FV-0238` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | 空闲主机接管模式校验排除当前任务 ID（永久废弃） |
| `DX3FV-0239` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0252` | 测速优先由 IX 监听与真实 HTTP 409 互斥 |
| `DX3FV-0240` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0253` | `/hosts` 摘要栏布局与 125% 缩放防换行 |
| `DX3FV-0241` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0252` | 测速终态失败/取消立即双端下发 `SpeedtestStop` |
| `DX3FV-0242` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | 空闲主机接管自锁修复（永久废弃） |
| `DX3FV-0243` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | Agent 接管轮换密钥时机修复（永久废弃） |
| `DX3FV-0244` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0253` | `/hosts` NAT 业务 IP 标签 125% 缩放防折行 |
| `DX3FV-0245` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | IX 永久接管残留旧主机 IP 与租约引用（促使废弃换机方案的 P0 缺陷） |
| `DX3FV-0246` | Round 14 | `SUPERSEDED_BY_ROUND14B` | 合入 `DX3FV-0254` | 业务监控总览补全 `activeSpeedtestNodeIds` 与测速提示 |
| `DX3FV-0247` | Round 14 | `ABANDONED_AND_ROLLED_BACK` | 仅存历史归档 | 永久接管未重建预序列化 `ix_route_runtime`（促使废弃换机方案的 P0 缺陷） |
| `DX3FV-0248` | — | `UNASSIGNED_NUMBER_GAP` | 未分配 | Round 14 回滚重编号跳号，无对应代码提交 |
| `DX3FV-0249` | — | `UNASSIGNED_NUMBER_GAP` | 未分配 | Round 14 回滚重编号跳号，无对应代码提交 |
| `DX3FV-0250` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`fde7336`) | 纯净 Schema 21（`round14b-speedtest-only`：仅增 `speedtest_port`/`egress_ip` + 换机库不兼容守卫）与测速端口预留 |
| `DX3FV-0251` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`dee43b4`) | 彻底移除隧道延迟诊断默认第三方 Bing 外网探测 |
| `DX3FV-0252` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`de1e624`) | 原生 Agent 单连接 TCPv4 双向不限速测速、测速端口 API、HTTP 409 互斥与双端即时释放 |
| `DX3FV-0253` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`bb659b9`) | 合并主机管理 (`/hosts`)、链路管理 (`/links`)、测速中心与去 Bing 延迟弹窗（零换机 UI） |
| `DX3FV-0254` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`328624d`) | 隧道行测速/测延迟、三类业务分组测速入口与监控测速提示横幅 |
| `DX3FV-0255` | Round 14B | `RETAINED_IN_V2` | `v2.0.0` (`fa8e9fb`) | 恢复 `/hosts` 行内测速入口并清理残留 `installationId` 字段 |
| `DX3FV-0256` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`4ce0049`) | 过滤已完成软删多端口墓碑、启动清理孤儿运行时、增加退避与中文同步日志 |
| `DX3FV-0257` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`47c86c2`) | 探测每节点并发降至 6、瞬时限流归类 `transient_skip`、新超时清空旧恢复时间 |
| `DX3FV-0258` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`4da92c7`) | WS 浏览器客户端 64 槽有界单写协程隔离、停止广播 `*Response`、追踪 `lastRecvMs` |
| `DX3FV-0259` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`d93f300`) | Agent 测速改为先回 ACK 后延迟 35ms 发流 + Panel 20s 心跳预检与 10s ACK 超时 |
| `DX3FV-0260` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`8e6f266`) | 修复 `/hosts` IX 快捷测速自选同机、新增 WS 心跳计时、持久化错误卡片与宽图表 |
| `DX3FV-0261` | Round 14D | `RETAINED_IN_V2` | `v2.0.0` (`dfd280e`) | 全局探测并发 24→8、`CheckService` 纳入节点信号量、去重节点同步错误日志 |
| `DX3FV-0262` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`488b6a5`) | 全局共享每节点探测信号量 (≤6)、13 写接口优先让路、有界异步队列与 500 目标公平轮转 |
| `DX3FV-0263` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`70da9e1`) | 探测前预捕获 `probeGen` + 单调 `businessConfigVersions` 阻断 `A→B→A` 陈旧覆盖 |
| `DX3FV-0264` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`84b436d`) | Agent 配置写期间动态将 `TcpPing` 并发节流至 ≤4 |
| `DX3FV-0265` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`b642f8a`) | `/hosts` 实时展示在线节点心跳滞后 (>15s) 琥珀色提示 |
| `DX3FV-0266` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`d092dab`) | `/links` 发起测速前对离线或心跳滞后 >15s 端点给出温和提示 |
| `DX3FV-0267` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`d218101`) | 仪表盘 `FlowChartCard` 显式递增 nice Y 轴刻度修复 Recharts 3.1.1 乱序截断 |
| `DX3FV-0268` | Round 14E | `RETAINED_IN_V2` | `v2.0.0` (`2eebc85`) | 细化 `businessHealthList` 暂停/删除态收口同时兼容契约测试合成行 |
| `DX3FV-0269` | Round 15 | `RETAINED_IN_V2` | `v2.0.0` (`6080109`) | 动态化 500 目标健康过期阈值 `effectiveBusinessHealthStaleThreshold` |
| `DX3FV-0270` | Round 15 | `RETAINED_IN_V2` | `v2.0.0` (`0643e62`) | 测速活跃窗口跳过同节点自动健康探测（`transient_skip`） |
| `DX3FV-0271` | Round 15 | `RETAINED_IN_V2` | `v2.0.0` (`7b34351`) | Agent 配置损坏恢复增加 `IsRegular()` 保护防 FIFO 阻塞 |
| `DX3FV-0272` | Round 16 | `RETAINED_IN_V2` | `v2.0.0` (`9d8d605`) | IX 端口池与映射资源全量编辑/删除 UI 及分层依赖守卫 |
| `DX3FV-0273` | Round 16 | `RETAINED_IN_V2` | `v2.0.0` (`f8cfabb`) | 修复全站 HeroUI Checkbox 桥接层 `htmlFor` 文字不可点击 |
| `DX3FV-0274` | Round 16 | `RETAINED_IN_V2` | `v2.0.0` (`034a682`) | 共享 Caddy 零中断 reload、安装失败回滚变量守卫与离线 `--package` Agent 安装 |
| `DX3FV-0275` | Round 16 | `RETAINED_IN_V2` | `v2.0.0` (`920ff7c`) | 补齐开发原生包内 `uninstall-native.sh` 与 `agent-install.sh` |
| `DX3FV-0276` | Round 16 | `RETAINED_IN_V2` | `v2.0.0` (`9706d08`) | `UpdateIXPortPoolGuarded` 支持显式 `status=0` 禁用端口池 |
| `DX3FV-0277` | Round 16 | `RETAINED_IN_V2` | `v2.0.1` (`ce8053b`) | `ixPortPoolUpdate` 兼容前端完整 `IXPortPool` JSON 载荷 (`DisallowUnknownFields`) |
| `DX3FV-0278` | Round 18 | `RETAINED_IN_V2` | `v2.0.2` (`4f1ccbe`) | 统一三类业务强制遵守 `node.Port`、批量占用查询、不连续范围精确校验、主机范围收窄保护与前端动态提示 |
| `DX3FV-0279` | Round 18 | `RETAINED_IN_V2` | `v2.0.2` (`75c89c1`) | `upgrade-native.sh` / `rollback-native.sh` 停服前包结构、架构、磁盘预检与 `FLUX_VERSION` 安全写入 |

## 三、历史资料缺口诚实说明

- `DX3FV-0230` 至 `DX3FV-0279` 共 50 个连续编号中，**48 个均已基于真实 Git 提交与工程证据完整恢复**（其中 31 项保留于 `v2.0.x`，10 项被 Round 14B 洁净实现替代，7 项为已废弃换机分支记录）；仅 **`DX3FV-0248` 与 `DX3FV-0249`（2 项）为历史跳号未分配**，无对应代码或缺失证据。
