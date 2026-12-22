# DX3FV-0110: Enforce Per-Forward Ownership Check in forwardUpdateOrder

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P3/Defensive)
- **Found By**: Source audit C2 IDOR
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 2/7)

## Root Cause

`forwardUpdateOrder` updated arbitrary forward IDs without verifying `ensureForwardAccessByActor`.

## Fix

Verify `userRoleFromRequest` and `ensureForwardAccessByActor` for every requested forward ID before mutating order.

## Regression Verification

`go test -race ./internal/http/handler -run TestForwardUpdateOrderRejectsCrossUserIDOR`
