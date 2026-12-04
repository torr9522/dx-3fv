# DX-3FV v1.0.8

DX-3FV v1.0.8 is a stable health-monitoring, forwarding-organization, and
traffic-accounting release.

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
- Organize direct Forward businesses by stable entry Node ID and tunnel-backed
  Forward businesses by stable Tunnel ID. Multi-port businesses retain their
  existing stable PathProfile identity.
- Reuse one responsive group header, toolbar, business list, status, and action
  layout across all three forwarding pages without merging their data models,
  APIs, Runtime, Lease, or traffic paths.
- Add global and group-scoped business creation, explicit empty-path creation,
  rename, collapse, and protected deletion. A non-empty group cannot be
  deleted and group-scoped mutations are validated by the Panel.
- Preserve the v1.0.7 per-business and whole-panel traffic reset scopes while
  preventing a delayed pre-reset durable Agent report from restoring cleared
  display counters. Quota, billing, peer-share, and historical accounting are
  still applied.

## Compatibility

- Database schema advances from 12 to 15 with additive `business_health`,
  `node_liveness`, `forward_page_group`, and per-business `traffic_reset_at`
  metadata. Existing business, lease, runtime, port, traffic, and Agent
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
`docs/issues/DX3FV-0080-auto-chain-health.md`,
`docs/issues/DX3FV-0081-agent-liveness.md`,
`docs/issues/DX3FV-0082-forward-groups-ui.md`, and
`docs/issues/DX3FV-0083-traffic-reset-semantics.md` for the scoped designs and
tests.
