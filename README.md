# DX-3FV

轻量、稳定、个人自用导向的原生转发管理面板与 Agent 体系（基于 Go + SQLite WAL + React + GOST v3 + Caddy）。

## 核心功能

- **三类转发业务**：单端口转发、共享真实隧道转发、多端口独立 IX 转发，统一支持 `TCP` 与 `TCP+UDP`（IPv4 优先，业务转发零 TLS）。
- **在线热改与隔离**：运行中直接更换落地 IP/端口，入口端口保持不变，仅改名称不中断长连接，暂停态编辑不误恢复。
- **主机与链路管理**：节点角色（前置/IX）筛选、心跳滞后实时提示、中文节点事件日志、真实隧道固定 IX 端口保护与链路延迟诊断。
- **业务健康监控**：60 秒公平轮转探测、写操作优先让路、2-strike 防抖、7 天故障事件记录与自动恢复。
- **原生测速中心**：自有受管主机之间的单连接双向 TCPv4 测速（3/5/10/15 秒），独立临时测速端口，空闲零监听、流量完全隔离。
- **IX 端口资源管理**：端口池范围、保留端口避让、租约生命周期与删除保护。

## 系统要求

- **Panel 服务器**：Debian 12（Bookworm），`x86_64 / amd64`，≥ 512 MiB 内存，≥ 512 MiB 可用磁盘，已解析到本机的独立域名（Caddy 自动签发 HTTPS）。
- **Agent 节点**：Linux `x86_64 / amd64`（推荐 Debian 12），具备有效系统 CA 证书包。

## 快速安装（v2.0.0-rc.1 候选版）

> **注意**：当前为 `v2.0.0-rc.1` 候选验证版本；旧正式稳定版 `v1.0.12` 继续保留在仓库 `main` 分支与历史 Release 中。

### 1. 一键安装 Panel（Debian 12 amd64）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --version v2.0.0-rc.1
```

无交互自动化安装示例（请替换为您的实际域名）：

```bash
DX3FV_DOMAIN=panel.example.com \
DX3FV_ACME_MODE=production \
DX3FV_ADMIN_MODE=random \
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --version v2.0.0-rc.1 --non-interactive
```

安装完成后会输出访问地址与初始管理员凭据，并保存在 `/root/.config/dx-3fv/admin.env`（权限 `0600`）。

### 2. 安装 Agent 节点

1. 登录面板 → 进入 **主机管理** → 点击 **新增主机**（选择角色 `入口前置` 或 `IX中转`）。
2. 在主机列表点击 **安装命令** 复制一键命令，在目标节点以 `root` 执行即可。
3. 命令会从 GitHub Release 自动下载对应版本 `install.sh` 与发布包并校验 SHA256，安装完成后节点自动上线。

### 3. 初次使用建议顺序

1. 在 **主机管理** 添加入口前置节点与 IX 节点并完成 Agent 上线。
2. 如需使用多端口转发或共享隧道自动分配端口，先在 **IX 端口** 创建 IX 端口池。
3. 如需共享隧道复用 IX 端口，在 **链路管理** 新建真实隧道。
4. 按需在 **单端口转发** / **隧道转发** / **多端口转发** 创建分组并添加业务。

## 升级、备份与卸载

- **数据库热备**：`sqlite3 /var/lib/dx-3fv/dx-3fv.db ".backup /root/dx-3fv-backup.db"`
- **保留数据卸载 Panel**：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --uninstall
  ```
- **彻底卸载 Panel（含清理数据目录，不影响其他网站与系统服务）**：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --uninstall --purge-data
  ```
- **卸载 Agent**：`VERSION=v2.0.0-rc.1 bash ./install.sh --uninstall`

## 文档与工程知识库

- 完整工程架构与维护交接手册：[docs/dx-3fv/KNOWLEDGE-BASE.md](docs/dx-3fv/KNOWLEDGE-BASE.md)
- 一键安装与原生部署文档：[docs/installation/one-command.md](docs/installation/one-command.md)、[docs/installation/native.md](docs/installation/native.md)
- v2.0.0-rc.1 候选发布说明：[docs/release/release-notes-v2.0.0-rc.1.md](docs/release/release-notes-v2.0.0-rc.1.md)

## 上游来源与开源许可

DX-3FV 源自开源转发面板底座（Flux Panel / FLVX）并封装 GOST v3 转发核心进行个人自用工程化重构。项目保留全部上游著作权与许可声明，详见 [LICENSE](LICENSE)、[LICENSE-APACHE](LICENSE-APACHE)、[NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
