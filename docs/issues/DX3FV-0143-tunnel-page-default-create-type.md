# DX3FV-0143: Default /tunnel New Creation Modal to Tunnel Forwarding (Type 2)

## Root Cause
- `createTunnelFormDefaults()` initialized `type: 1` (端口转发), forcing users on the Tunnel management page to manually switch to `隧道转发` (Type 2) every time.

## Fix
- Changed `createTunnelFormDefaults().type` to `2` (`隧道转发`) with non-TLS `TCP` transport default, keeping explicit entry/exit node selection and direct Tunnel pre-binding when adding rules inside a Tunnel group.
- Added regression assertion in `vite-frontend/src/pages/tunnel/load-balancing.test.ts`.

## Verification
- `node --test vite-frontend/src/pages/tunnel/load-balancing.test.ts`
- `cd vite-frontend && pnpm run build`
