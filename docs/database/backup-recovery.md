# Backup and recovery

For SQLite, stop the Panel or use the SQLite online backup API/`.backup`; do
not copy only the live main file while WAL is active. Preserve the database,
Schema, release `MANIFEST`, current symlink, Panel environment, DX-3FV-specific
systemd/Caddy configuration, Agent identities/configuration and a sanitized
Listener/Runtime/Lease inventory. These contain Secrets and never belong in
Git, public Issues or ordinary logs.

The current logical production topology has five Node roles: GZ1, Frontsea
IX1, GZ2, QIX and Blind-box IX. Frontsea IX2 is a retired historical test
fixture and is not restored as a current production Node. Exact endpoints,
Provider mappings and credentials belong only in the authorized private
disaster-recovery package.

## Isolated recovery order

1. Provision a separate Debian 12 environment without production routes.
2. Verify archive, per-file hashes, release `MANIFEST` and expected Schema 15.
3. Restore Panel binary/frontend, environment, database and only the DX-3FV
   systemd/Caddy fragments.
4. Prevent the restored Panel from resolving or contacting production Agents;
   do not publish the production domain or reuse the live control endpoint.
5. Start the Panel on IPv4 loopback and verify login, `integrity_check`,
   `foreign_key_check`, five Node records, Forward/Tunnel/Route IDs,
   PathProfiles, PortPool/Resource, Lease/Owner, Runtime, traffic, automatic
   health and manual history.
6. Agent ONLINE is not required in an isolated data/configuration exercise.
   Only after an explicitly authorized cutover may exactly one Panel own the
   production Agents.

Never run a recovery Panel concurrently against the same Agents as the live
Panel. A second Panel can issue conflicting Runtime commands even when its
database is internally valid. See `docs/rollback/native.md` for in-place
rollback and `docs/operations/guide.md` for ongoing backups.
