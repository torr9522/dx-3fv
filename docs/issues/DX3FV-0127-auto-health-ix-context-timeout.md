# DX3FV-0127: Propagate outer auto-health context deadline into IX route probes

## Root Cause
`probeBusinessHealth` created a 10-second `context.WithTimeout` per business, but called
`executeIXRouteDiagnosis(routeID, ixDiagnosisAuto)` without passing `ctx`. Each of the 3 sequential
`tcpConnectIXLeg` calls used an unbounded 8-second command timeout (up to 24s per unreachable route),
causing automatic health rounds to exceed the configured 10-second per-route budget and drift.

## Fix
- Add `executeIXRouteDiagnosisWithContext` and `tcpConnectIXLegWithContext` that check `ctx.Err()`
  and cap per-leg `commandTimeout` and `pingTimeoutMS` to the remaining `ctx.Deadline()`.
- Call `executeIXRouteDiagnosisWithContext(ctx, ...)` from `probeBusinessHealth` without altering
  diagnosis schema, API, or UI behavior.

## Verification
- `go test -race ./internal/http/handler -run 'TestTCPConnectIXLegHonorsCanceledContext|TestBusinessHealth'`
