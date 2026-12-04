# DX3FV-AUTO-CHAIN-HEALTH

Target version: `v1.0.8`.

## Existing implementation

DX-3FV already provides Agent-executed TCP/UDP/Echo commands, bounded command
concurrency, Forward/Tunnel segmented diagnosis, IX Route GZ-to-IX and
IX-to-Landing diagnosis, Service Monitor scheduling, and persisted diagnosis
history. It lacks a single durable business-health snapshot and hysteresis.

## Upstream reference

ForwardX v2.3.300/v2.3.307 uses Agent-side hop probes, topology epochs,
generation-safe result acceptance, per-round target de-duplication, bounded
workers, and separate UDP unverified semantics. FLVX provides the runtime,
listener, and existing manual diagnosis contracts reused by DX-3FV.

## Design

- Add one `business_health` row per `(business_type, business_id)`.
- Schedule all enabled Forward records and active IX Routes every 60 seconds.
- Give every business probe a 10-second deadline and prevent overlapping
  rounds globally and per business.
- Reuse `diagnoseForwardRuntime` for single-port and tunnel-backed forwards,
  and `runIXRouteDiagnosis` for multi-port routes.
- Persist stage details, latency, failure stage/reason, checked time, last
  success, recovery time, failure/success streaks, and a monotonic generation.
- First consecutive failure is `degraded`; second is `timeout`. Recovery needs
  two consecutive successful rounds. `unverified` remains distinct and does
  not claim UDP payload success.
- A result only updates the row if its generation is newer, preventing an old
  completion from overwriting a later round.
- Disabled, paused, and deleted objects are excluded and exposed as
  not-scheduled rather than healthy.
- Probe commands are control-plane Agent commands and do not traverse the
  user traffic counters or quota accounting paths.

## API and UI

Add read-only latest-health endpoints and attach health summaries to the three
business pages. Health details open the existing diagnosis presentation.

## Tests and risks

Cover state-machine hysteresis, stale generations, scheduler overlap,
Forward/Tunnel/IX aggregation, node-offline propagation, UDP unverified,
restart persistence, and traffic counter isolation. Fault injection is limited
to disposable Guangzhou 2 test resources.

Rollback stops the scheduler and reverts its read-only UI/API integration. The
health snapshot table may remain unused; business and runtime tables are not
rewritten by this feature.
