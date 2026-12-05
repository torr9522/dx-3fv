# DX-3FV v1.0.12

DX-3FV v1.0.12 aligns manual multi-port diagnosis with the final production
acceptance rule: a successful TCP connection through each configured path leg
is sufficient evidence that the TCP forwarding chain is reachable.

## Fixed

- Manual diagnosis runs three independent TCP Connect checks: GZ to IX, IX to
  Landing, and the complete business entry path through GZ and IX to Landing.
- Each stage retains its own latency, packet-loss value, success or failure,
  and concrete error reason.
- Manual diagnosis no longer requires an Exact Nonce response, TCP Echo, or
  UDP Echo from an arbitrary production Landing.
- Legacy `payloadEcho` request fields remain accepted for client compatibility
  but cannot alter the manual policy.
- Automatic and manual probe hostnames are resolved through IPv4 A records
  before commands are dispatched. Multi-port Runtime targets are likewise
  materialized as IPv4 addresses.

## Isolation contracts

- `AUTO_HEALTH_CHECK` remains TCP-only and preserves the 60-second interval,
  10-second timeout, two-failure timeout, and two-success recovery rules.
- `MANUAL_DIAGNOSTIC` persists only manual history and does not update the
  automatic generation, health status, failure streak, or success streak.
- Automatic checks do not append or overwrite manual history. Concurrent
  checks do not rebuild Runtime or Listener state and do not change Lease
  ownership.

## Compatibility

- Database schema remains 15.
- The Agent production implementation and command protocol are unchanged.
  Existing production Agents do not require an upgrade or restart.
- Existing v1.0.11 manual history remains readable. Its payload evidence is
  historical and is not reinterpreted.
- Native Panel and Agent units allow only `AF_UNIX` and `AF_INET`. The Panel
  defaults to IPv4 loopback. Shared Caddy and host-wide IPv6 policy remain a
  deployment concern because changing them can affect unrelated services.

## Acceptance

- Backend, Contract, Agent, and go-gost/x test suites pass, including the race
  detector for concurrent automatic and manual checks.
- Frontend TypeScript build, lint, brand and installer contracts pass.
- Real Chromium acceptance at 1440px and 390px uses the UI to start diagnosis,
  verifies three TCP Connect results, reloads history after refresh and login,
  and confirms zero JavaScript errors, zero HTTP 5xx responses, and no
  horizontal overflow.
