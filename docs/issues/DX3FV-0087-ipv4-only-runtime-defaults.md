# DX3FV-0087：收敛 DX-3FV 的 IPv4-only 运行默认值

## 审计结论

生产 Panel 已监听 `127.0.0.1`，五节点未配置 IPv6 地址，Agent/GOST 的活动 Listener、
连接和全部生产 Runtime 均使用 IPv4。新建 Node、Forward、Tunnel 和多端口 Route 的
API 也已拒绝 IPv6，并要求域名具有 A 记录。

剩余缺口是默认 Panel 地址仍可双栈监听、正式 systemd unit 允许 `AF_INET6`，以及
探测目标为域名时 Agent 可能自行解析 A/AAAA。共享 Caddy、SSH 和宿主机内核不能在
多项目生产机上未经依赖审计全局修改。

## 修复

- Panel 无显式配置时监听 `127.0.0.1:6365`；容器场景显式监听 IPv4 wildcard。
- Panel 和 Agent 正式 systemd unit 使用 `RestrictAddressFamilies=AF_UNIX AF_INET`。
- Panel 在下发 `TcpPing` 前将目标固定解析为 IPv4 A 记录，自动与手动探测均不能
  切换到 AAAA。
- 多端口 Runtime 创建时把 IX 和 Landing 域名固定解析为 IPv4 数字地址。
- 遗留 `[::]` 节点记录只用于兼容读取，本地业务入口探测固定使用 `127.0.0.1`；新
  Listener 继续只允许 IPv4。

## 生产安全边界

生产宿主机同时承载其他网站、Stalwart、共享 Caddy 和 SSH。系统级禁用 IPv6 会改变
这些服务的地址族条件，因此本次只应用 DX-3FV 专属限制，不写全局 sysctl、不修改
共享 Caddy、不删除 DNS 记录。独立新服务器恢复文档提供依赖审计后的系统级禁用步骤。
