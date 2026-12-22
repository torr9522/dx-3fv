# DX3FV-0107: Fix Dead-Code JSON Fallback in Agent Chain/Limiter/CLimiter Updates

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit M5
- **Supersedes / Split From**: Round 1 bundled DX3FV-0095 (part 3/4)

## Root Cause

Unmarshaling direct `ChainConfig`/`LimiterConfig` JSON into the wrapper struct succeeded with an empty `Chain`/`Limiter` field, skipping the fallback branch.

## Fix

Trigger fallback parsing when `err != nil || strings.TrimSpace(updateReq.Chain/Limiter) == ""`.

## Regression Verification

`go test -race ./socket/... -run TestDirectJSONConfigTriggersFallbackInUpdateHandlers`
