# DX-3FV v1.0.8

DX-3FV v1.0.8 is a stable health-monitoring and status-clarity release.

## Added

- Display user-visible business, runtime, diagnosis, lease, and Agent states in
  Chinese without changing stored enum values or Agent protocol contracts.
- Persist one automatic health snapshot for every enabled Forward and active
  IX Route. Checks run every 60 seconds with a 10-second deadline, two-failure
  timeout hysteresis, and two-success recovery hysteresis.
- Keep TCP success, UDP payload verification, and UDP unverified evidence
  distinct. Automatic checks do not update business traffic or quota counters.
- Persist generation-safe Agent liveness, heartbeat, online, offline, timeout,
  and runtime state. A disconnected Agent only degrades dependent businesses.
- Show health time, latency, failure stage, liveness timestamps, and runtime
  state on the existing business and node pages.

## Compatibility

- Database schema advances from 12 to 13 with additive `business_health` and
  `node_liveness` tables. Existing business, lease, runtime, traffic, and Agent
  identity records are not rewritten.
- Agent commands, GOST runtime configuration, listener and lease ownership,
  systemd names, compatibility paths, and API enum values remain compatible.
- Existing v1.0.7 native installations use the normal native upgrade and
  rollback workflow.

## Security

- Update Gorilla WebSocket to the fixed mask-key implementation.
- Update the Tailwind/PostCSS build dependency chain and pin patched PostCSS and
  Terser releases. Release scans report no known frontend production
  vulnerabilities and no reachable Go vulnerabilities.

See `docs/issues/DX3FV-0079-status-zh.md`,
`docs/issues/DX3FV-0080-auto-chain-health.md`, and
`docs/issues/DX3FV-0081-agent-liveness.md` for the scoped designs and tests.
