# DX3FV-0111: Harden IsSafeRemoteAddr and Guard Non-Admin Monitor Targets Against SSRF

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit SSRF / remote target policy
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 3/7)

## Root Cause

`IsSafeRemoteAddr` missed unspecified (`0.0.0.0`/`::`), link-local/cloud metadata (`169.254.169.254`/`fe80::`), CGNAT (`100.64.0.0/10`), multicast, and IPv4-mapped IPv6 literals, and non-admin monitor CRUD lacked target safety validation.

## Fix

Reject all non-public IP classes in `isDisallowedRemoteIP` and enforce `IsSafeRemoteAddr` on non-admin `monitorServiceCreate`/`monitorServiceUpdate`.

## Regression Verification

`go test -race ./internal/http/handler -run TestIsSafeRemoteAddrComprehensiveBlocks && go test -race ./tests/contract -run TestMonitoringPermissionRequired`
