# DX-3FV v1.0.7

DX-3FV v1.0.7 is a stable maintenance release.

## Added

- Reset the accumulated traffic of one direct single-port Forward, Tunnel
  Forward, or IX multi-port Route without changing its runtime configuration.
- Reset all three business traffic categories from the administrator dashboard.
- Show dashboard used traffic as the server-computed sum of single-port,
  Tunnel, and multi-port business counters.

## Compatibility

- Database schema remains 12.
- Agent protocol, GOST runtime model, listener and lease ownership, systemd
  names, compatibility paths, and existing business configuration are
  unchanged.
- User and Tunnel quota counters and historical traffic statistics are not
  changed by business traffic resets.
- Existing v1.0.6 native installations can use the normal native upgrade and
  rollback workflow.

See `docs/issues/DX3FV-0078-traffic-reset-dashboard-total.md` for the scoped
implementation and acceptance coverage.
