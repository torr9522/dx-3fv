# DX3FV-0099: Serialize Forward Lifecycle Mutations with Per-Forward Lock

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P0)
- **Found By**: Source audit M4
- **Supersedes / Split From**: Round 1 bundled DX3FV-0092 (part 1/3)

## Root Cause

`forwardDelete`, `forwardForceDelete`, `forwardPause`, and `forwardResume` did not acquire `lockForwardLifecycle(id)`, allowing concurrent update/pause/delete requests to overwrite each other.

## Fix

Acquire and defer `h.lockForwardLifecycle(id)` at the entry of `forwardDelete`, `forwardForceDelete`, `forwardPause`, and `forwardResume`.

## Regression Verification

`go test -race ./internal/http/handler -run TestForwardLifecycleLockSerializesSameForwardID`
