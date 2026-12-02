# DX3FV-0078: Reset business traffic and unify dashboard totals

## Problem

`v1.0.6` exposed persisted traffic counters for direct single-port Forwards,
Tunnel Forwards, and IX multi-port Routes, but only the shared Forward page
offered a per-business reset. The dedicated single-port and multi-port pages
had no reset action, and the dashboard used user quota counters instead of the
sum of the three visible business types.

## Fix

- Reuse the existing Forward reset operation for direct single-port and Tunnel
  Forward businesses.
- Add an administrator-only reset operation for one IX multi-port Route.
- Add an administrator-only transaction that resets all active Forward and IX
  Route counters without changing user quota, Tunnel quota, runtime, listener,
  lease, port, or historical statistics state.
- Return a dashboard traffic summary split into single-port, Tunnel, and
  multi-port values, with a server-computed total.
- Add Chinese confirmation dialogs and immediate refresh behavior on the
  dedicated business pages and dashboard.

Agent uploads are incremental deltas, so traffic received after a reset starts
accumulating from zero without an absolute-counter jump.

## Verification

- Repository tests cover all three categories, administrator/user scope,
  isolated IX Route reset, total reset, quota preservation, runtime/lease
  preservation, and post-reset accumulation.
- Handler tests cover administrator authorization and dashboard response shape.
- Backend, Agent, GOST, frontend build, and browser acceptance suites.
- Real Guangzhou 2 test-panel acceptance covers one business of each type,
  dashboard totals, total reset, continued traffic, restart persistence, and
  desktop/mobile layouts.

Database schema remains 12. Agent protocol, GOST runtime configuration, systemd
names, compatibility paths, and existing business configuration are unchanged.
