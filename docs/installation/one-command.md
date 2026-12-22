# DX-3FV 一键安装与安全卸载指南（v2.0.0 正式版）

## 一、Panel 一键安装（Debian 12 x86_64）

### 交互式安装

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh)
```

### 无交互自动化安装

```bash
DX3FV_DOMAIN=panel.example.com \
DX3FV_ACME_MODE=production \
DX3FV_ADMIN_MODE=random \
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --non-interactive
```

- 默认安装正式版 `v2.0.0`，从 GitHub Release 下载带显式版本号的发布包并强制执行 SHA256 校验。
- 管理员初始凭据保存在 `/root/.config/dx-3fv/admin.env`（`0600`）。
- 共享网站安全：仅创建/维护 `/etc/caddy/conf.d/dx-3fv.caddy`，Caddy 已运行时优先执行 `systemctl reload caddy` 平滑加载，不修改、不删除、不中断同机其他网站。

## 二、Agent 安装（在线与离线）

### 在线安装（面板内一键复制）

```bash
curl -L https://github.com/torr9522/dx-3fv/releases/download/v2.0.0/install.sh -o ./install.sh && chmod +x ./install.sh && PROXY_ENABLED=false VERSION=v2.0.0 ./install.sh -a <PANEL_DOMAIN> -s <NODE_SECRET>
```

### 离线安装包安装（无法访问 GitHub 的国内节点 / IX 节点）

```bash
bash ./install.sh --package /path/to/dx-3fv-v2.0.0.tar.gz -a <PANEL_DOMAIN> -s <NODE_SECRET>
```

- 若同目录存在 `dx-3fv-v2.0.0.tar.gz.sha256` 将自动校验，也可通过 `--sha256 <file>` 显式指定校验文件。
- 离线模式全程不访问 GitHub，不调用 `apt-get`，仅验证架构（`x86_64`）、本地 CA 证书与 SHA256 校验值后完成原生部署。

## 三、安全卸载

- 保留数据库与配置目录卸载 Panel：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --uninstall
  ```
- 彻底清除 DX-3FV 自身目录与数据库（不影响同机其他网站、Nginx/Caddy 配置或系统服务）：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/main/scripts/install.sh) --uninstall --purge-data
  ```
- 卸载 Agent：
  ```bash
  bash ./install.sh --uninstall
  ```
