# DX3FV-0101: Enforce User Status and Quota Checks on Direct Forward Resume

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P3)
- **Found By**: Source audit direct forward quota gap
- **Supersedes / Split From**: Round 1 bundled DX3FV-0092 (part 3/3)

## Root Cause

`forwardResume` only checked `ensureUserTunnelForwardAllowed` when `TunnelID > 0`, bypassing disabled/expired/over-quota checks for direct single-port forwards (`TunnelID == 0`).

## Fix

Added `ensureUserDirectForwardAllowed` in `flow_policy.go` and invoked it when resuming `TunnelID == 0` forwards.

## Regression Verification

`go test -race ./internal/http/handler -run TestForwardLifecycle`
