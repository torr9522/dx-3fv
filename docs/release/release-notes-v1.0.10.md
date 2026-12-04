# DX-3FV v1.0.10

DX-3FV v1.0.10 unifies the presentation of the three forwarding workflows
without merging their business models or runtime behavior.

## Changed

- Single-port, tunnel, and multi-port pages now share the same group container,
  page toolbar, vertical business list, and responsive business row.
- Tunnel forwards no longer use the legacy horizontal cards, wide tables, or
  direct/grouped view switch.
- Each tunnel group exposes its stable Tunnel ID, real GZ to IX path, tunnel
  type, transport protocol, running state, and traffic ratio while every
  Forward retains its own status, entry, target, traffic, health, and actions.
- The single-port group status now describes the configured path state instead
  of presenting that state as Agent liveness.

## Preserved contracts

- Single-port, tunnel, and multi-port data models, APIs, CRUD operations,
  Runtime, Listener, Lease/Owner, diagnosis, and traffic accounting remain
  independent.
- Per-business traffic reset still affects only the selected Forward or IX
  Route. Dashboard reset semantics and delayed-report barriers are unchanged.
- TCP-only automatic health judgment, the 60-second interval, 10-second
  timeout, and two-failure/two-success state machine from v1.0.9 are unchanged.
- Group identity continues to use stable Node, Tunnel, and PathProfile
  relationships rather than display names.
- Database schema remains 15. No Agent upgrade is required for this UI-only
  release.

## Acceptance

- Frontend production build and lint passed.
- Backend contracts, Agent tests, go-gost/x tests, installer contract, and
  brand contract passed.
- Real Chromium acceptance passed at 1440px and 390px with zero JavaScript
  errors, zero HTTP 5xx responses, and no horizontal overflow.
- UI-driven create, edit, disable/pause, resume, delete-cancel, and confirmed
  delete passed for all three forwarding workflows without changing existing
  business configuration.
