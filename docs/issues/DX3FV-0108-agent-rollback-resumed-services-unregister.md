# DX3FV-0108: Unregister Closed Services in rollbackResumedServices

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit M5
- **Supersedes / Split From**: Round 1 bundled DX3FV-0095 (part 4/4)

## Root Cause

`rollbackResumedServices` called `svc.Close()` without `registry.ServiceRegistry().Unregister(rss.name)`, leaving closed service handles registered.

## Fix

Call `registry.ServiceRegistry().Unregister(rss.name)` immediately after `svc.Close()` during resume rollback.

## Regression Verification

`go test -race ./socket/... -run TestRollbackResumedServicesUnregistersClosedService`
