# DX-3FV

轻量、稳定、个人自用导向的原生转发管理面板与 Agent 体系（基于 Go + SQLite WAL + React + GOST v3 + Caddy）。

## 核心功能

- **三类转发业务**：单端口转发、共享真实隧道转发、多端口独立 IX 转发，统一支持 `TCP` 与 `TCP+UDP`（IPv4 优先，业务转发零 TLS）。
- **在线热改与隔离**：运行中直接更换落地 IP/端口，入口端口保持不变，仅改名称不中断长连接，暂停态编辑不误恢复。
- **主机与链路管理**：节点角色（前置/IX）筛选、心跳滞后实时提示、中文节点事件日志、真实隧道固定 IX 端口保护与链路延迟诊断。
- **业务健康监控**：60 秒公平轮转探测、写操作优先让路、2-strike 防抖、7 天故障事件记录与自动恢复。
- **原生测速中心**：自有受管主机之间的单连接双向 TCPv4 测速（3/5/10/15 秒），独立临时测速端口，空闲零监听、流量完全隔离。
- **IX 端口资源管理**：支持端口池与端口映射完整增删改查、保留端口避让、租约/业务/隧道/测速/SSH 多层删除保护与防误删校验。

## 系统要求

- **Panel 服务器**：Debian 12（Bookworm），`x86_64 / amd64`，≥ 512 MiB 内存，≥ 512 MiB 可用磁盘，已解析到本机的独立域名（Caddy 自动签发 HTTPS；与同机其他 Caddy 网站安全共存，安装/卸载/升级优先平滑 reload）。
- **Agent 节点**：Linux `x86_64 / amd64`（推荐 Debian 12），具备有效系统 CA 证书包；支持在线安装，也支持在无法访问 GitHub 的服务器上使用本地离线安装包 `--package` 零外网安装。

## 快速安装（v2.0.2 正式版）

### 1. 一键安装 Panel（Debian 12 amd64）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh)
```

无交互自动化安装示例（请替换为您的实际域名）：

```bash
DX3FV_DOMAIN=panel.example.com \
DX3FV_ACME_MODE=production \
DX3FV_ADMIN_MODE=random \
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --non-interactive
```

安装完成后会输出访问地址与初始管理员凭据，并保存在 `/root/.config/dx-3fv/admin.env`（权限 `0600`）。

### 2. 安装 Agent 节点

**在线安装（可访问 GitHub）：**

1. 登录面板 → 进入 **主机管理** → 点击 **新增主机**（选择角色 `入口前置` 或 `IX中转`）。
2. 在主机列表点击 **安装命令** 复制一键命令，在目标节点以 `root` 执行即可。
3. 命令会从 GitHub Release 自动下载对应版本 `install.sh` 与发布包并校验 SHA256，安装完成后节点自动上线。

**离线安装（适用于国内前置 / IX 等无法访问 GitHub 的节点）：**

将已下载并校验的 `dx-3fv-v2.0.2.tar.gz`、`dx-3fv-v2.0.2.tar.gz.sha256` 与 `install.sh` 上传至目标节点后执行：

```bash
bash ./install.sh --package ./dx-3fv-v2.0.2.tar.gz -a <PANEL_DOMAIN> -s <NODE_SECRET>
```

离线安装全程不访问 GitHub、不调用 `apt-get`，强制执行本地 SHA256 校验，校验失败自动中止。

### 3. 初次使用建议顺序

1. 在 **主机管理** 添加入口前置节点与 IX 节点并完成 Agent 上线。
2. 如需使用多端口转发或共享隧道自动分配端口，先在 **IX 端口** 创建 IX 端口池并登记 NAT 端口映射。
3. 如需共享隧道复用 IX 端口，在 **链路管理** 新建真实隧道。
4. 按需在 **单端口转发** / **隧道转发** / **多端口转发** 创建分组并添加业务。

## 升级、备份与卸载

- **数据库热备**：`sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup /root/dx-3fv-backup.db"`
- **保留数据卸载 Panel**：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --uninstall
  ```
- **彻底卸载 Panel（含清理数据目录，不影响其他网站与系统服务）**：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --uninstall --purge-data
  ```
- **卸载 Agent**：`bash ./install.sh --uninstall`

## 版本演进规范

- 自 `v2.0.0` 起永久取消 RC / Beta / Alpha / Prerelease 预发布，所有对外版本均为经完整验证的正式版。
- 版本号按严格十进制补丁位递增：`v2.0.0` → `v2.0.1` → … → `v2.0.9` → `v2.1.0`（不使用 `v2.0.10`，不覆盖已发布 Tag 与 Release）。

## 文档与工程知识库（支持零聊天上下文独立二开）

- 未来开发者与 AI 无上下文接手指南：[docs/development/START-HERE.md](docs/development/START-HERE.md)
- 完整工程架构与 36 项源码导航手册：[docs/dx-3fv/KNOWLEDGE-BASE.md](docs/dx-3fv/KNOWLEDGE-BASE.md)
- 完整项目开发时间线与变更日志：[docs/history/development-timeline.md](docs/history/development-timeline.md)、[CHANGELOG.md](CHANGELOG.md)
- 数据库 Schema 0–21 演进与状态维护：[docs/database/migrations.md](docs/database/migrations.md)
- 历史 30 项踩坑与永久产品决策：[docs/history/pitfalls-and-decisions.md](docs/history/pitfalls-and-decisions.md)
- 历史问题索引与脱敏总账（0230–0279）：[docs/issues/README.md](docs/issues/README.md)、[docs/issues/DX3FV-0230-to-0279-ledger.md](docs/issues/DX3FV-0230-to-0279-ledger.md)
- 原生保留数据升级与回退手册：[docs/upgrade/native.md](docs/upgrade/native.md)
- 一键安装与原生部署文档：[docs/installation/one-command.md](docs/installation/one-command.md)、[docs/installation/native.md](docs/installation/native.md)
- v2.0.2 正式发布说明：[docs/release/release-notes-v2.0.2.md](docs/release/release-notes-v2.0.2.md)（历史：[v2.0.1](docs/release/release-notes-v2.0.1.md) / [v2.0.0](docs/release/release-notes-v2.0.0.md)）
- 当前基线与 AI 开发规范：[CURRENT_BASELINE.md](CURRENT_BASELINE.md)、[AGENTS.md](AGENTS.md)
