# DX3FV-0120: Render Responsive ServerCard on Mobile in MonitorView List Mode

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2/UX)
- **Found By**: Real 5-viewport Chromium audit
- **Supersedes / Split From**: Round 1 bundled DX3FV-0098 (part 2/5)

## Root Cause

On 390px/360px mobile viewports, `MonitorView` list mode rendered a 10-column desktop table clipping right-column action buttons.

## Fix

Render existing `ServerCard` grid under `md:hidden` and keep desktop `<Table>` under `hidden md:block`.

## Regression Verification

`cd vite-frontend && pnpm exec eslint src/pages/node/monitor-view.tsx && pnpm run build`
