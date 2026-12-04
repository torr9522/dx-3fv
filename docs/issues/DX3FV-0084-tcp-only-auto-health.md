# DX3FV-TCP-ONLY-AUTO-HEALTH

Target version: `v1.0.9`.

## Problem

v1.0.8 retained UDP `UNVERIFIED` evidence in the automatic health aggregate.
As a result, a TCP+UDP business whose required TCP legs all passed could be
shown as `partial` solely because no controlled UDP Echo endpoint existed.

## Decision

- Automatic health checks use only TCP evidence for every enabled business
  that supports TCP.
- UDP Ping and UDP Echo are not dispatched by the automatic scheduler and UDP
  results do not affect healthy, degraded, timeout, or recovery transitions.
- UDP-only businesses remain outside automatic TCP judgment and are persisted
  as `unverified` with the visible reason `TCP 不适用/未检测`.
- Manual UDP diagnosis, UDP listeners, UDP runtime configuration, forwarding,
  and traffic accounting remain unchanged.
- Existing `partial` and `unverified` enums remain readable for compatibility.

## Full-chain evidence

The existing Agent-side diagnosis path is reused. Direct Forward checks cover
the entry Agent to Landing TCP target and the actual business entry Listener.
Tunnel-backed Forward checks retain TCP-capable chain segments, the exit to
Landing segment, and the actual business entry Listener. IX Route checks cover
entry Agent to IX public port, IX Agent to Landing, and entry Agent to the
actual route Listener. Runtime/listener/resource validation remains part of
the existing diagnosis and reconciliation model, while Agent loss still
degrades only dependent businesses through the existing liveness hook.

For UDP-based tunnel transports such as QUIC or KCP, the scheduler does not
send a UDP probe. The actual TCP business entry connection remains the
end-to-end data-plane evidence. A required TCP leg that is not verifiable keeps
the health result unverified rather than inventing success.

A successful TCP Connect proves that the configured business path accepted a
TCP connection. It does not prove an arbitrary Landing application's complete
request/response payload semantics, and the UI/report must not claim that it
does.

## State and compatibility

The 60-second interval, 10-second round deadline, two-failure timeout, and
two-success recovery hysteresis are unchanged. No schema, Agent protocol,
Runtime, Listener, Lease, flow counter, or stored API enum changes are needed.

## Tests

- TCP pass plus UDP unverified or failed aggregates to pass.
- A required TCP failure fails the observation; a required TCP unverified leg
  remains unverified.
- UDP-only businesses dispatch no TCP, UDP, or Echo commands.
- Automatic IX Route health dispatches exactly its three TCP legs and no UDP
  or Echo command.
- TCP business health over a QUIC tunnel skips the UDP transport probe and
  uses TCP Landing plus actual business-entry evidence.
- Existing hysteresis, Agent-offline dependency propagation, and traffic
  counter isolation remain covered.
- Manual IX Route UDP diagnosis regression tests remain unchanged.

