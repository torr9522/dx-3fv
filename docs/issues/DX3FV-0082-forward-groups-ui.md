# DX3FV-FORWARD-GROUPS-UI

Target version: `v1.0.8`.

## Existing implementation

- Multi-port businesses already use durable `IXPathProfile` records and group
  `IXRoute` rows by `path_profile_id`.
- Direct single-port businesses are `Forward` rows with `tunnel_id = 0`; their
  entry identity is the stable `forward_port.node_id`.
- Tunnel-forward businesses are `Forward` rows with `tunnel_id > 0`. The
  existing grouped view currently derives its key from `tunnel_name`, so a
  display rename can split or recreate a visual group.
- The three pages use independent layouts even though their group headers,
  empty states, collapse controls, and business-action placement are the same
  product concept.

## Upstream and local reference

ForwardX and FLVX preserve topology identity as numeric node/tunnel IDs and
keep display names mutable. DX-3FV's multi-port `IXPathProfile` is the mature
local reference for a durable UI group whose lifecycle is separate from the
businesses below it.

## Design

- Add a small `forward_page_group` table for `single` and `tunnel` pages only.
  A single-port group binds one stable entry Node ID; a tunnel group binds one
  stable Tunnel ID. Names are presentation fields and never form identity.
- Keep multi-port on the existing `IXPathProfile`; do not create a second path
  model or copy multi-port data into the new table.
- Backfill group rows for existing direct and tunnel Forward businesses during
  migration. Empty groups can then be created explicitly without creating a
  business.
- Add list/create/rename/delete APIs. Deletion is rejected while any matching
  business remains. Deleting a group never deletes a Forward, Tunnel,
  Runtime, Listener, Lease, or traffic record.
- Add optional `groupId` validation to Forward create/update. A direct Forward
  must use the group's entry Node; a tunnel Forward must use the group's
  Tunnel. Legacy callers without `groupId` keep the existing API contract.
- Extract shared group container, header, toolbar, business-list/card layout,
  status area, and empty-state components using the current multi-port page as
  the visual baseline. Queries, mutations, Runtime, Lease, traffic, and
  diagnosis remain page-specific.
- The top toolbar on all three pages contains Refresh, Add business, and Add
  path. A group-scoped Add business locks the group selection in the UI and
  sends `groupId` for server-side validation.
- Collapse state keys use `single:<group-id>`, `tunnel:<tunnel-id>`, or the
  existing multi-port profile ID. Node and Tunnel renames do not change these
  keys or move businesses.

## Data and API

`forward_page_group` stores `id`, `kind`, `name`, `entry_node_id`,
`tunnel_id`, `created_time`, and `updated_time`, with a unique stable identity
per kind. The API returns derived path text and current node/tunnel status but
does not persist runtime health in this table.

## Tests and risks

Cover migration backfill, stable identity after Node/Tunnel rename, empty group
creation, duplicate rejection, scoped create validation, delete-with-business
protection, and no Runtime/port/Lease changes on group rename or collapse.
Build and browser-test all three pages at 1440 px and 390 px.

The main risk is confusing a UI group with a runtime object. The separate
table, read-only derived status, and explicit server validation keep that
boundary visible.
