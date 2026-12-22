# DX3FV-0122: Fix Node Renewal Cycle SelectItem Raw English textValue

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2/UX)
- **Found By**: Real 5-viewport Chromium audit
- **Supersedes / Split From**: Round 1 bundled DX3FV-0098 (part 4/5)

## Root Cause

`node.tsx` renewal cycle `SelectItem` set `textValue="month"/"quarter"/"year"` instead of Chinese labels.

## Fix

Updated `textValue` to `"月付"`, `"季付"`, `"年付"`.

## Regression Verification

`cd vite-frontend && pnpm exec eslint src/pages/node.tsx && pnpm run build`
