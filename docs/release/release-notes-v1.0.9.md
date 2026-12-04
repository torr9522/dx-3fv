# DX-3FV v1.0.9

DX-3FV v1.0.9 is a focused automatic-health judgment maintenance release.

## Fixed

- Judge every enabled TCP-capable Forward and IX Route from its TCP chain
  evidence only. An unavailable UDP Echo endpoint no longer changes a passing
  TCP business from `healthy` to `partial`.
- Stop automatic health rounds from dispatching UDP Ping or UDP Echo work.
  Manual UDP diagnosis remains available and unchanged.
- Keep UDP-only businesses outside TCP judgment and display
  `TCP 不适用/未检测` instead of reporting them healthy or timed out.
- Keep an unverified required TCP leg unverified; passing unrelated TCP legs
  cannot manufacture a healthy result.

## Unchanged behavior

- Checks run every 60 seconds with a 10-second deadline. The first consecutive
  failure is degraded, the second is timeout, the first success after timeout
  is recovering, and the second consecutive success is healthy.
- Agent heartbeat liveness and dependent-business propagation remain the
  source of Agent offline status.
- Runtime, Listener, Lease, traffic counters, flow reset barriers, quotas,
  history, and manual diagnosis contracts are unchanged.
- Database schema remains 15 and no Agent upgrade is required.

## Evidence boundary

Automatic IX Route health uses TCP connections for entry Agent to IX public
port, IX Agent to Landing, and entry Agent to the actual business Listener.
Forward health retains available TCP chain and Landing segments and connects
through the actual business entry Listener. This proves TCP connection
establishment through the configured data path; it does not claim arbitrary
application-layer request/response payload correctness.

See `docs/issues/DX3FV-0084-tcp-only-auto-health.md` for the scoped design and
tests.
