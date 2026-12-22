# DX3FV-0132: Display failure stage inline in compact BusinessHealthSummary

## Root Cause (Phase 5 & Phase 7 visual audit)
Business list rows render `<BusinessHealthSummary compact />`, which hid `failureStage` when a
business entered `degraded` or `timeout`, preventing operators from seeing at a glance whether the
fault was `前置 → IX` or `IX → 落地`.

## Fix
- Display concise inline `({getFailureStageLabel(health.failureStage)})` when `compact` is true
  and `health.failureStage` is non-empty.

## Verification
- `cd vite-frontend && pnpm run lint && pnpm run build`
