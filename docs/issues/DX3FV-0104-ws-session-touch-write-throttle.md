# DX3FV-0104: Throttle Per-Node TouchNodeSession SQLite Writes

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit M3
- **Supersedes / Split From**: Round 1 bundled DX3FV-0094 (part 3/3)

## Root Cause

Every incoming WebSocket message and pong frame spawned a goroutine calling `TouchNodeSession`, creating high SQLite write contention.

## Fix

Added `lastTouchMs atomic.Int64` and `touchNodeSessionThrottled` limiting DB session touch writes to once per 15 seconds per node.

## Regression Verification

`go test -race ./internal/ws/...`
