# DX3FV-0103: Fail Only Stale-Generation Pending WS Commands on Reconnect

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit M3
- **Supersedes / Split From**: Round 1 bundled DX3FV-0094 (part 2/3)

## Root Cause

When a node reconnected, stale in-flight commands either waited until full timeout or risked cancelling commands sent on the new session generation.

## Fix

Track `generation` on `pendingRequest` and invoke `failPendingForNodeGeneration(nodeID, replacedGen, ...)` when replacing an existing session.

## Regression Verification

`go test -race ./internal/ws/... -run TestFailPendingForNodeGenerationPreservesCurrentGeneration`
