# DX3FV-TRAFFIC-RESET-SEMANTICS

Target version: `v1.0.8`.

## Existing implementation

v1.0.7 already resets one selected `Forward` or `IXRoute` counter without
touching siblings, and its administrator-only panel reset clears all Forward
and non-deleted IX Route display counters in one transaction. User quota,
`user_tunnel` quota, history, Runtime, Listener, and Lease records are outside
that transaction.

The remaining gap is delayed durable Agent traffic. An Agent persists an
outbox batch with a creation time, but only sends its report ID and payload.
If an old batch arrives after a UI reset, the Panel cannot distinguish it from
new post-reset traffic and may add the old delta back to the displayed count.

## Design

- Keep the v1.0.7 reset endpoints and counter model. Do not add a second
  traffic system and do not broaden a per-business reset to a group.
- Persist `traffic_reset_at` on `forward` and `ix_route` rows. Single reset
  updates only the selected row; panel reset updates every Forward and every
  non-deleted IX Route in the same transaction.
- Send the durable outbox `CreatedTime` in an additive Agent HTTP header.
  Existing Agents remain accepted; upgraded Agents provide the reset barrier
  evidence needed for delayed-report filtering.
- While applying a durable report, skip only the business display-counter
  delta when its batch creation time is at or before that business's reset
  barrier. Continue applying user quota, billing/policy usage, peer-share
  accounting, and historical semantics exactly as before.
- Immediate non-durable reports remain unchanged because they have no queued
  pre-reset lifetime.
- New reports created after the reset accumulate normally. Duplicate report
  IDs remain protected by the existing durable receipt transaction.

## Compatibility

The new header is optional and the API reset routes are unchanged. Database
enum values, Runtime configuration, Listener/Lease ownership, and user quota
tables are unchanged. Schema 15 adds only `traffic_reset_at` to `forward` and
`ix_route`; both columns default to zero for existing rows.

## Implementation

- `go-gost/x/service` sends the durable outbox creation time in
  `X-DX3FV-Flow-Report-Created-At` and preserves it across Agent restart.
- The Panel parses the optional header and passes it into the existing durable
  receipt transaction.
- Repository writes gate only the `forward` and `ix_route` increments against
  their reset marker. User, user-tunnel, quota, peer-share, receipt, and metric
  paths remain active.
- The existing single-row and whole-panel reset methods persist the marker in
  the same write that clears the displayed counters.

## Tests and risks

Cover all three business types, sibling isolation inside one group, whole-panel
reset scope, quota/history preservation, delayed pre-reset durable reports,
post-reset reports, duplicate receipts, restart persistence, and non-negative
summary output. Browser acceptance must use the actual per-row and dashboard
buttons, including cancel paths.

The main risk is incorrectly suppressing billable usage. Filtering is applied
only to the display-counter delta; quota and history paths remain active and
have explicit regression assertions.

Focused repository and Agent tests cover duplicate receipts, pre-reset delayed
reports, post-reset accumulation, sibling isolation, whole-panel scope, and
the persisted outbox header.
