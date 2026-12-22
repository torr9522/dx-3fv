# DX-3FV 一键安装与卸载说明

## Panel 候选版一键安装（Debian 12 amd64）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --version v2.0.0-rc.1
```

脚本会自动执行：
1. 系统、架构、内存、磁盘、端口（`80`/`443`/`17365`）与域名 DNS 预检；
2. 安装必要基础依赖（`ca-certificates`、`curl`、`caddy`、`jq`、`openssl`、`sqlite3`、`tar`、`gzip`、`iproute2`）；
3. 从 GitHub Release 下载指定版本安装包与 `.sha256` 校验文件，校验失败立即中止；
4. 安装 `/opt/dx-3fv`、初始化 Schema 21 数据库、生成 `0600` 权限管理员凭据 `/root/.config/dx-3fv/admin.env`；
5. 配置 Caddy 独立站点文件 `/etc/caddy/conf.d/dx-3fv.caddy` 并等待 HTTPS 就绪。

## Agent 一键安装

在面板 **主机管理** 中新增主机后点击 **安装命令** 复制并在目标节点执行：

```bash
curl -L https://github.com/torr9522/dx-3fv/releases/download/v2.0.0-rc.1/install.sh -o ./install.sh && chmod +x ./install.sh && PROXY_ENABLED=false VERSION=v2.0.0-rc.1 ./install.sh -a <PANEL_DOMAIN> -s <NODE_SECRET>
```

## 安全卸载（仅清理 DX-3FV 自身资产）

- 保留数据库目录：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --uninstall
  ```
- 彻底清理数据目录：
  ```bash
  bash <(curl -fsSL https://raw.githubusercontent.com/torr9522/dx-3fv/v2.0.0-rc.1/scripts/install.sh) --uninstall --purge-data
  ```
卸载脚本仅清理 `dx-3fv-panel.service`、`/etc/caddy/conf.d/dx-3fv.caddy` 与 `/opt/dx-3fv` 等 DX-3FV 自身资产，不会删除其他站点配置或无关服务。
