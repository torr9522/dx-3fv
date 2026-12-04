# DX3FV-STATUS-ZH

Target version: `v1.0.8`.

## Existing implementation

DX-3FV stores business, runtime, diagnosis, lease, listener, and node states as
stable machine values. The UI currently translates some values, but several
pages still expose raw English values and often present configuration state as
if it were runtime health.

## Upstream reference

ForwardX and FLVX keep persisted/protocol state stable and translate it at the
presentation boundary. They also present host availability separately from
rule configuration state.

## Design

- Keep all database enums, API contracts, Agent messages, and runtime behavior
  unchanged.
- Add shared UI mappings for business state, health state, node liveness,
  runtime state, listener/lease state, and diagnosis state.
- Show business state and line health as separate labelled values.
- Unknown future values are displayed as `未知（value）`; they are never
  silently mapped to healthy.
- Reuse the existing diagnosis drawer/modal for detailed probe results.

## Scope

Audit dashboard, node, single-port forward, tunnel forward, multi-port route,
monitoring, filters, dialogs, cards, tables, and toasts at 1440 px and 390 px.

## Tests and risks

Run the frontend build and existing Node tests, add focused mapping tests, and
perform real Chromium checks. The primary risk is hiding a new backend state;
the explicit unknown fallback keeps that failure visible.

Rollback is presentation-only: revert this Issue commit. No database or Agent
rollback is required.
