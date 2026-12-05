# DX-3FV v1.0.11

DX-3FV v1.0.11 restores complete user-triggered multi-port diagnosis while
keeping the TCP-only automatic health scheduler strictly isolated.

## Fixed

- Manual diagnosis now always runs the protocol-appropriate controlled payload
  workflow. A legacy v1.0.10 request containing `payloadEcho=false` can no
  longer silently downgrade the task to TCP Connect-only evidence.
- TCP end-to-end diagnosis requires an exact nonce response through the actual
  business entry.
- UDP diagnosis uses exact nonce Echo evidence for the entry-to-IX path, the
  IX-to-Landing path, and the complete business entry path.
- Nonce mismatches are reported as failures. A reachable target that is not a
  controlled Echo service remains explicitly unverified instead of being
  presented as a forwarding failure or a false success.
- The latest manual diagnosis is restored when the dialog is reopened after a
  refresh or a new login.

## Isolation contracts

- `AUTO_HEALTH_CHECK` remains TCP-only and does not generate a nonce, dispatch
  UDP/EchoProbe work, or append manual diagnosis history.
- `MANUAL_DIAGNOSTIC` does not update automatic health status, failure/success
  streaks, recovery time, or scheduler generations.
- Automatic health and manual diagnosis continue to use separate persistence
  tables. Concurrent tasks do not rebuild Runtime or Listener state and do not
  change Lease ownership.
- The 60-second interval, 10-second automatic timeout, two-failure timeout, and
  two-success recovery rules are unchanged.

## Compatibility

- Database schema remains 15.
- The Agent production implementation and command protocol are unchanged.
  Existing v1.0.10 Agents do not require an upgrade.
- No production deployment is included in this release task.

## Acceptance

- Backend, Contract, Agent, and go-gost/x tests passed, including the race
  detector for AUTO/MANUAL concurrency.
- Frontend TypeScript build and lint passed.
- Real Chromium acceptance passed at 1440px and 390px against an isolated
  two-Agent TCP/UDP Echo path. All six manual legs passed with exact Payload
  evidence; refresh and relogin restored history.
- JavaScript errors: 0. HTTP 5xx: 0. Horizontal overflow: none.
