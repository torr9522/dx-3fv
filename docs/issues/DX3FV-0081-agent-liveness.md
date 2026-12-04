# DX3FV-AGENT-LIVENESS

Target version: `v1.0.8`.

## Existing implementation

The Panel WebSocket sends a ping every 15 seconds and closes a node connection
after 45 seconds without a Pong. Node `status` is set to online on connection
and offline on disconnect, but the database does not retain heartbeat,
last-online, last-offline, or error timestamps. A stale online value may remain
visible across a Panel restart until sessions reconnect.

## Upstream reference

ForwardX tracks activity deadlines independently of persisted online state,
uses generation-safe online/offline transitions, applies startup grace, and
prevents late writes from overwriting a newer recovery.

## Design

- Add one durable `node_liveness` row per node.
- Preserve the existing Agent protocol and 15/45-second transport timings.
- Record connecting, online, timeout/offline, last heartbeat, last online,
  last offline, last error, connected-since, and transition generation.
- Treat authenticated connect, Pong, and valid Agent messages as activity.
- At Panel startup mark local Agent nodes as waiting for connection; never
  trust a persisted online bit as current liveness.
- Update transitions with a generation guard and expose the liveness summary
  through the node API.
- A disconnected dependency makes only its dependent business-health records
  fail at that stage. Reconnection triggers normal probing; it does not mark
  every dependent line healthy immediately.

## Tests and risks

Cover startup stale state, Pong activity, disconnect, reconnect, late writes,
node-specific dependency propagation, and browser refresh/login persistence.
No production fault injection is permitted.

Rollback restores the previous node status presentation and WebSocket hooks.
The liveness table may remain unused and does not alter Agent identity or
business configuration.

Together with the durable business-health snapshot introduced by
DX3FV-AUTO-CHAIN-HEALTH, these two Issues advance the database schema from 12
to 13. The complete v1.0.8 release reaches Schema 15 after the additive group
metadata and traffic-reset barriers. All additions use the existing portable
SQLite and PostgreSQL migration paths.
