# DX3FV-0100: Enforce HTTP POST Method on Forward Mutating Endpoints

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit API method constraints
- **Supersedes / Split From**: Round 1 bundled DX3FV-0092 (part 2/3)

## Root Cause

Forward mutating endpoints (`delete`, `force-delete`, `pause`, `reset-flow`, `resume`, `update-order`) accepted non-POST HTTP methods.

## Fix

Reject non-POST requests with standard JSON error at the entry of each forward mutating handler.

## Regression Verification

`go test -race ./internal/http/handler -run TestForwardMutatorsRejectNonPostMethods`
