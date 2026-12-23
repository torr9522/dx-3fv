# 测试策略与真实验收标准

## 一、自动化测试基线

固定工具链：Go `1.26.11`（三模块 `go.mod` 一致）、Node `22.23.4`、`pnpm 10.28.1`。

```bash
# 后端全量测试 + 合约测试 + 核心并发竞态检查
(cd go-backend && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -p 1 ./...)
(cd go-backend && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./internal/ws/... ./internal/store/repo/...)

# Agent 全量与模式守卫竞态测试
(cd go-gost && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./...)
(cd go-gost/x && GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 go test -race ./socket/...)

# 前端单测、类型检查与生产构建
(cd vite-frontend && node --experimental-strip-types --test src/utils/*.test.ts src/layouts/*.test.ts)
(cd vite-frontend && pnpm exec tsc --noEmit && pnpm run build)

# 脚本语法检查
bash -n scripts/*.sh release/native/*.sh
```

> **注意**：在禁用 IPv6 的开发主机上，`go-gost/x/listener/udp` 中绑定 `[::1]` 的个别子用例可能因环境不支持 IPv6 而失败，必须在报告中如实标明环境限制并由支持 IPv6 的 GitHub Actions CI 完成全量复验，严禁将未通过用例伪报为 PASS。

## 二、真实环境验证与防误判原则

1. **禁止用静默 TCP 连接冒充应用层数据面验收**：
   - 仅 `connect()` 成功不能证明业务转发成功。真实数据面回归必须对单端口、共享真实隧道、多端口执行可区分目标的应用层 Echo（TCP + UDP）及真实加密协议（如 Shadowsocks AEAD / 2022）往返验证。
2. **内存占用评估统一使用 `smaps_rollup` 的 `PSS` + `RSS`**：
   - 单纯对比 `RSS` 容易受共享内存页与 Go 运行时 GC 周期误导；观测 Agent（尤其是 `normal` 与 `landing` 模式对比）及 Panel 资源时，应同时采集 `/proc/<pid>/smaps_rollup` 的 `Pss`、`Rss`、文件描述符数 `FD`、监听端口数与 CPU 占用。
3. **测速中心同源同目标校准与端口释放核验**：
   - 验证原生 TCP 双向测速时，需区分正向/反向真实方向语义，并与同源同目标的独立基准链路（如 `iperf3`）对照校准；每次测速结束、手动停止或节点离线后，必须检查监听节点不再残留测速端口监听，且业务流量统计未增加。
4. **混合版本兼容性验收**：
   - 发版前必须覆盖「新版 Panel + 既有旧版 `v2.0.1` `normal` Agent + 新版 `v2.0.3` `landing` Agent」组合，确认升级 Panel 期间既有 `normal` Agent 无需重启/重装且业务正常。
5. **端口边界实机验证**：
   - 设置测试入口主机允许端口为 `10001-65535` 时，必须在实机直接验证边界 `10000`（拒绝）、`10001`（允许）、`65535`（允许）、不连续范围空洞端口（拒绝）以及落地低端口 `80`/`443`（允许），不得仅以 `9999` 代替 `10000`。

## 三、真实浏览器验收标准

- 使用真实 Chromium（Playwright）覆盖桌面常见视口：`1280×720`（展开与收起侧栏）、`1366×768`、`1440×900`、`1600×900`、`1920×1080` 及移动端窄屏，执行真实点击、填写、保存、刷新、编辑与删除。
- 严格核查：`consoleErrors == 0`、`pageErrors == 0`、`http5xx == 0`、主机管理列表零横向溢出（`scrollWidth <= clientWidth`）与 6 个操作按钮零裁切、中文提示准确且保存失败时保留表单输入。
- 禁止通过直接修改数据库或仅调 API 成功来冒充浏览器真人操作通过；禁止为了追求全绿而修改产品断言或删除有效测试。

## 四、后台任务回收纪律

- 每次测试或构建任务结束前，必须清点并回收所有本轮临时后台任务（临时 SSH、端口转发、测试回显服务、Playwright/Chromium、临时 Panel/Agent 实例与临时凭据文件），禁止遗留僵死进程或临时监听；严禁无差别杀进程影响正常服务。
