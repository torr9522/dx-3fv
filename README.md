# DX-3FV

轻量、稳定、个人自用导向的原生转发管理面板与 Agent 体系（基于 Go + SQLite WAL + React + GOST v3 + Caddy）。

## 核心功能

- **三类转发业务**：单端口转发、共享真实隧道转发、多端口独立 IX 转发，统一支持 `TCP` 与 `TCP+UDP`（IPv4 优先，业务转发零 TLS）。
- **在线热改与隔离**：运行中直接更换落地 IP/端口，入口端口保持不变，仅改名称不中断长连接，暂停态编辑不误恢复。
- **主机与角色管理**：支持「前置 / IX / 落地」三类角色筛选、心跳滞后实时提示、中文节点日志弹窗，以及 `1280×720` 以上视口零横向滚动响应式主机列表。
- **单二进制 Agent 轻量落地模式**：复用同一个 `dx-3fv-agent` 二进制，通过 `AGENT_MODE=landing` 在受管海外落地机以轻量模式运行（跳过 GOST 转发运行时、每 15 秒内存级实时资源采集、空闲零转发监听、双侧拒绝转发配置指令）。
- **统一端口策略与租约治理**：以每台入口主机自身的 `node.Port` 允许范围为唯一权威边界（支持多段不连续范围），通过共享写锁与端口租约机制防止端口越界、冲突与过早重分配。
- **原生自有主机 TCP 双向测速**：支持全部 6 类自有受管主机组合（`前置 ↔ IX`、`前置 ↔ 落地`、`IX ↔ 落地`、`前置 ↔ 前置`、`IX ↔ IX`、`落地 ↔ 落地`）按需临时监听测速，不依赖第三方公网节点、不计入业务流量。
- **独立业务监控与自动巡检**：60 秒轻量化自动 TCP 链路健康探测与手动三段诊断，当前健康状态与 7 天历史故障工单分离（落地主机不参与转发业务巡检）。
- **原生轻量与保留数据升级**：单机 Go 原生二进制 + SQLite WAL + systemd + Caddy 独立配置，支持停服前安全预检、保留数据原子升级与一键回退；`Panel v2.0.5` 保持与既有 `Agent v2.0.1` / `v2.0.2` / `v2.0.3` 混合版本兼容。

## 当前正式版本

- **最新正式版**：`v2.0.5`（详见 [CURRENT_BASELINE.md](./CURRENT_BASELINE.md) 与 [docs/release/release-notes-v2.0.5.md](./docs/release/release-notes-v2.0.5.md)）
- **支持平台**：Debian 12 `x86_64`（Panel 与 Agent 均提供官方原生正式包及 SHA256 校验）

## 快速安装（Debian 12）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh)
```

详细交互/无交互安装、国内节点离线安装包部署、`landing` 轻量模式安装及安全卸载说明请查阅：[docs/installation/one-command.md](./docs/installation/one-command.md)。

## 保留数据升级（从 v2.0.1 / v2.0.2 / v2.0.3 / v2.0.4 升级至 v2.0.5）

```bash
tar -xzf dx-3fv-v2.0.5.tar.gz
cd dx-3fv-v2.0.5
sha256sum -c SHA256SUMS
sudo ./scripts/upgrade-native.sh "$PWD"
```

详细升级、回退与备份校验步骤见：[docs/upgrade/native.md](./docs/upgrade/native.md)。

## 文档与无上下文二开入口

- **接手必读**：[CURRENT_BASELINE.md](./CURRENT_BASELINE.md) -> [AGENTS.md](./AGENTS.md) -> [docs/development/START-HERE.md](./docs/development/START-HERE.md)
- **完整技能树（24 节）**：[docs/development/SKILL-TREE.md](./docs/development/SKILL-TREE.md)
- **项目知识库**：[docs/dx-3fv/KNOWLEDGE-BASE.md](./docs/dx-3fv/KNOWLEDGE-BASE.md)
- **开发时间线与踩坑决策**：[docs/history/development-timeline.md](./docs/history/development-timeline.md)、[docs/history/pitfalls-and-decisions.md](./docs/history/pitfalls-and-decisions.md)
- **数据库 Schema 演进（0–21）**：[docs/database/migrations.md](./docs/database/migrations.md)
- **历史问题总账**：[docs/issues/README.md](./docs/issues/README.md)
- **测试与验收标准**：[docs/development/testing.md](./docs/development/testing.md)

## 项目定位与永久边界

DX-3FV 定位为个人自用转发管理面板，刻意不追求复杂商业化功能。以下方向已永久冻结不再开发：服务器自动更换/永久接管/自动主机迁移、第三方国内外公网测速、UDP 测速、广州业务转发 TLS、商业化多用户/套餐/计费体系以及无必要后台常驻服务。

## 许可与致谢

本项目基于开源社区组件二次开发，完整第三方声明见 [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md)，安全披露说明见 [SECURITY.md](./SECURITY.md)。
