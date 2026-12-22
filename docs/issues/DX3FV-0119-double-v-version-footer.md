# DX3FV-0119: Strip Duplicate Leading v in VersionFooter

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2/UX)
- **Found By**: Real 5-viewport Chromium audit
- **Supersedes / Split From**: Round 1 bundled DX3FV-0098 (part 1/5)

## Root Cause

`VersionFooter` rendered `v{version}` while release builds inject `VITE_APP_VERSION=v1.0.x`, displaying `vv1.0.12`.

## Fix

Normalize leading `v` via `v{version.replace(/^v/i, "")}`.

## Regression Verification

`cd vite-frontend && pnpm exec eslint src/components/version-footer.tsx && pnpm run build`
