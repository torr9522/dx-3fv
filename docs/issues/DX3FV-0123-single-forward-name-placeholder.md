# DX3FV-0123: Add Consistent Rule Name Placeholder to Single Forward Modal

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2/UX)
- **Found By**: Real 5-viewport Chromium audit
- **Supersedes / Split From**: Round 1 bundled DX3FV-0098 (part 5/5)

## Root Cause

`single-forward.tsx` rule name input lacked the `placeholder="请输入规则名称"` shown on the tunnel forward page.

## Fix

Added `placeholder="请输入规则名称"` to `single-forward.tsx`.

## Regression Verification

`cd vite-frontend && pnpm exec eslint src/pages/single-forward.tsx && pnpm run build`
