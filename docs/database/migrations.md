# Migration sequence

`repo.Open` and `OpenPostgres` prepare legacy columns, run `autoMigrateAll`,
then call `migrateSchema`. The single version row is `schema_version`; the
current target is Schema 15.

## Ordered versions

| Version | Current-source migration meaning |
| ---: | --- |
| 0-2 | Inherited FLVX/early compatibility states. Current open first creates missing portable models and normalizes nullable strategy fields. |
| 3 | Convert `vite_config.value` to the portable text representation. |
| 4 | Repair SpeedLimit-to-Tunnel binding compatibility. |
| 5 | Promote PostgreSQL traffic/accounting columns to 64-bit integer types. |
| 6 | Repair the portable Tunnel metric bucket unique index. |
| 7 | Add the independent IX PortPool/Resource/Lease/Observation namespace. |
| 8 | Add static PathProfile and durable multiport Route/Runtime desired state. |
| 9 | Add `flow_upload_receipt` for durable outbox idempotency. |
| 10 | Add persisted user-triggered multiport diagnosis evidence. |
| 11 | Add durable, recoverable multiport edit migration journals. |
| 12 | Add direct-Forward protocol compatibility and legacy SQLite `forward.protocol` preparation. |
| 13 | Add automatic `business_health` snapshots and generation-safe `node_liveness`. |
| 14 | Add stable direct/tunnel `forward_page_group` metadata and backfill existing identities. |
| 15 | Add `traffic_reset_at` to `forward` and `ix_route` so delayed Agent reports cannot restore pre-reset displayed traffic. |

Versions 7-13 are largely additive GORM tables; this is still an ordered
compatibility contract, not permission to skip version checks. The source
comments in `migrateSchema`, focused migration tests and the historical Issue
ledger are authoritative when older releases are involved.

## Change and rollback rules

- A migration must run from a realistic old SQLite database and, where
  relevant, PostgreSQL. It must preserve IDs, business rows, Node identity,
  Lease/Owner, Runtime journals, flow receipts and traffic.
- Add the model to `autoMigrateAll`, add an explicit legacy-column step when
  inherited SQLite tables cannot be safely rebuilt, then advance
  `currentSchemaVersion` once.
- Test both a genuinely old marker and a database already marked current but
  missing a historically omitted compatible column.
- Release `MANIFEST` reads the Schema constant from source; never hard-code a
  second version in release documentation or scripts.
- Before upgrade, create an official consistent database backup. Binary-only
  rollback is preferred when the old binary can read the upgraded schema;
  otherwise restore the matching pre-upgrade database. Never open a newer
  database with an older binary and continue writing without compatibility
  evidence.
