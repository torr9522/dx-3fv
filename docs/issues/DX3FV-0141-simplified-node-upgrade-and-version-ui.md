# DX3FV-0141: Simplified Node Page Version Status, Panel-Cached Upgrade, and Manual Upload UI

## Root Cause
- `/node` only rendered raw `node.version` text without indicating whether a node was up-to-date, outdated, running an internal build, or unable to check formal releases, and the upgrade modal exposed legacy RC/dev channels without supporting Panel-cached or manually uploaded official `.tar.gz` artifacts.

## Fix
- Added `Network.postForm` and API bindings for `/node/version-status`, `/node/agent-package/upload`, `/list`, and `/delete`.
- Updated `/node` table and card views to display explicit status chips (`最新`, `可更新`, `内部构建`, `版本检查失败或未知` — never falsely labeling unknown states as latest), per-node `禁业务TLS` badges, and inline upgrade failure reasons.
- Updated the `/node` upgrade modal to list Panel-cached/uploaded packages alongside formal releases (excluding RC/feature tags) and allow direct admin `.tar.gz` upload with optional SHA256 verification.

## Verification
- `cd vite-frontend && pnpm run build`
