# Acceptance Test Plan

Automated tests support development but do not replace browser and data-plane
acceptance. Every product milestone records the exact commit, artifact digest,
environment, timestamp, and protocol-specific result.

The current logical production topology has five roles: GZ1, Frontsea IX1,
GZ2, QIX and Blind-box IX. Public tests use isolated Nodes and fictitious
endpoints, never those production identities. Frontsea IX2 and older four-Agent
topologies are retired historical fixtures; keep their regression evidence, but
do not describe them as current deployment targets.

## Original FLVX regression

Verify all original routes, Forward and Tunnel CRUD, Node lifecycle, Agent
commands, permissions, monitoring, limits, sharing, configuration, backup, and
desktop/mobile layouts against the frozen reference deployment.

## Current port allocation

1. Manually allocate an available entry port, including a policy-valid port
   below `10000`.
2. Automatically allocate a random available entry port in `10000-65535`.
3. Verify TCP-only, UDP-only, and atomic TCP+UDP allocation.
4. Verify reserved management and system-listener ports are never allocated.
5. Verify actual system listeners and explicit reservations conflict.
6. Verify concurrent creates cannot receive duplicate protocol resources.
7. Verify delete releases only after listener removal is observed.
8. Verify Agent restart preserves owner and lease.
9. Verify deleting one business leaves sibling businesses unchanged.
10. Verify two different Node IDs never collide even when a test fixture gives
    them the same public address.

## Browser acceptance

At 1440px and 390px, a real Chromium session must log in, find each new menu,
create Path Profiles and businesses, use automatic and manual ports, inspect
ownership, edit, pause, resume, delete, recreate, view total traffic, and run
segment diagnostics. API calls and direct database fixtures cannot substitute
for this final workflow.

Current multiport manual acceptance dispatches `MANUAL_DIAGNOSTIC` and verifies
three independent IPv4 TCP Connect stages: GZ to IX, IX to Landing, and the
actual business entry through the full path. It does not require Exact Nonce,
TCP Echo or UDP Echo. Confirm that refreshing and logging in again preserves
manual history, while automatic generation and success/failure streaks do not
change because of the manual task.

## Data plane and recovery

Automatic health uses `AUTO_HEALTH_CHECK`, runs every 60 seconds with a
10-second deadline, dispatches only full-path TCP evidence, enters timeout
after two failures, and recovers after two successes. It sends no UDP/Echo
probe and never writes manual history.

When a separate regression test makes a UDP claim, UDP is reported separately
and requires nonce-bearing response evidence, not ICMP, socket creation or a
TCP result. Exercise Panel, Agent, Runtime, WebSocket, and partial deployment
failures; then verify desired state, observations, leases, listeners, traffic
counters, and unrelated businesses converge correctly.

## Multiport edit migration

- Change Landing without changing ports; verify old Leases remain the same.
- Change manual GZ and IX ports; verify new listeners acknowledge before old
  Lease IDs become released.
- Clear each port to request automatic migration.
- Add and remove TCP/UDP lanes on the same numeric port atomically.
- Fail IX apply, fail GZ apply after IX succeeds, and fail rollback itself.
- Restart Panel during each migration state and verify the journal restores the
  old Runtime and retains old ownership until recovery completes.
- Delete a sibling route after an edit and prove its services and Leases never
  appear in edit commands.
