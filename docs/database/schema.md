# Database Schema 15

The schema source of truth is
`go-backend/internal/store/model/model.go`; the release marker is
`go-backend/internal/store/repo/repository.go:currentSchemaVersion`, currently
`15`. `autoMigrateAll` registers 49 GORM tables for SQLite and PostgreSQL.

## Table domains

- Identity and access: `user`, `passkey`, `user_quota`, `user_group`,
  `user_group_user`, `group_permission`, `group_permission_grant`,
  `monitor_permission` and `vite_config`.
- Forward and Tunnel: `forward`, `forward_port`, `forward_page_group`, `tunnel`,
  `chain_tunnel`, `user_tunnel`, `tunnel_group`, `tunnel_group_tunnel`,
  `speed_limit` and `relay_endpoint_auth`.
- Node and Runtime reliability: `node`, `node_liveness`, `node_ssh_config`,
  `tunnel_runtime_cleanup`, `nft_rule_binding` and `nft_counter_state`.
- Federation and sharing: `peer_share`, `peer_share_runtime`,
  `peer_share_resource`, `federation_tunnel_binding` and
  `federation_pending_release`.
- Multiport: `ix_port_pool`, `ix_port_resource`, `ix_port_lease`,
  `ix_port_observation`, `ix_path_profile`, `ix_route`, `ix_route_runtime`,
  `ix_route_diagnosis` and `ix_route_migration`.
- Observation and accounting: `statistics_flow`, `flow_upload_receipt`,
  `business_health`, `node_metric`, `tunnel_metric`, `tunnel_quality`,
  `service_monitor` and `service_monitor_result`.
- Support: `announcement` and `schema_version`.

## Core relationships and fields

- `forward.tunnel_id=0` is a direct Forward; a non-zero value references a real
  Tunnel. `forward.protocol`, `in_flow`, `out_flow` and `traffic_reset_at` are
  business state. `forward_port` binds each Forward to stable `node_id`, `port`
  and optional `in_ip`.
- `forward_page_group` is presentation metadata. Its stable identity is
  `(kind, entry_node_id, tunnel_id)`; Runtime placement remains in
  `forward_port`, `tunnel` and `chain_tunnel`.
- `node.secret` authenticates one Agent identity. `node_liveness` is keyed by
  Node ID and persists state, generation, heartbeat/online/offline timestamps
  and Runtime state so an old WebSocket cannot overwrite a newer session.
- `ix_path_profile` relates entry Node/Pool to IX Node/Pool and intentionally
  has no Tunnel foreign key. Creating a PathProfile does not create business
  Runtime.
- `ix_route` owns Landing, entry/IX ports, protocol, Desired/Observed state,
  traffic and `traffic_reset_at`. `ix_route_runtime` stores per-Node role,
  protocol, Service config, Desired/Observed state and applied evidence.
- `ix_port_resource` separates provider-facing public endpoints from internal
  Listener endpoints and records protocol capability, verification and
  exclusions. `ix_port_lease` keys ownership by Node/internal port/protocol and
  stores `owner_type`, `owner_id`, state and release timestamps. Released rows
  keep tombstone keys so history survives reuse.
- `ix_route_migration` journals old/new Route and Runtime state until edit
  commit or rollback. `ix_route_diagnosis` stores manual history; automatic
  latest-state and hysteresis live separately in `business_health`.
- `flow_upload_receipt` deduplicates durable Agent outbox reports in the same
  transaction that advances counters.

Display names are UTF-8 data. Renaming a Node, group or business must not
change stable IDs, Service names, Lease Owner IDs, Agent Secret or Runtime
ownership. Database success is not Runtime success; Desired/Observed,
observation, journal and reconciliation remain separate.

## Compatibility

`autoMigrateAll` creates portable tables/indexes before ordered migrations.
SQLite legacy `node`, `tunnel` and `forward` tables use explicit compatible
column preparation because GORM cannot safely rebuild every inherited table.
PostgreSQL additionally normalizes legacy constraints, sequences and column
types. See `migrations.md` before changing a model or version marker.
