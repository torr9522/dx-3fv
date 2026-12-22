# DX3FV-0129: Label direct forwards as 单端口直连 instead of 未知隧道 on Dashboard

## Root Cause (Phase 7 visual audit)
On `/dashboard`, single-port direct forwards (`tunnelId === 0`) have an empty `tunnelName`, so
`groupedForwards()` grouped them under `"未知隧道"`, misleading operators into thinking their
single-port rules had broken tunnel bindings.

## Fix
- Group `tunnelId === 0` forwards under `"单端口直连"` when `tunnelName` is empty.

## Verification
- `cd vite-frontend && pnpm run lint && pnpm run build`
