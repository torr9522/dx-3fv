# DX3FV-0109: Enforce Admin Authorization on User Quota Reset and User Groups Endpoints

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P3/Defensive)
- **Found By**: Source audit C1 & C2
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 1/7)

## Root Cause

`/api/v1/user/quota/reset` and `/api/v1/user/groups` were missing from `middleware.requiresAdmin()` and handler role checks.

## Fix

Added both paths to `requiresAdmin()` and defensive role/self checks in `userQuotaReset` and `userGroups`.

## Regression Verification

`go test -race ./internal/http/handler -run TestQuotaResetAndUserGroupsRequireAdmin`
