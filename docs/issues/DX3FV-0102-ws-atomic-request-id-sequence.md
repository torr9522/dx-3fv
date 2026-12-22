# DX3FV-0102: Use Atomic Sequence Counter for WebSocket Command Request IDs

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit M3
- **Supersedes / Split From**: Round 1 bundled DX3FV-0094 (part 1/3)

## Root Cause

`SendCommand` built `requestID` solely from `nodeID` and `time.Now().UnixNano()`, which can collide under concurrent command dispatches.

## Fix

Added `requestSeq atomic.Uint64` to `ws.Server` and appended `s.requestSeq.Add(1)` to each generated `requestID`.

## Regression Verification

`go test -race ./internal/ws/... -run TestWSRequestSeqProducesUniqueIDsUnderConcurrency`
