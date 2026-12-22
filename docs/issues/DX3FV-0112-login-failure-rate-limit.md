# DX3FV-0112: Add Per-IP Sliding-Window Login Failure Rate Limiting

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit admin login protection
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 4/7)

## Root Cause

`/api/v1/user/login` allowed unlimited brute-force password attempts from a single IP.

## Fix

Added per-IP sliding-window login failure tracker returning code 429 after 10 failures in 5 minutes and clearing on success.

## Regression Verification

`go test -race ./internal/http/handler -run TestLoginFailureRateLimiterWindowAndClear`
