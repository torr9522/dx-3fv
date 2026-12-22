# DX3FV-0091：修复 IX full 端口池误报耗尽与跨业务端口分配冲突

## 根因

1. `ixPortCandidates` 在 `full` 池中只返回 1 个候选端口，且 `ixPortAlreadyOwned` 未检查
   `ix_port_lease`，当随机分配或 `next_port` 回绕命中已租端口时，`AllocateIXPorts` 唯一键冲突后
   直接退出循环误报 `port pool has no allocatable resource`；且未判占用就提前写入 `ix_port_resource`。
2. `usedPortSetTx` 检查了 `forward_port`、`chain_tunnel` 和 `peer_share_runtime`，但未纳入活跃/释放中
   的 `ix_port_lease`，导致单端口/隧道转发可能与同节点多端口 IX 路由分配到相同端口。

## 修复

- 在 `ixPortAlreadyOwned` 中补充检查 `active`/`releasing` 状态的 `ix_port_lease`，并在插入
  `ix_port_resource` 之前先校验端口占用。
- 在 `usedPortSetTx` 中将 `active`/`releasing` 状态的 `ix_port_lease.internal_port` 加入已占用集合。
- 新增 `TestFullPoolSkipsAlreadyLeasedPorts` 与 `TestUsedPortSetIncludesActiveIXPortLeases` 回归测试。
