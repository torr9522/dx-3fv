# DX3FV-0121: Localize Login Page to Chinese and Support Native Form Enter Submit

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2/UX)
- **Found By**: Real 5-viewport Chromium audit
- **Supersedes / Split From**: Round 1 bundled DX3FV-0098 (part 3/5)

## Root Cause

Login page displayed English labels/button on a Chinese panel and used a non-submit button.

## Fix

Localized login copy to Chinese and wrapped fields in `<form onSubmit>` with `type="submit"`.

## Regression Verification

`cd vite-frontend && pnpm exec eslint src/pages/index.tsx && pnpm run build`
